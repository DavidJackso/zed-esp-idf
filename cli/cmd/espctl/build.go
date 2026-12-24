package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func runProjectIDF(command string, args []string, out, errOut io.Writer) int {
	if file, err := os.Stat("CMakeLists.txt"); err != nil || !file.Mode().IsRegular() {
		fmt.Fprintf(errOut, "Run espctl %s from the root of an ESP-IDF firmware project containing CMakeLists.txt\n", command)
		return 1
	}
	return runIDF(command, args, out, errOut)
}

func runIDF(command string, args []string, out, errOut io.Writer) int {
	if runtime.GOOS != "linux" {
		fmt.Fprintf(errOut, "ESP-IDF %s currently requires Linux or WSL2\n", command)
		return 1
	}
	home, _ := os.UserHomeDir()
	sdk, err := findSDK(home, runtime.GOOS)
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "ESP-IDF: %q (%s)\n", sdk.path, sdk.source)
	cmd, err := idfCommand(sdk, args, errOut)
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF %s: %v\n", command, err)
		return 1
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, errOut
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() > 0 {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(errOut, "ESP-IDF %s: %v\n", command, err)
		return 1
	}
	return 0
}

func idfCommand(sdk sdkConfig, args []string, errOut io.Writer) (*exec.Cmd, error) {
	args = append([]string{filepath.Join(sdk.path, "tools", "idf.py")}, args...)
	if sdk.source == "EIM" {
		return eimIDFCommand(sdk, args, errOut)
	}
	venv := os.Getenv("IDF_PYTHON_ENV_PATH")
	if sdk.source == "IDF_PATH" && filepath.IsAbs(venv) && filepath.Clean(venv) == filepath.Clean(os.Getenv("VIRTUAL_ENV")) {
		return exec.Command(sdk.python, args...), nil
	}

	export := filepath.Join(sdk.path, "export.sh")
	if info, err := os.Stat(export); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("cannot use %q; activate the selected SDK before retrying", export)
	}
	const script = `source "$1" || exit $?
shift
if [[ "$IDF_PYTHON_ENV_PATH" != /* ]]; then
    echo 'ESP-IDF activation did not provide an absolute Python environment path' >&2
    exit 1
fi
exec "$IDF_PYTHON_ENV_PATH/bin/python" "$@"`
	cmd := exec.Command("bash", append([]string{"-c", script, "espctl", export}, args...)...)
	cmd.Env = append(cmd.Environ(), "IDF_PATH="+sdk.path, "IDF_TOOLS_PATH="+sdk.toolsPath)
	return cmd, nil
}

func eimIDFCommand(sdk sdkConfig, args []string, errOut io.Writer) (*exec.Cmd, error) {
	if !filepath.IsAbs(sdk.activationScript) {
		return nil, errors.New("EIM registry has no absolute activation script path; activate or repair the selected SDK")
	}
	activation := exec.Command("bash", sdk.activationScript, "-e")
	activation.Stderr = errOut
	output, err := activation.Output()
	if err != nil {
		return nil, fmt.Errorf("read environment from %q: %w", sdk.activationScript, err)
	}

	var env []string
	var path, venv, idfPath string
	for _, line := range strings.Split(string(output), "\n") {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
		if !ok || key == "" {
			continue
		}
		switch key {
		case "PATH":
			path = value
			continue
		case "SYSTEM_PATH":
			// EIM records the installer's original PATH separately.
			continue
		case "IDF_PATH":
			idfPath = value
		case "IDF_PYTHON_ENV_PATH":
			venv = value
		}
		env = append(env, key+"="+value)
	}
	if filepath.Clean(idfPath) != filepath.Clean(sdk.path) {
		return nil, fmt.Errorf("EIM activation reported IDF_PATH %q; expected %q", idfPath, sdk.path)
	}
	if !filepath.IsAbs(venv) || path == "" {
		return nil, errors.New("EIM activation did not provide the toolchain PATH and an absolute Python environment path")
	}
	if currentPath := os.Getenv("PATH"); currentPath != "" {
		path += string(os.PathListSeparator) + currentPath
	}
	cmd := exec.Command(filepath.Join(venv, "bin", "python"), args...)
	cmd.Env = append(cmd.Environ(), env...)
	cmd.Env = append(cmd.Env, "PATH="+path, "VIRTUAL_ENV="+venv)
	return cmd, nil
}
