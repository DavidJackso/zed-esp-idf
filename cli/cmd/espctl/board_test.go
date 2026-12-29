package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSavedPort(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses Linux device paths and XDG_CONFIG_HOME")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ESPPORT", "")
	changeDir(t, t.TempDir())
	if err := os.WriteFile("CMakeLists.txt", nil, 0644); err != nil {
		t.Fatal(err)
	}
	set := func(value string, want int) {
		t.Helper()
		var stderr strings.Builder
		if code := run([]string{"set-port", value}, io.Discard, &stderr); code != want {
			t.Fatalf("set-port %q exit %d: %s", value, code, &stderr)
		}
	}
	set("/dev/ttyUSB0", 0)
	set("/dev/../etc/passwd", 2)
	set("/dev/ttyUSB0\n/dev/ttyUSB1", 2)
	set("--unknown", 2)
	if port, err := projectPort(""); err != nil || port != "/dev/ttyUSB0" {
		t.Fatalf("saved port %q, err %v", port, err)
	}
	t.Run("another project", func(t *testing.T) {
		changeDir(t, t.TempDir())
		if port, err := savedPort(); err != nil || port != "" {
			t.Fatalf("port from another project %q, err %v", port, err)
		}
	})
	const stable = "/dev/serial/by-id/USB Device"
	set(stable, 0)
	if port, err := savedPort(); err != nil || port != stable {
		t.Fatalf("replaced port %q, err %v", port, err)
	}
	t.Setenv("ESPPORT", "/dev/ttyACM0")
	for explicit, want := range map[string]string{"": "/dev/ttyACM0", "/dev/ttyUSB2": "/dev/ttyUSB2"} {
		if port, err := projectPort(explicit); err != nil || port != want {
			t.Errorf("selected %q, want %q, err %v", port, want, err)
		}
	}
	set("--clear", 0)
	set("--clear", 0)
	if port, err := savedPort(); err != nil || port != "" {
		t.Fatalf("cleared port %q, err %v", port, err)
	}
}

func TestBoardCommands(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux SDK activation")
	}
	root := t.TempDir()
	changeDir(t, root)
	sdk := filepath.Join(root, "SDK")
	fakeSDK(t, sdk)
	venv := filepath.Join(root, "env")
	if err := os.MkdirAll(filepath.Join(venv, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDF_PATH", sdk)
	t.Setenv("IDF_PYTHON_ENV_PATH", venv)
	t.Setenv("VIRTUAL_ENV", venv)
	t.Setenv("ESPPORT", "/dev/ttyUSB0")
	const python = `#!/bin/sh
if [ "$1" = "$IDF_PATH/tools/idf.py" ]; then
    shift
    if [ "$1" = --list-targets ]; then
        printf 'esp32\nesp32c3\n'
        exit 0
    fi
fi
printf 'called %s\n' "$*"
`
	if err := os.WriteFile(filepath.Join(venv, "bin", "python"), []byte(python), 0755); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if code := run([]string{"detect", "--port", "/dev/ttyUSB2"}, &out, &out); code != 0 ||
		!strings.Contains(out.String(), "called -I -m esptool --port /dev/ttyUSB2 --no-stub read-mac") {
		t.Fatalf("detect outside a project exit %d: %s", code, &out)
	}
	for _, name := range []string{"CMakeLists.txt", "sdkconfig"} {
		if err := os.WriteFile(name, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		command, answer, expected string
		code                      int
	}{
		{"set-target esp32c3", "", "", 1},
		{"set-target --yes esp99", "", "", 2},
		{"set-target --yes esp32c3", "", "set-target esp32c3", 0},
		{"set-target", "esp32\ny\n", "set-target esp32", 0},
		{"erase-flash", "n\n", "", 1},
		{"erase-flash --yes", "", "-p /dev/ttyUSB0 erase-flash", 0},
		{"fullclean", "", "", 1},
		{"fullclean", "yes\n", "fullclean", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			cmd := strings.Fields(tc.command)
			in := strings.NewReader(tc.answer)
			var out strings.Builder
			var code int
			switch cmd[0] {
			case "set-target":
				code = runSetTarget(cmd[1:], in, &out, &out)
			case "fullclean":
				code = runFullClean(cmd[1:], in, &out, &out)
			case "erase-flash":
				code = runSerial(cmd[0], cmd[1:], in, &out, &out)
			}
			_, call, _ := strings.Cut(out.String(), "called ")
			if code != tc.code || strings.TrimSpace(call) != tc.expected {
				t.Fatalf("exit %d, output %q", code, &out)
			}
		})
	}
}
