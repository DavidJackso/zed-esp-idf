package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// These snippets use numbered placeholders with literal defaults and a final $0.
var snippetField = regexp.MustCompile(`\$\{([1-9][0-9]*):([^{}$]+)\}`)

func readSnippets(t *testing.T, language string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "snippets", language+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]struct {
		Prefix, Description string
		Body                []string
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	result := make(map[string]string)
	for name, entry := range entries {
		body := strings.Join(entry.Body, "\n")
		if !strings.HasPrefix(entry.Prefix, "esp_") || entry.Description == "" || strings.Count(body, "$0") != 1 {
			t.Fatalf("invalid %s snippet %q", language, name)
		}
		if _, exists := result[entry.Prefix]; exists {
			t.Fatalf("duplicate prefix %q", entry.Prefix)
		}
		defaults := map[string]string{}
		for _, match := range snippetField.FindAllStringSubmatch(body, -1) {
			if prev, ok := defaults[match[1]]; ok && prev != match[2] {
				t.Fatalf("inconsistent linked edit in %q: %q and %q", name, prev, match[2])
			}
			defaults[match[1]] = match[2]
		}
		body = snippetField.ReplaceAllString(body, "${2}")
		if strings.Contains(strings.ReplaceAll(body, "$0", ""), "$") {
			t.Fatalf("unresolved field in %q: %s", name, body)
		}
		result[entry.Prefix] = body
	}
	return result
}

func TestZedSnippets(t *testing.T) {
	c, cpp := readSnippets(t, "c"), readSnippets(t, "c++")
	if len(c) == 0 || len(c) != len(cpp) {
		t.Fatalf("different snippet sets: %d C, %d C++", len(c), len(cpp))
	}
	for prefix, body := range c {
		want := strings.ReplaceAll(body, "void app_main(void)", `extern "C" void app_main(void)`)
		if cpp[prefix] != want {
			t.Errorf("C++ variant of %s is missing or out of sync", prefix)
		}
	}
}

// Run the real SDK only on request. Build in a temporary project, with no board.
func TestSnippetFirmware(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("ESPCTL_TEST_SDK") != "1" {
		t.Skip("set ESPCTL_TEST_SDK=1 to build the snippets with the installed ESP-IDF")
	}
	c, cpp := readSnippets(t, "c"), readSnippets(t, "c++")
	changeDir(t, t.TempDir())
	runCommand := func(args ...string) {
		t.Helper()
		var output strings.Builder
		if code := run(args, &output, &output); code != 0 {
			t.Fatalf("%v exit %d: %s", args, code, &output)
		}
	}
	runCommand("init", "--cpp", "demo")
	changeDir(t, "demo")
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join("main", name), []byte(src+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		file     string
		snippets map[string]string
	}{{"demo.cpp", cpp}, {"demo.c", c}} {
		t.Logf("Building %s", test.file)
		s := test.snippets
		write("CMakeLists.txt", `idf_component_register(SRCS "`+test.file+`" PRIV_REQUIRES esp_driver_gpio)`)
		write(test.file, strings.ReplaceAll(s["esp_blink"], "$0", ""))
		runCommand("build")
		statements := strings.Join([]string{
			s["esp_gpio_out"], s["esp_gpio_in"], s["esp_gpio_write"], s["esp_gpio_read"],
			"(void)level;", "esp_err_t result = ESP_OK;", s["esp_check"],
			s["esp_logi"], s["esp_loge"], s["esp_task_start"], s["esp_delay"],
		}, "\n")
		src := s["esp_headers"] + "\n" + s["esp_task"] + "\n" + strings.Replace(s["esp_main"], "$0", statements, 1)
		write(test.file, strings.ReplaceAll(src, "$0", ""))
		runCommand("build")
	}
}
