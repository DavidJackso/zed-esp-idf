package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func serialPorts() ([]string, error) {
	switch runtime.GOOS {
	case "linux", "darwin":
		return unixPorts("/dev", runtime.GOOS)
	case "windows":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			`$ErrorActionPreference = 'Stop'; [System.IO.Ports.SerialPort]::GetPortNames()`)
		cmd.WaitDelay = time.Second
		output, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, fmt.Errorf("enumerate COM ports with PowerShell: %w", err)
		}
		ports := strings.Fields(string(output))
		slices.Sort(ports)
		return ports, nil
	default:
		return nil, fmt.Errorf("enumeration is unavailable on %s", runtime.GOOS)
	}
}

func unixPorts(dir, platform string) ([]string, error) {
	// shortcut: names identify candidate ports only, add USB enumeration when device metadata is needed.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var ports []string
	for _, entry := range entries {
		name := entry.Name()
		switch platform {
		case "linux":
			if !strings.HasPrefix(name, "ttyACM") && !strings.HasPrefix(name, "ttyUSB") {
				continue
			}
		case "darwin":
			if !strings.HasPrefix(name, "cu.") || name == "cu.Bluetooth-Incoming-Port" {
				continue
			}
		}
		if !entry.IsDir() {
			ports = append(ports, filepath.Join(dir, name))
		}
	}
	return ports, nil
}
