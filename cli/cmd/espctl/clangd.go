package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed clangd.yaml
var clangdConfig string

func runClangd(args []string, out, errOut io.Writer) int {
	const usage = "Usage: espctl clangd [--print]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	printOnly := len(args) == 1 && args[0] == "--print"
	if len(args) != 0 && !printOnly {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if !printOnly && !checkProjectRoot("clangd", errOut) {
		return 1
	}
	if err := configureClangd(".", printOnly, out, errOut); err != nil {
		fmt.Fprintf(errOut, "ESP-IDF clangd: %v\n", err)
		return 1
	}
	return 0
}

func configureClangd(root string, printOnly bool, out, errOut io.Writer) error {
	env, err := loadEnvironment(errOut)
	if err != nil {
		return err
	}
	settings, err := env.clangdSettings()
	if err != nil {
		return err
	}
	if printOnly {
		_, err := fmt.Fprintf(out, "--- .zed/settings.json ---\n%s\n--- .clangd ---\n%s", settings, clangdConfig)
		return err
	}

	if err := ensureZedDir(root); err != nil {
		return err
	}
	files := []struct{ path, contents string }{
		{filepath.Join(root, ".zed", "settings.json"), settings},
		{filepath.Join(root, ".clangd"), clangdConfig},
	}
	// Check both files first. Never reserialize user JSONC or YAML.
	var missing []int
	var previous []byte
	for i, file := range files {
		info, err := os.Lstat(file.path)
		if errors.Is(err, os.ErrNotExist) {
			missing = append(missing, i)
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(file.path)
			if err != nil {
				return err
			}
			if string(data) == file.contents {
				continue
			}
			// Upgrade only an exact, unmodified configuration from the
			// previous release, using the same SDK and compiler paths.
			if i == 0 {
				old, err := env.editorSettings(false)
				if err == nil && string(data) == old {
					previous = data
					continue
				}
			}
		}
		return fmt.Errorf("%q already exists. Run espctl clangd --print to merge settings manually", file.path)
	}

	db := filepath.Join(root, "build", "compile_commands.json")
	if _, err := os.Stat(db); errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(out, "Generating the ESP-IDF compilation database...")
		if code := env.runIDF([]string{"-C", root, "reconfigure"}, out, errOut); code != 0 {
			return fmt.Errorf("idf.py reconfigure failed (exit %d)", code)
		}
	}
	if info, err := os.Stat(db); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("missing or empty %q. Run espctl reconfigure", db)
	}
	for _, i := range missing {
		if err := createFile(files[i].path, files[i].contents); err != nil {
			return err
		}
	}
	if previous != nil {
		if err := replaceUnchanged(files[0].path, previous, []byte(settings)); err != nil {
			return err
		}
	}
	fmt.Fprintln(out, "ESP-IDF C/C++ completions configured. Restart the language server if the project is already open.")
	return nil
}

func (e sdkEnvironment) clangdSettings() (string, error) {
	return e.editorSettings(true)
}

func (e sdkEnvironment) editorSettings(withIncludes bool) (string, error) {
	var clangd, clang string
	var drivers []string
	// Only allow specific Espressif drivers found in the activated toolchain.
	// Never let a project-supplied compilation database choose arbitrary executables.
	for _, dir := range filepath.SplitList(e.get("PATH")) {
		if !filepath.IsAbs(dir) || strings.ContainsAny(dir, ",*?[]\\") {
			continue
		}
		if clangd == "" && executable(filepath.Join(dir, "clangd")) {
			clangd = filepath.Join(dir, "clangd")
		}
		if clang == "" && executable(filepath.Join(dir, "clang")) {
			clang = filepath.Join(dir, "clang")
		}
		for _, prefix := range []string{"xtensa-esp*-elf-", "riscv32-esp-elf-"} {
			for _, tool := range []string{"gcc", "g++"} {
				matches, _ := filepath.Glob(filepath.Join(dir, prefix+tool))
				for _, path := range matches {
					if !strings.ContainsAny(path, ",*?[]\\") && executable(path) {
						drivers = append(drivers, path)
					}
				}
			}
		}
	}
	if clangd == "" || len(drivers) == 0 {
		return "", errors.New("install esp-clangd and an ESP-IDF GCC toolchain in the selected SDK")
	}
	var resourceDir string
	// EIM installs clangd and the built-in headers in separate packages.
	for _, lib := range []string{e.get("ESP_CLANG_LIBS_PATH"), compilerLib(clangd), compilerLib(clang)} {
		if !filepath.IsAbs(lib) {
			continue
		}
		headers, _ := filepath.Glob(filepath.Join(lib, "clang", "*", "include", "stddef.h"))
		if len(headers) == 1 {
			resourceDir = filepath.Dir(filepath.Dir(headers[0]))
			break
		}
	}
	if resourceDir == "" {
		return "", errors.New("Clang builtin headers missing. Install esp-clang-libs in the selected SDK")
	}
	launcher := clangd
	args := []string{
		"--query-driver=" + strings.Join(drivers, ","),
		"--resource-dir=" + resourceDir,
		// Zed starts clangd in the project root. Project .clangd settings
		// alone don't cover SDK sources located outside that directory.
		"--compile-commands-dir=build",
		"--background-index",
		"--completion-style=detailed",
		"--limit-results=300",
		"--function-arg-placeholders=1",
	}
	if withIncludes {
		launcher = "espctl"
		if path, err := exec.LookPath(launcher); err == nil && filepath.IsAbs(path) {
			launcher = path
		}
		args = append([]string{"lsp", clangd, "--header-insertion=iwyu"}, args...)
	}
	settings := map[string]any{
		"lsp": map[string]any{"clangd": map[string]any{"binary": map[string]any{
			"path": launcher, "arguments": args,
		}}},
		"auto_signature_help":           true,
		"show_completions_on_input":     true,
		"show_completion_documentation": true,
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	return string(data) + "\n", err
}

func compilerLib(binary string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(binary)), "lib")
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}
