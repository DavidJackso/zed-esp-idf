package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func runSerial(command string, args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	if helpRequested(args) {
		flags.SetOutput(out)
	}
	var port string
	flags.Func("port", "Serial port (overrides ESPPORT)", func(value string) error {
		if strings.TrimSpace(value) == "" || strings.HasPrefix(value, "-") {
			return errors.New("expected a serial port")
		}
		port = value
		return nil
	})
	var noReset, yes bool
	if command == "monitor" {
		flags.BoolVar(&noReset, "no-reset", false, "Do not reset the board when connecting")
	}
	if command == "erase-flash" {
		flags.BoolVar(&yes, "yes", false, "Skip erase confirmation")
	}
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: espctl %s [--port PORT]", command)
		if command == "monitor" {
			fmt.Fprint(flags.Output(), " [--no-reset]")
		} else if command == "erase-flash" {
			fmt.Fprint(flags.Output(), " [--yes]")
		}
		fmt.Fprintln(flags.Output())
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}

	if command != "detect" && !checkProjectRoot(command, errOut) {
		return 1
	}
	selected, err := projectPort(port)
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF %s: %v\n", command, err)
		wslHint(errOut)
		return 1
	}
	fmt.Fprintf(out, "Serial port: %q\n", selected)
	if command == "detect" {
		env, err := loadEnvironment(errOut)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		fmt.Fprintln(out, "Detecting chip. The board may reset.")
		return env.runPython([]string{"-I", "-m", "esptool", "--port", selected, "--no-stub", "read-mac"}, out, errOut)
	}
	idfArgs := []string{"-p", selected}
	if command == "erase-flash" {
		if !yes && !confirm(bufio.NewReader(in), out, "This will erase ALL flash data on the selected board.") {
			fmt.Fprintln(errOut, "Erase cancelled.")
			return 1
		}
		return runIDF(command, append(idfArgs, "erase-flash"), out, errOut)
	}
	if command == "flash" || command == "flash-monitor" {
		idfArgs = append(idfArgs, "flash")
	}
	if command == "monitor" || command == "flash-monitor" {
		fmt.Fprintln(out, "Press Ctrl+] to exit the monitor.")
		idfArgs = append(idfArgs, "monitor")
		if noReset {
			idfArgs = append(idfArgs, "--no-reset")
		}
	}
	return runIDF(command, idfArgs, out, errOut)
}

func projectPort(explicit string) (string, error) {
	configured := os.Getenv("ESPPORT")
	if explicit == "" && configured == "" {
		var err error
		configured, err = savedPort()
		if err != nil {
			return "", err
		}
	}
	return selectPort(explicit, configured, serialPorts)
}

func selectPort(explicit, configured string, detect func() ([]string, error)) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if configured != "" {
		return configured, nil
	}
	ports, err := detect()
	if err != nil {
		return "", err
	}
	switch len(ports) {
	case 0:
		return "", errors.New("no serial ports found; connect the board (attach it to WSL if applicable) or specify --port PORT")
	case 1:
		return ports[0], nil
	default:
		return "", fmt.Errorf("multiple serial ports found (%s); choose one with --port PORT or ESPPORT", strings.Join(ports, ", "))
	}
}
