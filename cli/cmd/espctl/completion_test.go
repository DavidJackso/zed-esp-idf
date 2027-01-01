package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Exercise the same clangd binary and arguments as Zed, with a fresh index.
func TestClangdCompletions(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("ESPCTL_TEST_SDK") != "1" {
		t.Skip("set ESPCTL_TEST_SDK=1 to test completions with the installed ESP-IDF")
	}
	changeDir(t, t.TempDir())
	runCommand := func(args ...string) {
		t.Helper()
		var output strings.Builder
		if code := run(args, &output, &output); code != 0 {
			t.Fatalf("%v exit %d: %s", args, code, &output)
		}
	}
	runCommand("init", "demo")
	changeDir(t, "demo")
	if err := os.WriteFile("main/check.cpp", []byte("void check() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("main/CMakeLists.txt", []byte(`idf_component_register(SRCS "demo.c" "check.cpp" PRIV_REQUIRES esp_driver_gpio)`), 0644); err != nil {
		t.Fatal(err)
	}
	runCommand("clangd")

	limitCompletionDatabase(t)
	server := readZedSettings(t).LSP["clangd"].Binary
	runCommand("setup")
	runCommand("setup")
	runCommand("check")
	p, err := readProject()
	if err != nil {
		t.Fatal(err)
	}
	catalog := p.apiHeaders()
	for fn, header := range map[string]string{"esp_timer_get_time": "esp_timer.h", "esp_wifi_start": "esp_wifi.h", "gpio_set_level": "driver/gpio.h"} {
		if h := catalog[fn]; h.name != header {
			t.Errorf("%s: expected %s, got %+v", fn, header, h)
		}
	}
	for _, file := range []struct{ lang, name string }{{"c", "demo.c"}, {"cpp", "check.cpp"}} {
		t.Run(file.lang, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("main", file.name))
			if err != nil {
				t.Fatal(err)
			}
			uri := (&url.URL{Scheme: "file", Path: path}).String()
			var input, output bytes.Buffer
			for _, body := range strings.Split(strings.TrimSpace(fmt.Sprintf(completionRequests, uri, file.lang)), "\n---\n") {
				fmt.Fprintf(&input, "Content-Length: %d\r\n\r\n%s", len(body), body)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, server.Arguments[1], append(server.Arguments[2:], "--sync")...)
			var logs strings.Builder
			cmd.Stderr = &logs
			err = serveClangd(cmd, &input, &output, &logs, catalog)
			out := output.Bytes()
			if err != nil {
				t.Fatalf("clangd: %v\n%s", err, logs.String())
			}
			for _, text := range []string{
				`"filterText":"esp_timer_get_time"`, `gpio_set_level(${1:`, `#include \"esp_timer.h\"`, `#include \"esp_wifi.h\"`,
				`#include \"sdkconfig.h\"`, `CONFIG_FREERTOS_HZ = `, `CONFIG_LOG_DEFAULT_LEVEL = `, `menuconfig →`,
			} {
				if !bytes.Contains(out, []byte(text)) {
					t.Errorf("missing completion %q in %s\n%s", text, out, logs.String())
				}
			}
		})
	}
	t.Run("fix and reconfigure", func(t *testing.T) {
		const src = `#include "sdkconfig.h"
#include "esp_wifi.h"
#include "esp_timer.h"
#if CONFIG_FREERTOS_HZ <= 0
#error Invalid tick frequency
#endif
void app_main(void) { (void)CONFIG_LOG_DEFAULT_LEVEL; }
`
		if err := os.WriteFile("main/demo.c", []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		var output strings.Builder
		if run([]string{"check", "main/demo.c"}, &output, &output) != 1 || !strings.Contains(output.String(), "PRIV_REQUIRES esp_timer esp_wifi") {
			t.Fatalf("missing dependency preview: %s", &output)
		}
		runCommand("check", "--fix", "main/demo.c")
		runCommand("check", "main/demo.c")
		data, err := os.ReadFile("main/CMakeLists.txt")
		if err != nil || !bytes.Contains(data, []byte("PRIV_REQUIRES esp_timer esp_wifi esp_driver_gpio")) {
			t.Fatalf("unexpected dependency list %q: %v", data, err)
		}
		runCommand("check", "--fix", "main/demo.c")
		after, err := os.ReadFile("main/CMakeLists.txt")
		if err != nil || !bytes.Equal(data, after) {
			t.Fatalf("repeated fix changed CMakeLists.txt to %q: %v", after, err)
		}
		runCommand("build")
	})
}

func limitCompletionDatabase(t *testing.T) {
	t.Helper()
	// The files do not include esp_timer.h or esp_wifi.h, so only the background index
	// can supply their functions. Avoid indexing the entire SDK in CI.
	const db = "build/compile_commands.json"
	data, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	var commands []map[string]string
	if err := json.Unmarshal(data, &commands); err != nil {
		t.Fatal(err)
	}
	var subset []map[string]string
	for _, cmd := range commands {
		path := cmd["file"]
		if strings.HasSuffix(path, "/main/demo.c") || strings.HasSuffix(path, "/main/check.cpp") ||
			strings.HasSuffix(path, "/esp_timer/src/esp_timer.c") || strings.HasSuffix(path, "/esp_wifi/src/wifi_init.c") {
			subset = append(subset, cmd)
		}
	}
	if len(subset) != 4 {
		t.Fatalf("expected two application files, esp_timer.c and wifi_init.c in the compilation database, got %d entries", len(subset))
	}
	data, err = json.Marshal(subset)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db, data, 0644); err != nil {
		t.Fatal(err)
	}
}

// The clangd sync request waits for the background index before the
// completion requests for the open buffer.
const completionRequests = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{"textDocument":{"completion":{"completionItem":{"snippetSupport":true}}}}}}
---
{"jsonrpc":"2.0","method":"initialized","params":{}}
---
{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":%[1]q,"languageId":%[2]q,"version":1,"text":"#include \"driver/gpio.h\"\nvoid check(void) {\n    esp_timer_get_t;\n    gpio_set_l;\n    esp_wifi_star;\n    int cfg = CONFIG_LOG_DEFAULT_L;\n}\n#if CONFIG_FREERTOS_H\n#endif\n"}}}
---
{"jsonrpc":"2.0","id":2,"method":"sync","params":{}}
---
{"jsonrpc":"2.0","id":3,"method":"textDocument/completion","params":{"textDocument":{"uri":%[1]q},"position":{"line":2,"character":19}}}
---
{"jsonrpc":"2.0","id":4,"method":"textDocument/completion","params":{"textDocument":{"uri":%[1]q},"position":{"line":3,"character":14}}}
---
{"jsonrpc":"2.0","id":5,"method":"textDocument/completion","params":{"textDocument":{"uri":%[1]q},"position":{"line":4,"character":17}}}
---
{"jsonrpc":"2.0","id":6,"method":"textDocument/completion","params":{"textDocument":{"uri":%[1]q},"position":{"line":5,"character":34}}}
---
{"jsonrpc":"2.0","id":7,"method":"textDocument/completion","params":{"textDocument":{"uri":%[1]q},"position":{"line":7,"character":21}}}
---
{"jsonrpc":"2.0","id":8,"method":"shutdown","params":null}
---
{"jsonrpc":"2.0","method":"exit","params":null}
`
