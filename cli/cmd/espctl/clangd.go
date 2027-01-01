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
	return runEditorSetup("clangd", args, out, errOut)
}

const extensionSettings = `{
  "languages": {
    "C": { "language_servers": ["esp-idf-lsp", "!clangd", "..."] },
    "C++": { "language_servers": ["esp-idf-lsp", "!clangd", "..."] }
  }
}
`

func runEditorSetup(command string, args []string, out, errOut io.Writer) int {
	usage := "Usage: espctl " + command + " [--print]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	printOnly := len(args) == 1 && args[0] == "--print"
	if len(args) != 0 && !printOnly {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if !printOnly && !checkProjectRoot(command, errOut) {
		return 1
	}
	if command == "setup" && !printOnly {
		data, err := os.ReadFile("CMakeLists.txt")
		if err != nil || !strings.Contains(string(data), "project.cmake") {
			fmt.Fprintln(errOut, "Run espctl setup in an ESP-IDF project that includes project.cmake")
			return 1
		}
	}
	if err := configureEditor(".", command, printOnly, out, errOut); err != nil {
		fmt.Fprintf(errOut, "ESP-IDF %s: %v\n", command, err)
		return 1
	}
	return 0
}

func configureClangd(root string, printOnly bool, out, errOut io.Writer) error {
	return configureEditor(root, "clangd", printOnly, out, errOut)
}

func configureEditor(root, command string, printOnly bool, out, errOut io.Writer) error {
	extension := command == "setup"
	if extension && printOnly {
		return printSettings(out, extensionSettings)
	}
	env, err := loadEnvironment(errOut)
	if err != nil {
		return err
	}
	settings, err := env.clangdSettings()
	if err != nil {
		return err
	}
	if printOnly {
		return printSettings(out, settings)
	}
	legacy := settings
	if extension {
		settings = extensionSettings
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
				if (err == nil && string(data) == old) || (extension && string(data) == legacy) {
					previous = data
					continue
				}
			}
		}
		return fmt.Errorf("%q already exists. Run espctl %s --print to merge settings manually", file.path, command)
	}

	db := filepath.Join(root, "build", "compile_commands.json")
	_, dbErr := os.Stat(db)
	_, metaErr := os.Stat(filepath.Join(root, "build", "project_description.json"))
	if errors.Is(dbErr, os.ErrNotExist) || (extension && errors.Is(metaErr, os.ErrNotExist)) {
		fmt.Fprintln(out, "Generating the ESP-IDF compilation database...")
		if code := env.runIDF([]string{"-C", root, "reconfigure"}, out, errOut); code != 0 {
			return fmt.Errorf("idf.py reconfigure failed (exit %d)", code)
		}
	}
	if info, err := os.Stat(db); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("missing or empty %q. Run espctl reconfigure", db)
	}
	if extension {
		p, err := readProject()
		if err != nil {
			return fmt.Errorf("%w. Run espctl reconfigure", err)
		}
		if filepath.Clean(p.SDK) != filepath.Clean(env.sdk.path) {
			return fmt.Errorf("build uses %s, selected SDK is %s. Select the matching SDK or regenerate the build", p.SDK, env.sdk.path)
		}
		if _, _, err := readDatabase(""); err != nil {
			return fmt.Errorf("%w. Run espctl reconfigure", err)
		}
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

func printSettings(out io.Writer, settings string) error {
	_, err := fmt.Fprintf(out, "--- .zed/settings.json ---\n%s\n--- .clangd ---\n%s", settings, clangdConfig)
	return err
}

func (e sdkEnvironment) clangdSettings() (string, error) {
	return e.editorSettings(true)
}

func (e sdkEnvironment) clangdCommand() (string, []string, error) {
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
		return "", nil, errors.New("install esp-clangd and an ESP-IDF GCC toolchain in the selected SDK")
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
		return "", nil, errors.New("Clang builtin headers missing. Install esp-clang-libs in the selected SDK")
	}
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
	return clangd, args, nil
}

func (e sdkEnvironment) editorSettings(withIncludes bool) (string, error) {
	clangd, args, err := e.clangdCommand()
	if err != nil {
		return "", err
	}
	launcher := clangd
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
