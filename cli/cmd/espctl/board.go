package main

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Keep hardware choices local to the user, even when a project is shared.
func portFile() (string, error) {
	root, err := os.Getwd()
	if err != nil {
		return "", err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "espctl", "ports", fmt.Sprintf("%x", sha256.Sum256([]byte(root)))), nil
}

func savedPort() (string, error) {
	path, err := portFile()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	port := strings.TrimSpace(string(data))
	if !validDevice(port) {
		return "", errors.New("invalid saved port. Run espctl set-port --clear")
	}
	return port, nil
}

func validDevice(port string) bool {
	return strings.HasPrefix(port, "/dev/") && filepath.Clean(port) == port && !strings.ContainsAny(port, "\x00\r\n")
}

func showPorts(out, errOut io.Writer) int {
	ports, err := serialPorts()
	if err != nil {
		fmt.Fprintf(errOut, "Serial ports: %v\n", err)
		return 1
	}
	if len(ports) == 0 {
		fmt.Fprintln(out, "Serial ports: none found")
		wslHint(out)
	} else {
		fmt.Fprintln(out, "Serial ports (candidate devices):")
		for _, port := range ports {
			fmt.Fprintf(out, "  %s\n", port)
		}
	}
	if port := os.Getenv("ESPPORT"); port != "" {
		fmt.Fprintf(out, "ESPPORT: %s\n", port)
	}
	if port, err := savedPort(); err == nil && port != "" {
		fmt.Fprintf(out, "Saved port for this directory: %s\n", port)
	}
	return 0
}

func wslHint(out io.Writer) {
	if runtime.GOOS != "linux" {
		return
	}
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	if os.Getenv("WSL_DISTRO_NAME") != "" || strings.Contains(strings.ToLower(string(kernel)), "microsoft") {
		fmt.Fprintln(out, "WSL: check usbipd list in Windows. To attach a shared device, run usbipd attach --wsl --busid <BUSID>.")
	}
}

func runSetPort(args []string, in io.Reader, out, errOut io.Writer) int {
	const usage = "Usage: espctl set-port [PORT|--clear]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) > 1 || (len(args) == 1 && args[0] != "--clear" && !validDevice(args[0])) {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if !checkProjectRoot("set-port", errOut) {
		return 1
	}
	path, err := portFile()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if len(args) == 1 && args[0] == "--clear" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintln(out, "Cleared saved port.")
		return 0
	}
	var port string
	if len(args) == 0 {
		if code := showPorts(out, errOut); code != 0 {
			return code
		}
		fmt.Fprint(out, "Port to save (e.g. /dev/ttyUSB0): ")
		port = readAnswer(bufio.NewReader(in))
	} else {
		port = args[0]
	}
	if !validDevice(port) {
		fmt.Fprintln(errOut, "Expected an absolute device path under /dev/")
		return 2
	}
	if err := writePort(path, port); err != nil {
		fmt.Fprintf(errOut, "Save port: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "Saved %s for this project. --port and ESPPORT take precedence.\n", port)
	return 0
}

func writePort(path, port string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".port-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := fmt.Fprintln(tmp, port)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readAnswer(in *bufio.Reader) string {
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return ""
	}
	return strings.TrimSpace(line)
}

func confirm(in *bufio.Reader, out io.Writer, warning string) bool {
	fmt.Fprintf(out, "%s Continue? [y/N] ", warning)
	answer := strings.ToLower(readAnswer(in))
	return answer == "y" || answer == "yes"
}

func runSetTarget(args []string, in io.Reader, out, errOut io.Writer) int {
	const usage = "Usage: espctl set-target [--list | [--yes] [TARGET]]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) == 1 && args[0] == "--list" {
		return runIDF("set-target", []string{"--list-targets"}, out, errOut)
	}
	yes := len(args) > 0 && args[0] == "--yes"
	if yes {
		args = args[1:]
	}
	if len(args) > 1 || (len(args) == 1 && strings.HasPrefix(args[0], "-")) {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if !checkProjectRoot("set-target", errOut) {
		return 1
	}
	env, err := loadEnvironment(errOut)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	var list strings.Builder
	if code := env.runIDF([]string{"--list-targets"}, &list, errOut); code != 0 {
		fmt.Fprint(errOut, list.String())
		return code
	}
	targets := strings.Fields(list.String())
	reader := bufio.NewReader(in)
	var target string
	if len(args) == 0 {
		fmt.Fprintf(out, "Supported targets: %s\nTarget: ", strings.Join(targets, ", "))
		target = readAnswer(reader)
	} else {
		target = args[0]
	}
	if !strings.HasPrefix(target, "esp") || !slices.Contains(targets, target) {
		fmt.Fprintf(errOut, "Unsupported target %q. Choose from %s\n", target, strings.Join(targets, ", "))
		return 2
	}
	if !yes {
		for _, name := range []string{"sdkconfig", "build"} {
			if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
				if !confirm(reader, out, "Changing the target clears build/ and replaces sdkconfig (backup: sdkconfig.old).") {
					fmt.Fprintln(errOut, "Target change cancelled.")
					return 1
				}
				break
			}
		}
	}
	return env.runIDF([]string{"set-target", target}, out, errOut)
}

func runFullClean(args []string, in io.Reader, out, errOut io.Writer) int {
	const usage = "Usage: espctl fullclean [--yes]"
	if helpRequested(args) {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) > 1 || (len(args) == 1 && args[0] != "--yes") {
		fmt.Fprintln(errOut, usage)
		return 2
	}
	if !checkProjectRoot("fullclean", errOut) {
		return 1
	}
	if len(args) == 0 && !confirm(bufio.NewReader(in), out, "This will delete the contents of build/.") {
		fmt.Fprintln(errOut, "Full clean cancelled.")
		return 1
	}
	return runIDF("fullclean", []string{"fullclean"}, out, errOut)
}
