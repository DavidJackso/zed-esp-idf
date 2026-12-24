package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func runFlashMonitor(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("flash-monitor", flag.ContinueOnError)
	flags.SetOutput(errOut)
	port := flags.String("port", "", "Serial port (overrides ESPPORT)")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: espctl flash-monitor [--port PORT]")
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

	selected, err := flashPort(*port, os.Getenv("ESPPORT"), serialPorts)
	if err != nil {
		fmt.Fprintf(errOut, "ESP-IDF flash-monitor: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "Flashing and monitoring on %q (Ctrl+] exits the monitor)\n", selected)
	return runProjectIDF("flash-monitor", []string{"-p", selected, "flash", "monitor"}, out, errOut)
}

func flashPort(explicit, configured string, detect func() ([]string, error)) (string, error) {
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
