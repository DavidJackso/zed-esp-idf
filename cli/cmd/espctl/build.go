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

func checkProjectRoot(command string, errOut io.Writer) bool {
	if file, err := os.Stat("CMakeLists.txt"); err != nil || !file.Mode().IsRegular() {
		fmt.Fprintf(errOut, "Run espctl %s from the root of an ESP-IDF firmware project containing CMakeLists.txt\n", command)
		return false
	}
	return true
}

type sdkEnvironment struct {
	sdk  sdkConfig
	vars []string
}

func (e sdkEnvironment) get(key string) string {
	// As in exec.Cmd.Env, later entries override inherited values.
	for i := len(e.vars) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(e.vars[i], key+"="); ok {
			return value
		}
	}
	return ""
}

func loadEnvironment(errOut io.Writer) (*sdkEnvironment, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("this command currently requires Linux or WSL2")
	}
	home, _ := os.UserHomeDir()
	sdk, err := findSDK(home, runtime.GOOS)
	if err != nil {
		return nil, err
	}
	env := &sdkEnvironment{sdk: sdk}
	if sdk.source == "EIM" {
		env.vars, err = eimEnvironment(sdk, errOut)
	} else {
		env.vars, err = manualEnvironment(sdk, errOut)
	}
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(env.get("IDF_PYTHON_ENV_PATH")) {
		return nil, errors.New("ESP-IDF activation did not provide an absolute Python environment path")
	}
	return env, nil
}

func runIDF(command string, args []string, out, errOut io.Writer) int {
	env, err := loadEnvironment(errOut)
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF %s: %v\n", command, err)
		return 1
	}
	fmt.Fprintf(out, "ESP-IDF: %q (%s)\n", env.sdk.path, env.sdk.source)
	return env.runIDF(args, out, errOut)
}

func (e sdkEnvironment) runIDF(args []string, out, errOut io.Writer) int {
	return e.runPython(append([]string{filepath.Join(e.sdk.path, "tools", "idf.py")}, args...), out, errOut)
}

func (e sdkEnvironment) runPython(args []string, out, errOut io.Writer) int {
	cmd := exec.Command(filepath.Join(e.get("IDF_PYTHON_ENV_PATH"), "bin", "python"), args...)
	cmd.Env = e.vars
	if path := os.Getenv("PATH"); e.sdk.source == "EIM" && path != "" {
		cmd.Env = append(cmd.Env, "PATH="+e.get("PATH")+string(os.PathListSeparator)+path)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, errOut
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() > 0 {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(errOut, "ESP-IDF: %v\n", err)
		return 1
	}
	return 0
}

func manualEnvironment(sdk sdkConfig, errOut io.Writer) ([]string, error) {
	venv := os.Getenv("IDF_PYTHON_ENV_PATH")
	if sdk.source == "IDF_PATH" && filepath.IsAbs(venv) && filepath.Clean(venv) == filepath.Clean(os.Getenv("VIRTUAL_ENV")) {
		return os.Environ(), nil
	}
	export := filepath.Join(sdk.path, "export.sh")
	if info, err := os.Stat(export); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("cannot use %q. Activate the selected SDK before retrying", export)
	}
	const script = `source "$1" >&2 || exit $?
exec env -0`
	cmd := exec.Command("bash", "-c", script, "espctl", export)
	cmd.Env = append(cmd.Environ(), "IDF_PATH="+sdk.path, "IDF_TOOLS_PATH="+sdk.toolsPath)
	cmd.Stderr = errOut
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("activate %q: %w", export, err)
	}
	return strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00"), nil
}

func eimEnvironment(sdk sdkConfig, errOut io.Writer) ([]string, error) {
	if !filepath.IsAbs(sdk.activationScript) {
		return nil, errors.New("EIM registry has no absolute activation script path. Activate or repair the selected SDK")
	}
	activation := exec.Command("bash", sdk.activationScript, "-e")
	activation.Stderr = errOut
	output, err := activation.Output()
	if err != nil {
		return nil, fmt.Errorf("read environment from %q: %w", sdk.activationScript, err)
	}

	env := os.Environ()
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
		return nil, fmt.Errorf("EIM activation reported IDF_PATH %q, expected %q", idfPath, sdk.path)
	}
	if !filepath.IsAbs(venv) || path == "" {
		return nil, errors.New("EIM activation did not provide the toolchain PATH and an absolute Python environment path")
	}
	return append(env, "PATH="+path, "VIRTUAL_ENV="+venv), nil
}
