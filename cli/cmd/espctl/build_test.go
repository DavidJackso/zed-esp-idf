package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func changeDir(t *testing.T, path string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Error(err)
		}
	})
}

func TestProjectCommands(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("build requires Linux")
	}
	root := t.TempDir()
	project := filepath.Join(root, "firmware project")
	sdk := filepath.Join(root, "ESP SDK")
	venv := filepath.Join(root, "Python environment")
	registry := filepath.Join(root, "eim.json")
	activation := filepath.Join(root, "EIM activate.sh")
	fakeSDK(t, sdk)
	for _, path := range []string{project, filepath.Join(venv, "bin")} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(venv, "bin", "python"), `#!/bin/sh
[ "$PWD" = "$TEST_PROJECT" ] || exit 11
[ "$1" = "$TEST_SDK/tools/idf.py" ] || exit 12
shift
if [ "$1" = create-project ]; then
    if [ "$TEST_CPP" = yes ]; then
        [ "$#" = 5 ] && [ "$4" = --cpp ] && [ "$3" = "$TEST_PROJECT/$5" ] || exit 21
    else
        [ "$#" = 4 ] && [ "$3" = "$TEST_PROJECT/$4" ] || exit 19
    fi
    [ "$2" = --path ] || exit 22
    [ -d "$3" ] || exit 20
    if [ -z "$TEST_BUILD_STATUS" ]; then
        printf '%s\n' 'new firmware project' > "$3/CMakeLists.txt"
    fi
else
    [ "$(printf '%s\n' "$@")" = "$TEST_IDF_ARGS" ] || exit 18
fi
[ "$IDF_PYTHON_ENV_PATH" = "$TEST_VENV" ] || exit 13
case "$PATH" in "$TEST_VENV/bin:"*) ;; *) exit 14 ;; esac
[ "$TEST_ACTIVATION" = "$TEST_EXPECT_ACTIVATION" ] || exit 15
printf '%s\n' 'build output'
printf '%s\n' 'build stderr' >&2
exit "${TEST_BUILD_STATUS:-0}"
`)
	write(activation, `#!/bin/bash
[ "$1" = -e ] || exit 16
printf '%s\n' "PATH=$TEST_VENV/bin" "SYSTEM_PATH=/missing" "IDF_PATH=$TEST_SDK" \
    "IDF_PYTHON_ENV_PATH=$TEST_VENV" "TEST_ACTIVATION=eim=value"
`)
	write(filepath.Join(sdk, "export.sh"), `export IDF_PYTHON_ENV_PATH="$TEST_VENV"
export PATH="$TEST_VENV/bin:$PATH"
export TEST_ACTIVATION=manual
`)
	data, err := json.Marshal(eimRegistry{Selected: "id", Installed: []eimInstall{
		{ID: "id", Path: sdk, ActivationScript: activation, Status: "finished"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	write(registry, string(data))
	changeDir(t, project)
	for key, value := range map[string]string{
		"IDF_PATH": "", "IDF_PYTHON_ENV_PATH": "", "VIRTUAL_ENV": "", "IDF_TOOLS_PATH": "",
		"ESPCTL_EIM_CONFIG": registry, "TEST_PROJECT": project, "TEST_SDK": sdk,
		"TEST_VENV": venv, "TEST_ACTIVATION": "", "TEST_BUILD_STATUS": "", "TEST_CPP": "", "ESPPORT": "/dev/ttyUSB0",
	} {
		t.Setenv(key, value)
	}

	t.Run("outside a firmware project", func(t *testing.T) {
		for _, command := range []string{"build", "menuconfig", "monitor", "flash", "flash-monitor"} {
			var out, errOut strings.Builder
			if status := run([]string{command}, &out, &errOut); status != 1 || !strings.Contains(errOut.String(), "CMakeLists.txt") {
				t.Fatalf("%s exit %d, stderr %q", command, status, errOut.String())
			}
		}
	})
	t.Run("initialize interactively before any CMakeLists", func(t *testing.T) {
		t.Setenv("TEST_EXPECT_ACTIVATION", "eim=value")
		var out, errOut strings.Builder
		status := runInit(nil, strings.NewReader("sensor-node\n"), &out, &errOut)
		if status != 0 || !strings.Contains(out.String(), "Project name: ") {
			t.Fatalf("exit %d, stdout %q, stderr %q", status, out.String(), errOut.String())
		}
		status = run([]string{"init", "sensor-node"}, &out, &errOut)
		if status != 1 || !strings.Contains(errOut.String(), "file exists") {
			t.Fatalf("duplicate project exit %d, stderr %q", status, errOut.String())
		}
		file, err := os.ReadFile(filepath.Join(project, "sensor-node", "CMakeLists.txt"))
		if err != nil || string(file) != "new firmware project\n" {
			t.Fatalf("generated project %q, error %v", file, err)
		}
		if _, err := os.Stat("sensor-node/.zed"); !os.IsNotExist(err) {
			t.Fatalf("plain init should not install Zed tasks, stat error %v", err)
		}
	})
	t.Run("initialize with Zed tasks", func(t *testing.T) {
		t.Setenv("TEST_EXPECT_ACTIVATION", "eim=value")
		t.Setenv("TEST_CPP", "yes")
		var out, errOut strings.Builder
		status := runInit([]string{"--zed", "--cpp"}, strings.NewReader("logger\n"), &out, &errOut)
		if status != 0 {
			t.Fatalf("exit %d, stderr %q", status, &errOut)
		}
		tasks, err := os.ReadFile("logger/.zed/tasks.json")
		if err != nil || string(tasks) != zedTasks {
			t.Fatalf("unexpected tasks %q, error %v", tasks, err)
		}
	})
	t.Run("reject paths and clean up empty failed projects", func(t *testing.T) {
		t.Setenv("TEST_EXPECT_ACTIVATION", "eim=value")
		t.Setenv("TEST_BUILD_STATUS", "23")
		var out, errOut strings.Builder
		if status := run([]string{"init", "../outside"}, &out, &errOut); status != 2 {
			t.Fatalf("invalid name exit %d, stderr %q", status, errOut.String())
		}
		if status := run([]string{"init", "--zed", "failed"}, &out, &errOut); status != 23 {
			t.Fatalf("failed init exit %d, stderr %q", status, errOut.String())
		}
		if _, err := os.Stat(filepath.Join(project, "failed")); !os.IsNotExist(err) {
			t.Fatalf("failed project should be absent, stat error %v", err)
		}
	})
	write(filepath.Join(project, "CMakeLists.txt"), "")
	const port = "/dev/serial/by-id/Test ESP32"
	for _, test := range []struct {
		name, activation string
		manual, active   bool
		args, wantIDF    []string
		status           int
	}{
		{name: "EIM", activation: "eim=value"},
		{name: "manual export", activation: "manual", manual: true},
		{name: "active environment", activation: "active", manual: true, active: true},
		{name: "build failure", activation: "eim=value", status: 23},
		{name: "menuconfig", activation: "eim=value", args: []string{"menuconfig"}, wantIDF: []string{"menuconfig"}},
		{name: "flash only", activation: "eim=value", args: []string{"flash", "--port", port},
			wantIDF: []string{"-p", port, "flash"}},
		{name: "monitor using ESPPORT", activation: "manual", manual: true, args: []string{"monitor"},
			wantIDF: []string{"-p", "/dev/ttyUSB0", "monitor"}},
		{name: "monitor without reset", activation: "eim=value", args: []string{"monitor", "--no-reset", "--port", port},
			wantIDF: []string{"-p", port, "monitor", "--no-reset"}},
		{name: "EIM flash and monitor", activation: "eim=value", args: []string{"flash-monitor", "--port", port},
			wantIDF: []string{"-p", port, "flash", "monitor"}},
		{name: "manual flash and monitor", activation: "manual", manual: true, args: []string{"flash-monitor"},
			wantIDF: []string{"-p", "/dev/ttyUSB0", "flash", "monitor"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TEST_EXPECT_ACTIVATION", test.activation)
			if test.manual {
				t.Setenv("IDF_PATH", sdk)
			}
			if test.active {
				t.Setenv("IDF_PYTHON_ENV_PATH", venv)
				t.Setenv("VIRTUAL_ENV", venv)
				t.Setenv("TEST_ACTIVATION", "active")
				t.Setenv("PATH", filepath.Join(venv, "bin")+":"+os.Getenv("PATH"))
			}
			if test.status != 0 {
				t.Setenv("TEST_BUILD_STATUS", "23")
			}
			if test.args == nil {
				test.args = []string{"build"}
				test.wantIDF = []string{"build"}
			}
			t.Setenv("TEST_IDF_ARGS", strings.Join(test.wantIDF, "\n"))
			var out, errOut strings.Builder
			status := run(test.args, &out, &errOut)
			if status != test.status || !strings.Contains(out.String(), "build output") || !strings.Contains(errOut.String(), "build stderr") {
				t.Fatalf("exit %d, stdout %q, stderr %q", status, out.String(), errOut.String())
			}
		})
	}
}
