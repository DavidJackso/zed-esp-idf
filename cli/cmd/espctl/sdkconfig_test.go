package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigCache(t *testing.T) {
	changeDir(t, t.TempDir())
	if err := os.MkdirAll(filepath.Dir(configHeader), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var cache configCache
	if got := cache.load(); len(got) != 0 {
		t.Fatal(got)
	}
	write(configHeader, "#define CONFIG_HZ 100\r\n#define CONFIG_PASSWORD \"private test value\"\r\n#define CONFIG_HZ 100\r\n")
	write(configMenus, `[{"title":"FreeRTOS","children":[{"name":"HZ","title":"Tick frequency","help":"Set tick rate","range":[1,1000]},{"name":"INACTIVE","title":"Hidden"}]}]`)
	got := cache.load()
	if len(got) != 2 || got[0].name != "CONFIG_HZ" || got[0].value != "100" || got[0].menu != "FreeRTOS → Tick frequency" || got[0].help != "Range 1 … 1000\n\nSet tick rate" || got[1].value != "" {
		t.Fatalf("invalid options: %+v", got)
	}
	if again := cache.load(); &again[0] != &got[0] {
		t.Fatal("unchanged files were reparsed")
	}
	write(configMenus, "incomplete json")
	if opt := cache.load()[0]; opt.menu != "" || opt.value != "100" {
		t.Fatalf("optional metadata: %+v", opt)
	}
	write(configHeader, "#define CONFIG_HZ 1000\n")
	if got := cache.load(); len(got) != 1 || got[0].value != "1000" {
		t.Fatal("did not reload sdkconfig.h")
	}
	if err := os.Remove(configHeader); err != nil {
		t.Fatal(err)
	}
	if got := cache.load(); len(got) != 0 {
		t.Fatal("stale config after clean")
	}
}

func TestConfigPrefix(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"#if CONFIG_FRE", "CONFIG_FRE"},
		{"#ifdef CONFIG_", "CONFIG_"},
		{"#elif defined(CONFIG_LOG_", "CONFIG_LOG_"},
		{"int hz = CONFIG_HZ", "CONFIG_HZ"},
		{"/* ok */ CONFIG_HZ", "CONFIG_HZ"},
		{"#include <CONFIG_", ""}, {"#define CONFIG_HZ", ""}, {"#undef CONFIG_HZ", ""},
		{"// CONFIG_TEST", ""}, {"/* CONFIG_X", ""}, {`const char *s = "CONFIG_HZ`, ""},
		{"MACRO_CONFIG_HZ", ""}, {"CONFIG", ""}, {"int a = 0;", ""},
	} {
		r := completionRequest{text: tc.text, cursor: position{0, len(tc.text)}}
		if got := r.configPrefix(); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestConfigCompletionEdits(t *testing.T) {
	options := []configOption{{name: "CONFIG_HZ", value: "100", menu: "FreeRTOS", help: "Tick rate"}}
	text := "// Зед\r\n#if CONFIG_H"
	r := completionRequest{text, position{1, 12}}
	for _, result := range []string{"null", "[]", `{"isIncomplete":false,"items":[]}`} {
		body := []byte(`{"jsonrpc":"2.0","id":9,"result":` + result + `}`)
		got := r.configCompletions(body, r.configPrefix(), options)
		type edit struct {
			Range   struct{ Start, End position }
			NewText string
		}
		var reply struct {
			Result struct {
				Items []struct {
					TextEdit            edit
					AdditionalTextEdits []edit
					Documentation       struct{ Value string }
				}
			}
		}
		if err := json.Unmarshal(got, &reply); err != nil || len(reply.Result.Items) != 1 {
			t.Fatalf("invalid result %s: %v", got, err)
		}
		item := reply.Result.Items[0]
		if item.TextEdit.NewText != "CONFIG_HZ" || item.TextEdit.Range.Start != (position{1, 4}) || item.TextEdit.Range.End != r.cursor ||
			len(item.AdditionalTextEdits) != 1 || item.AdditionalTextEdits[0].NewText != "#include \"sdkconfig.h\"\r\n" ||
			item.AdditionalTextEdits[0].Range.Start != (position{1, 0}) || !strings.Contains(item.Documentation.Value, "CONFIG_HZ = 100") ||
			!strings.Contains(item.Documentation.Value, "Tick rate") {
			t.Errorf("unexpected completion %s", got)
		}
	}
	orig := []byte(`{"id":9,"result":{"isIncomplete":true,"items":[{"filterText":"CONFIG_HZ","label":"•CONFIG_HZ","additionalTextEdits":[{"newText":"native"}],"sortText":"a"},{"label":"other"}]}}`)
	merged := r.configCompletions(orig, "CONFIG_H", options)
	if bytes.Count(merged, []byte(`"filterText":"CONFIG_HZ"`)) != 1 || !bytes.Contains(merged, []byte("native")) || !bytes.Contains(merged, []byte("other")) || !bytes.Contains(merged, []byte(`"isIncomplete":true`)) {
		t.Fatal(string(merged))
	}
	errMsg := []byte(`{"id":9,"error":{"code":-32800}}`)
	if !bytes.Equal(errMsg, r.configCompletions(errMsg, "CONFIG_H", options)) {
		t.Fatal("rewrote error")
	}
	r = completionRequest{"#include \"sdkconfig.h\"\nint x=CONFIG_H", position{1, 14}}
	if got := r.configCompletions([]byte(`{"result":[]}`), r.configPrefix(), options); bytes.Contains(got, []byte("additionalTextEdits")) || !bytes.Contains(got, []byte("CONFIG_HZ")) {
		t.Fatal(string(got))
	}
}

func TestConfigResultLimit(t *testing.T) {
	var options []configOption
	for n := 0; n < 310; n++ {
		options = append(options, configOption{name: fmt.Sprintf("CONFIG_OPT_%03d", n)})
	}
	req := completionRequest{"#if CONFIG_", position{0, 11}}
	raw := req.configCompletions([]byte(`{"result":[]}`), req.configPrefix(), options)
	var response struct {
		Result struct {
			Items        []json.RawMessage
			IsIncomplete bool
		}
	}
	if err := json.Unmarshal(raw, &response); err != nil || !response.Result.IsIncomplete || len(response.Result.Items) != 300 {
		t.Fatalf("unexpected result: %v, %d items", err, len(response.Result.Items))
	}
	req = completionRequest{"#if CONFIG_OPT_309", position{0, 18}}
	if !strings.Contains(string(req.configCompletions([]byte(`{"result":[]}`), req.configPrefix(), options)), "CONFIG_OPT_309") {
		t.Fatal("lost narrow match after broad query")
	}
}
