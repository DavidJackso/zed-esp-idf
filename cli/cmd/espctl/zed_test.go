package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestZedTasks(t *testing.T) {
	changeDir(t, t.TempDir())
	t.Setenv("IDF_PATH", "unused")
	var out, errOut strings.Builder
	if code := run([]string{"zed-tasks", "--print"}, &out, &errOut); code != 0 {
		t.Fatalf("print exit %d: %s", code, &errOut)
	}
	if _, err := os.Stat(".zed"); !os.IsNotExist(err) {
		t.Fatalf("--print should leave the directory untouched, stat error %v", err)
	}
	template := out.String()
	var tasks []struct {
		Label, Command, Cwd string
		Args                []string
	}
	if err := json.Unmarshal([]byte(template), &tasks); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"ESP-IDF: Doctor":                   {"doctor"},
		"ESP-IDF: Init Project":             {"init", "--zed"},
		"ESP-IDF: Init C++ Project":         {"init", "--zed", "--cpp"},
		"ESP-IDF: Configure C/C++ (clangd)": {"clangd"},
		"ESP-IDF: Check C/C++ File":         {"check", "--", "$ZED_FILE"},
		"ESP-IDF: Fix Dependencies":         {"check", "--fix", "--", "$ZED_FILE"},
		"ESP-IDF: Ports":                    {"ports"},
		"ESP-IDF: Set Port":                 {"set-port"},
		"ESP-IDF: Detect Chip":              {"detect"},
		"ESP-IDF: Set Target":               {"set-target"},
		"ESP-IDF: Menuconfig":               {"menuconfig"},
		"ESP-IDF: Reconfigure":              {"reconfigure"},
		"ESP-IDF: Build":                    {"build"},
		"ESP-IDF: Size":                     {"size"},
		"ESP-IDF: Flash":                    {"flash"},
		"ESP-IDF: Monitor":                  {"monitor"},
		"ESP-IDF: Flash & Monitor":          {"flash-monitor"},
		"ESP-IDF: Clean":                    {"clean"},
		"ESP-IDF: Full Clean":               {"fullclean"},
		"ESP-IDF: Erase Flash":              {"erase-flash"},
	}
	for _, task := range tasks {
		args, ok := want[task.Label]
		if !ok || task.Command != "espctl" || task.Cwd != "$ZED_WORKTREE_ROOT" || !slices.Equal(task.Args, args) {
			t.Errorf("unexpected task %+v", task)
			continue
		}
		var help, stderr strings.Builder
		if code := run([]string{args[0], "--help"}, &help, &stderr); code != 0 || !strings.Contains(help.String(), "Usage: espctl "+args[0]) {
			t.Errorf("%s help exit %d, stdout %q, stderr %q", task.Label, code, &help, &stderr)
		}
		delete(want, task.Label)
	}
	if len(want) > 0 {
		t.Errorf("missing tasks %v", want)
	}

	if code := run([]string{"zed-tasks"}, &out, &errOut); code != 0 {
		t.Fatalf("install exit %d: %s", code, &errOut)
	}
	path := filepath.Join(".zed", "tasks.json")
	if data, err := os.ReadFile(path); err != nil || string(data) != template {
		t.Fatalf("installed tasks %q, error %v", data, err)
	}
	const custom = "[\n  // User's own tasks\n]\n"
	if err := os.WriteFile(path, []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"zed-tasks"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "--print") {
		t.Fatalf("duplicate install exit %d: %s", code, &errOut)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != custom {
		t.Fatalf("existing task file changed to %q, error %v", data, err)
	}
}

func TestZedTasksRejectsSymlink(t *testing.T) {
	root, external := t.TempDir(), t.TempDir()
	if err := os.Symlink(external, filepath.Join(root, ".zed")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := installZedTasks(root); err == nil {
		t.Fatal("expected an error for a symlinked .zed")
	}
	if _, err := os.Stat(filepath.Join(external, "tasks.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected file outside the project, stat error %v", err)
	}
}
