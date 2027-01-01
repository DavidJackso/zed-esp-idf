package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExtensionCommands(t *testing.T) {
	changeDir(t, t.TempDir())
	t.Setenv("IDF_PATH", "missing")
	for _, test := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"version"}, 0, "espctl 0.2.0\n"},
		{[]string{"version", "other"}, 2, "Usage:"},
		{[]string{"setup", "--print"}, 0, "esp-idf-lsp"},
		{[]string{"setup", "--force"}, 2, "Usage:"},
		{[]string{"setup"}, 1, "CMakeLists.txt"},
		{[]string{"lsp", "--auto", "anything"}, 2, "Usage:"},
	} {
		var out strings.Builder
		if code := run(test.args, &out, &out); code != test.code || !strings.Contains(out.String(), test.want) {
			t.Fatalf("%v: %d %q", test.args, code, out.String())
		}
	}
	if err := os.WriteFile("CMakeLists.txt", []byte("project(other)"), 0644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if run([]string{"setup"}, &out, &out) != 1 || !strings.Contains(out.String(), "project.cmake") {
		t.Fatal(out.String())
	}
	for _, name := range []string{"build", ".zed", ".clangd"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
}

func TestExtensionSetup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux toolchain")
	}
	root := t.TempDir()
	changeDir(t, root)
	sdk := filepath.Join(t.TempDir(), "fake SDK")
	fakeSDK(t, sdk)
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write("CMakeLists.txt", "include($ENV{IDF_PATH}/tools/cmake/project.cmake)")
	write(filepath.Join(sdk, "bin", "clangd"), `#!/bin/sh
echo "$@" > flags
printf 'Content-Length: 2\r\n\r\n{}'
`)
	write(filepath.Join(sdk, "bin", "xtensa-esp32-elf-gcc"), "")
	write(filepath.Join(sdk, "lib", "clang", "21", "include", "stddef.h"), "")
	t.Setenv("IDF_PATH", sdk)
	t.Setenv("IDF_PYTHON_ENV_PATH", sdk)
	t.Setenv("VIRTUAL_ENV", sdk)
	t.Setenv("ESP_CLANG_LIBS_PATH", filepath.Join(sdk, "lib"))
	t.Setenv("PATH", filepath.Join(sdk, "bin")+":/bin")
	write("build/compile_commands.json", `[{"file":"main.c","command":"gcc main.c"}]`)
	meta, err := json.Marshal(project{Root: root, SDK: sdk, Components: map[string]component{"main": {}}})
	if err != nil {
		t.Fatal(err)
	}
	write("build/project_description.json", string(meta))
	var logs strings.Builder
	for _, cmd := range []string{"clangd", "setup", "setup", "check"} {
		if run([]string{cmd}, &logs, &logs) != 0 {
			t.Fatal(logs.String())
		}
	}
	var settings struct {
		Languages map[string]struct {
			Servers []string `json:"language_servers"`
		}
	}
	data, err := os.ReadFile(".zed/settings.json")
	if err != nil || json.Unmarshal(data, &settings) != nil {
		t.Fatal(err, string(data))
	}
	for _, lang := range []string{"C", "C++"} {
		if strings.Join(settings.Languages[lang].Servers, ",") != "esp-idf-lsp,!clangd,..." {
			t.Fatal(settings)
		}
	}
	var out strings.Builder
	if runLSP([]string{"--auto"}, strings.NewReader(""), &out, &logs) != 0 || out.String() != "Content-Length: 2\r\n\r\n{}" {
		t.Fatal(out.String(), logs.String())
	}
	flags, err := os.ReadFile("flags")
	if err != nil || !strings.Contains(string(flags), "--header-insertion=iwyu") || !strings.Contains(string(flags), "--query-driver=") {
		t.Fatal(string(flags), err)
	}
	write(".zed/settings.json", "// custom")
	if run([]string{"setup"}, &logs, &logs) != 1 || !strings.Contains(logs.String(), "setup --print") {
		t.Fatal(logs.String())
	}
	if data, _ := os.ReadFile(".zed/settings.json"); string(data) != "// custom" {
		t.Fatal(string(data))
	}
}
