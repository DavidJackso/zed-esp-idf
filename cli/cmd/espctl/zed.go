package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed tasks.json
var zedTasks string

func runZedTasks(args []string, out, errOut io.Writer) int {
	const usage = "Usage: espctl zed-tasks [--print]"
	if len(args) == 1 {
		switch args[0] {
		case "--print":
			if _, err := io.WriteString(out, zedTasks); err != nil {
				fmt.Fprintf(errOut, "ESP-IDF zed-tasks: %v\n", err)
				return 1
			}
			return 0
		case "-h", "--help":
			fmt.Fprintln(out, usage)
			return 0
		}
	}
	if len(args) != 0 {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if err := installZedTasks("."); err != nil {
		fmt.Fprintf(errOut, "ESP-IDF zed-tasks: %v\n", err)
		return 1
	}
	fmt.Fprintln(out, "Created .zed/tasks.json. Run task: spawn in Zed.")
	return 0
}

func installZedTasks(root string) error {
	if err := ensureZedDir(root); err != nil {
		return err
	}
	path := filepath.Join(root, ".zed", "tasks.json")
	err := createFile(path, zedTasks)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%q already exists. Use espctl zed-tasks --print to copy the tasks you need", path)
	}
	return err
}

func ensureZedDir(root string) error {
	dir := filepath.Join(root, ".zed")
	if err := os.Mkdir(dir, 0755); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a directory at %q", dir)
		}
	}

	return nil
}

func createFile(path, contents string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(contents)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}
