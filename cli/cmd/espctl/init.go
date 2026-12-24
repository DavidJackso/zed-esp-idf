package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var projectNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func runInit(args []string, in io.Reader, out, errOut io.Writer) int {
	const usage = "Usage: espctl init [NAME]"
	var name string
	switch len(args) {
	case 0:
		fmt.Fprint(out, "Project name: ")
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			fmt.Fprintf(errOut, "ESP-IDF init: read project name: %v\n", err)
			return 1
		}
		name = strings.TrimSpace(line)
	case 1:
		if args[0] == "-h" || args[0] == "--help" {
			fmt.Fprintln(out, usage)
			return 0
		}
		name = args[0]
	default:
		fmt.Fprintln(errOut, usage)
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
	if code := runIDF("init", []string{"create-project", "--path", path, name}, out, errOut); code != 0 {
		if entries, err := os.ReadDir(path); err == nil && len(entries) == 0 {
			_ = os.Remove(path)
		}
		return code
	}
	fmt.Fprintf(out, "Open %q in Zed and run ESP-IDF: Build.\n", path)
	return 0
}
