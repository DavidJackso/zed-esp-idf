package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func fakeSDK(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "tools"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"idf.py", "idf_tools.py"} {
		if err := os.WriteFile(filepath.Join(path, "tools", name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindSDK(t *testing.T) {
	home := t.TempDir()
	manual := filepath.Join(home, "esp", "esp-idf")
	selected := filepath.Join(home, "ESP SDK")
	fakeSDK(t, manual)
	fakeSDK(t, selected)
	t.Setenv("IDF_PATH", "")
	t.Setenv("IDF_TOOLS_PATH", "")
	t.Setenv("IDF_PYTHON_ENV_PATH", "")
	t.Setenv("ESPCTL_EIM_CONFIG", filepath.Join(home, "eim_idf.json"))

	writeRegistry := func(selection string) {
		t.Helper()
		data, err := json.Marshal(eimRegistry{
			Selected: selection,
			Installed: []eimInstall{
				{ID: "older", Path: manual},
				{ID: "id", Path: selected, Status: "finished"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(os.Getenv("ESPCTL_EIM_CONFIG"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeRegistry("id")
	sdk, err := findSDK(home, "linux")
	if err != nil || sdk.path != selected {
		t.Fatalf("selected EIM SDK: %+v, %v", sdk, err)
	}

	writeRegistry("")
	if _, err := findSDK(home, "linux"); err == nil || !strings.Contains(err.Error(), "eim select") {
		t.Fatalf("ambiguous EIM registry: %v", err)
	}

	t.Setenv("IDF_PATH", manual)
	sdk, err = findSDK(home, "linux")
	if err != nil || sdk.path != manual {
		t.Fatalf("IDF_PATH precedence: %+v, %v", sdk, err)
	}

	t.Setenv("IDF_PATH", filepath.Join(home, "missing"))
	if _, err := findSDK(home, "linux"); err == nil || !strings.Contains(err.Error(), "IDF_PATH") {
		t.Fatalf("invalid explicit path: %v", err)
	}
}

func TestUnixPorts(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"ttyUSB1", "ttyACM0", "ttyS0", "cu.Bluetooth-Incoming-Port", "cu.usbmodem123"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for platform, names := range map[string][]string{
		"linux":  {"ttyACM0", "ttyUSB1"},
		"darwin": {"cu.usbmodem123"},
	} {
		var want []string
		for _, name := range names {
			want = append(want, filepath.Join(dir, name))
		}
		got, err := unixPorts(dir, platform)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s ports: %v, %v; want %v", platform, got, err, want)
		}
	}
}

func TestDoctorReportsMissingSDKAndStillListsPorts(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("uses Unix port enumeration")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ESPCTL_EIM_CONFIG", "")
	t.Setenv("PATH", t.TempDir())
	for _, tt := range []struct {
		name        string
		idfPath     string
		wantInstall bool
	}{
		{name: "missing SDK", wantInstall: true},
		{name: "invalid IDF_PATH", idfPath: filepath.Join(t.TempDir(), "missing")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("IDF_PATH", tt.idfPath)
			var out, errOut strings.Builder
			code := run([]string{"doctor"}, &out, &errOut)
			if code != 1 || !strings.Contains(errOut.String(), "IDF_PATH") || !strings.Contains(out.String(), "Serial ports") {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &errOut)
			}
			if got := strings.Contains(errOut.String(), "eim wizard"); got != tt.wantInstall {
				t.Errorf("installation hint present = %t, want %t; stderr %q", got, tt.wantInstall, &errOut)
			}
		})
	}
}

func TestCheckSDKReportsToolFailureAndChecksPython(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("uses a Unix executable fixture")
	}
	path := filepath.Join(t.TempDir(), "SDK with spaces")
	fakeSDK(t, path)
	toolsRoot := t.TempDir()
	toolsPath := filepath.Join(toolsRoot, "tools")
	if err := os.Mkdir(toolsPath, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_TOOLS_ROOT", toolsRoot)
	venv := filepath.Join(t.TempDir(), "venv with spaces")
	python := filepath.Join(venv, "bin", "python")
	if err := os.MkdirAll(filepath.Dir(python), 0755); err != nil {
		t.Fatal(err)
	}
	const fixture = `#!/bin/sh
[ "$PWD" = "$IDF_PATH" ] || exit 10
[ "$3" = "$IDF_PATH/tools/idf_tools.py" ] || exit 11
[ "$0" = "$IDF_PYTHON_ENV_PATH/bin/python" ] || exit 12
case "$4" in
	check)
		[ "$IDF_TOOLS_PATH" = "$TEST_TOOLS_ROOT" ] || exit 14
		exit 3 ;;
	check-python-dependencies)
		[ "$IDF_TOOLS_PATH" = "$TEST_TOOLS_ROOT/tools" ] || exit 15
		echo "dependencies checked" ;;
	*) exit 13 ;;
esac
`
	if err := os.WriteFile(python, []byte(fixture), 0755); err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	ok := checkSDK(sdkConfig{path: path, toolsPath: toolsPath, python: python, source: "EIM"}, &out, &errOut)
	if ok || !strings.Contains(errOut.String(), "exit status 3") || !strings.Contains(out.String(), "dependencies checked") {
		t.Fatalf("success %v, stdout %q, stderr %q", ok, &out, &errOut)
	}
}
