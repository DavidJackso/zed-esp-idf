package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func runCheck(args []string, out, errOut io.Writer) int {
	const usage = "Usage: espctl check [--fix] [FILE]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(errOut)
	fix := flags.Bool("fix", false, "Add missing private dependencies and reconfigure")
	if flags.Parse(args) != nil || flags.NArg() > 1 || (*fix && flags.NArg() != 1) {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if !checkProjectRoot("check", errOut) {
		return 1
	}
	if err := checkSetup(flags.Arg(0), *fix, out, errOut); err != nil {
		fmt.Fprintln(errOut, "ESP-IDF check:", err)
		return 1
	}
	return 0
}

func checkSetup(file string, fix bool, out, errOut io.Writer) error {
	env, err := loadEnvironment(errOut)
	if err != nil {
		return err
	}
	settings, err := env.clangdSettings()
	if err != nil {
		return err
	}
	p, err := readProject()
	if err != nil {
		return fmt.Errorf("%w. Run espctl reconfigure", err)
	}
	if filepath.Clean(env.sdk.path) != filepath.Clean(p.SDK) {
		return fmt.Errorf("build uses %s, selected SDK is %s. Select the matching SDK or regenerate the build", p.SDK, env.sdk.path)
	}
	fmt.Fprintf(out, "SDK %s, target %s\n", p.SDK, p.Target)
	var configErr error
	for _, f := range []struct{ name, want string }{{".zed/settings.json", settings}, {".clangd", clangdConfig}} {
		data, err := os.ReadFile(f.name)
		if os.IsNotExist(err) {
			configErr = errors.Join(configErr, fmt.Errorf("missing %s. Run espctl clangd", f.name))
		} else if err != nil {
			return err
		} else if f.name == ".zed/settings.json" && string(data) == extensionSettings {
			fmt.Fprintln(out, "Zed language server: esp-idf-lsp")
		} else if !bytes.Equal(data, []byte(f.want)) {
			fmt.Fprintf(out, "Custom %s. Compare with espctl clangd --print\n", f.name)
		}
	}
	if file != "" {
		file, err = filepath.Abs(file)
		if err != nil {
			return err
		}
		info, err := os.Stat(file)
		if err != nil {
			return err
		}
		if !isSource(file) || !info.Mode().IsRegular() {
			return fmt.Errorf("expected a C or C++ source file, got %s", file)
		}
	}
	n, dirs, err := readDatabase(file)
	if err != nil {
		return fmt.Errorf("%w. Check SRCS and run espctl reconfigure", err)
	}
	fmt.Fprintf(out, "Compilation database: %d commands\n", n)
	if data, err := os.ReadFile(configHeader); err != nil {
		fmt.Fprintf(out, "Cannot read %s. Run espctl reconfigure for CONFIG_* completions.\n", configHeader)
	} else {
		fmt.Fprintf(out, "CONFIG_* definitions in sdkconfig.h: %d\n", len(readConfigOptions(data)))
	}
	shards, _ := filepath.Glob("build/.cache/clangd/index/*.idx")
	if len(shards) == 0 {
		fmt.Fprintln(out, "No cached index yet. Open a C/C++ file in the trusted project in Zed.")
	} else {
		fmt.Fprintf(out, "Cached clangd index: %d files\n", len(shards))
	}
	if configErr != nil || file == "" {
		return configErr
	}
	name, c, err := p.source(file)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Component %s, source %s\n", name, file)
	missing, err := p.dependencies(file, c, dirs, out)
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		fmt.Fprintln(out, "No missing component dependencies found.")
		return nil
	}
	path := filepath.Join(c.Dir, "CMakeLists.txt")
	fmt.Fprintf(out, "%s -> PRIV_REQUIRES %s\n", path, strings.Join(missing, " "))
	if !fix {
		return fmt.Errorf("review the changes, then run espctl check --fix %q", file)
	}
	// Never patch installed SDK sources, managed components or symlinks.
	for _, target := range []string{file, path} {
		rel, err := filepath.Rel(p.Root, target)
		resolved, resolveErr := filepath.EvalSymlinks(target)
		if err != nil || resolveErr != nil || !filepath.IsLocal(rel) || resolved != target || strings.HasPrefix(rel, "managed_components/") || strings.HasPrefix(rel, "build/") {
			return fmt.Errorf("refusing to edit dependencies for %s", target)
		}
	}
	err = fixRequirements(path, missing, func() error {
		if code := env.runIDF([]string{"reconfigure"}, out, errOut); code != 0 {
			return fmt.Errorf("idf.py reconfigure failed (exit %d)", code)
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Reconfigured. Checking updated include paths...")
	return checkSetup(file, false, out, errOut)
}

func fixRequirements(path string, missing []string, reconfigure func() error) error {
	before, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	after, err := addRequirements(string(before), missing)
	if err != nil {
		return err
	}
	if err := replaceUnchanged(path, before, []byte(after)); err != nil {
		return err
	}
	if err := reconfigure(); err != nil {
		if undo := replaceUnchanged(path, []byte(after), before); undo != nil {
			return fmt.Errorf("%w. Could not restore %s: %v", err, path, undo)
		}
		return fmt.Errorf("%w. Restored %s. Run espctl reconfigure after fixing the error", err, path)
	}
	return nil
}
