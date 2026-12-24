package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, errOut io.Writer) int {
	const usage = "Usage: espctl <doctor|init [NAME]|build|flash-monitor [--port PORT]>"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) == 1 {
		switch args[0] {
		case "doctor":
			return runDoctor(out, errOut)
		case "build":
			return runProjectIDF("build", []string{"build"}, out, errOut)
		}
	}
	if len(args) > 0 {
		switch args[0] {
		case "init":
			return runInit(args[1:], os.Stdin, out, errOut)
		case "flash-monitor":
			return runFlashMonitor(args[1:], out, errOut)
		}
	}
	fmt.Fprintln(errOut, usage)
	return 2
}

func runDoctor(out, errOut io.Writer) int {
	home, _ := os.UserHomeDir()
	sdk, err := findSDK(home, runtime.GOOS)
	code := 0
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF: %v\n", err)
		if errors.Is(err, errSDKNotFound) {
			printEIMInstallHint(errOut)
		}
		code = 1
	} else {
		fmt.Fprintf(out, "ESP-IDF: %q (%s)\n", sdk.path, sdk.source)
		if !checkSDK(sdk, out, errOut) {
			code = 1
		}
	}

	ports, err := serialPorts()
	switch {
	case err != nil:
		fmt.Fprintf(errOut, "Serial ports: %v\n", err)
		code = 1
	case len(ports) == 0:
		fmt.Fprintln(out, "Serial ports: none found")
	default:
		fmt.Fprintln(out, "Serial ports (candidate devices):")
		for _, port := range ports {
			fmt.Fprintf(out, "  %s\n", port)
		}
	}
	return code
}

func printEIMInstallHint(out io.Writer) {
	const docs = "https://docs.espressif.com/projects/idf-im-ui/en/latest/#getting-started"
	if _, err := exec.LookPath("eim"); err != nil {
		fmt.Fprintln(out, "Install ESP-IDF Installation Manager (EIM) in the environment running doctor.")
		switch runtime.GOOS {
		case "windows":
			fmt.Fprintln(out, "  winget install Espressif.EIM-CLI")
		case "darwin":
			fmt.Fprintln(out, "  brew tap espressif/eim")
			fmt.Fprintln(out, "  brew install eim")
		case "linux":
			if _, err := os.Stat("/etc/debian_version"); err == nil {
				fmt.Fprintln(out, `On Debian or Ubuntu (including WSL), use Espressif's APT repository:
  sudo install -m 0755 -d /etc/apt/keyrings
  sudo curl -fsSL https://dl.espressif.com/dl/eim/eim.gpg -o /etc/apt/keyrings/eim.gpg
  sudo chmod 0644 /etc/apt/keyrings/eim.gpg
  sudo curl -fsSL https://dl.espressif.com/dl/eim/eim.sources -o /etc/apt/sources.list.d/espressif.sources
  sudo apt update
  sudo apt install eim-cli`)
			}
		}
		fmt.Fprintln(out, "Official installation instructions:", docs)
	}
	fmt.Fprintln(out, "Install the ESP-IDF SDK with: eim wizard")
}

func checkSDK(sdk sdkConfig, out, errOut io.Writer) bool {
	python := sdk.python
	if python == "" {
		for _, name := range []string{"python3", "python"} {
			path, err := exec.LookPath(name)
			if err == nil {
				python = path
				break
			}
		}
	}
	if !filepath.IsAbs(python) {
		fmt.Fprintln(errOut, "Python: no absolute interpreter path found; activate the ESP-IDF environment or install Python 3")
		return false
	}
	if sdk.toolsPath != "" && !filepath.IsAbs(sdk.toolsPath) {
		fmt.Fprintln(errOut, "IDF_TOOLS_PATH must be an absolute path")
		return false
	}
	fmt.Fprintf(out, "Python: %q\n", python)

	toolCheckPath := sdk.toolsPath
	if sdk.source == "EIM" && filepath.Base(toolCheckPath) == "tools" {
		// EIM can store toolchains directly in tools, while idf_tools.py
		// appends tools to IDF_TOOLS_PATH when looking for toolchains.
		if _, err := os.Stat(filepath.Join(toolCheckPath, "tools")); errors.Is(err, os.ErrNotExist) {
			toolCheckPath = filepath.Dir(toolCheckPath)
		}
	}

	ok := true
	for _, action := range []string{"check", "check-python-dependencies"} {
		fmt.Fprintf(out, "\nESP-IDF tools: %s\n", action)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := exec.CommandContext(ctx, python, "-E", "-B", filepath.Join(sdk.path, "tools", "idf_tools.py"), action)
		cmd.Dir = sdk.path
		cmd.Env = append(cmd.Environ(), "IDF_PATH="+sdk.path)
		toolsPath := sdk.toolsPath
		if action == "check" {
			toolsPath = toolCheckPath
		}
		if toolsPath != "" {
			cmd.Env = append(cmd.Env, "IDF_TOOLS_PATH="+toolsPath)
		}
		if sdk.python != "" {
			cmd.Env = append(cmd.Env, "IDF_PYTHON_ENV_PATH="+filepath.Dir(filepath.Dir(python)))
		} else if sdk.source == "EIM" {
			cmd.Env = append(cmd.Env, "IDF_PYTHON_ENV_PATH=")
		}
		cmd.Stdout, cmd.Stderr = out, errOut
		cmd.WaitDelay = time.Second
		err := cmd.Run()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		cancel()
		if err != nil {
			fmt.Fprintf(errOut, "ESP-IDF %s failed: %v\n", action, err)
			ok = false
		}
	}
	if !ok {
		fmt.Fprintln(errOut, "Activate the matching ESP-IDF environment and rerun doctor. For an incomplete SDK, use EIM or the SDK installer to repair it.")
	}
	return ok
}
