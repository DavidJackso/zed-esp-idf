package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type zedTestSettings struct {
	LSP map[string]struct {
		Binary struct {
			Path      string
			Arguments []string
		}
	}
	Signature     bool `json:"auto_signature_help"`
	Completions   bool `json:"show_completions_on_input"`
	Documentation bool `json:"show_completion_documentation"`
}

func readZedSettings(t *testing.T) zedTestSettings {
	t.Helper()
	data, err := os.ReadFile(".zed/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	var settings zedTestSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestClangdSetup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses Linux SDK executables")
	}
	project := filepath.Join(t.TempDir(), "project with spaces")
	sdk := filepath.Join(t.TempDir(), "SDK with spaces")
	fakeSDK(t, sdk)
	venv, tools, lib := filepath.Join(sdk, "python"), filepath.Join(sdk, "bin"), filepath.Join(sdk, "lib")
	resource := filepath.Join(lib, "clang", "21")
	write := func(path, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(project, "CMakeLists.txt"), "")
	changeDir(t, project)
	write(filepath.Join(venv, "bin", "python"), `#!/bin/sh
[ "$1" = "$IDF_PATH/tools/idf.py" ] && [ "$2" = -C ] && [ "$3" = . ] && [ "$4" = reconfigure ] || exit 4
[ ! -e build/compile_commands.json ] || exit 5
mkdir -p build && echo '[]' > build/compile_commands.json
`)
	t.Setenv("IDF_PATH", sdk)
	t.Setenv("VIRTUAL_ENV", venv)
	t.Setenv("IDF_PYTHON_ENV_PATH", venv)
	t.Setenv("PATH", tools+":/bin")
	t.Setenv("ESP_CLANG_LIBS_PATH", lib)
	write(filepath.Join(tools, "clangd"), "")
	for _, name := range []string{"xtensa-esp32-elf-gcc", "riscv32-esp-elf-g++", "other-gcc"} {
		write(filepath.Join(tools, name), "")
	}
	write(filepath.Join(resource, "include", "stddef.h"), "")
	runSetup := func(want int, args ...string) string {
		t.Helper()
		var out, stderr strings.Builder
		if code := run(append([]string{"clangd"}, args...), &out, &stderr); code != want {
			t.Fatalf("exit %d, want %d, stderr %q", code, want, &stderr)
		}
		return out.String() + stderr.String()
	}
	preview := runSetup(0, "--print")
	if !strings.Contains(preview, "CompilationDatabase: build") || !strings.Contains(preview, "settings.json") {
		t.Fatalf("missing preview: %s", preview)
	}
	for _, path := range []string{".zed", ".clangd", "build"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s after --print", path)
		}
	}
	t.Run("preserve existing settings", func(t *testing.T) {
		other := t.TempDir()
		changeDir(t, other)
		write("CMakeLists.txt", "")
		write(".zed/settings.json", "{// personal settings\n}")
		if !strings.Contains(runSetup(1), "--print") {
			t.Fatal("expected guidance to review the settings")
		}
		data, err := os.ReadFile(".zed/settings.json")
		if err != nil || string(data) != "{// personal settings\n}" {
			t.Fatalf("changed settings %q, err %v", data, err)
		}
		if _, err := os.Stat(".clangd"); !os.IsNotExist(err) {
			t.Fatalf("unexpected .clangd, err %v", err)
		}
	})
	old, err := (sdkEnvironment{vars: os.Environ()}).editorSettings(false)
	if err != nil {
		t.Fatal(err)
	}
	write(".zed/settings.json", old)
	runSetup(0)
	runSetup(0)
	if data, err := os.ReadFile(".clangd"); err != nil || string(data) != clangdConfig {
		t.Fatalf("unexpected .clangd %q, err %v", data, err)
	}
	settings := readZedSettings(t)
	b := settings.LSP["clangd"].Binary
	if filepath.Base(b.Path) != "espctl" || len(b.Arguments) < 2 || b.Arguments[0] != "lsp" || b.Arguments[1] != filepath.Join(tools, "clangd") || !settings.Signature || !settings.Completions || !settings.Documentation {
		t.Fatalf("unexpected Zed settings %+v", settings)
	}
	for _, arg := range []string{
		"--resource-dir=" + resource,
		"--query-driver=" + tools + "/xtensa-esp32-elf-gcc," + tools + "/riscv32-esp-elf-g++",
		"--compile-commands-dir=build", "--background-index", "--header-insertion=iwyu",
		"--completion-style=detailed", "--limit-results=300", "--function-arg-placeholders=1",
	} {
		if !slices.Contains(b.Arguments, arg) {
			t.Errorf("missing clangd argument %q in %v", arg, b.Arguments)
		}
	}
}

func TestClangdMissingTools(t *testing.T) {
	env := sdkEnvironment{vars: []string{"PATH=" + t.TempDir()}}
	if _, err := env.clangdSettings(); err == nil || !strings.Contains(err.Error(), "esp-clangd") {
		t.Errorf("missing clangd: %v", err)
	}
	if code := run([]string{"clangd", "--force"}, io.Discard, io.Discard); code != 2 {
		t.Errorf("unexpected argument accepted, exit %d", code)
	}
}
