package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var projectNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func runInit(args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(errOut)
	if helpRequested(args) {
		flags.SetOutput(out)
	}
	zed := flags.Bool("zed", false, "Install Zed tasks and configure C/C++ completions")
	cpp := flags.Bool("cpp", false, "Use the ESP-IDF C++ template")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: espctl init [--zed] [--cpp] [NAME]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	var name string
	switch flags.NArg() {
	case 0:
		fmt.Fprint(out, "Project name: ")
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			fmt.Fprintf(errOut, "ESP-IDF init: read project name: %v\n", err)
			return 1
		}
		name = strings.TrimSpace(line)
	case 1:
		name = flags.Arg(0)
	default:
		flags.Usage()
		return 2
	}
	if !projectNamePattern.MatchString(name) {
		fmt.Fprintln(errOut, "Project name must start with a letter or digit and contain only letters, digits, underscores or hyphens")
		return 2
	}
	path, err := filepath.Abs(name)
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF init: %v\n", err)
		return 1
	}
	// Reserve a new directory so concurrent init commands cannot write the same project.
	if err := os.Mkdir(path, 0755); err != nil {
		fmt.Fprintf(errOut, "ESP-IDF init: cannot create %q: %v\n", path, err)
		return 1
	}
	createArgs := []string{"create-project", "--path", path}
	if *cpp {
		createArgs = append(createArgs, "--cpp")
	}
	if code := runIDF("init", append(createArgs, name), out, errOut); code != 0 {
		if entries, err := os.ReadDir(path); err == nil && len(entries) == 0 {
			_ = os.Remove(path)
		}
		return code
	}
	if *zed {
		if err := installZedTasks(path); err != nil {
			fmt.Fprintf(errOut, "Project created at %q, but Zed task installation failed: %v\n", path, err)
			return 1
		}
		if err := configureClangd(path, false, out, errOut); err != nil {
			fmt.Fprintf(errOut, "Project and tasks created. C/C++ setup failed: %v\nRetry with espctl clangd in the project directory.\n", err)
		}
	}
	fmt.Fprintf(out, "Open %q in Zed and run ESP-IDF: Build.\n", path)
	return 0
}
