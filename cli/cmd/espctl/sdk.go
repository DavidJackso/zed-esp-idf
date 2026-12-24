package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type sdkConfig struct {
	path, toolsPath, python, source string
	activationScript                string
}

var errSDKNotFound = errors.New("ESP-IDF not found; set IDF_PATH if you already have an SDK checkout")

type eimRegistry struct {
	Selected  string       `json:"idfSelectedId"`
	Installed []eimInstall `json:"idfInstalled"`
}

type eimInstall struct {
	ID               string `json:"id"`
	Path             string `json:"path"`
	ToolsPath        string `json:"idfToolsPath"`
	Python           string `json:"python"`
	Status           string `json:"status"`
	ActivationScript string `json:"activationScript"`
}

func findSDK(home, platform string) (sdkConfig, error) {
	manual := sdkConfig{toolsPath: os.Getenv("IDF_TOOLS_PATH")}
	if manual.toolsPath == "" && home != "" {
		manual.toolsPath = filepath.Join(home, ".espressif")
	}
	if venv := os.Getenv("IDF_PYTHON_ENV_PATH"); venv != "" {
		manual.python = filepath.Join(venv, "bin", "python")
		if platform == "windows" {
			manual.python = filepath.Join(venv, "Scripts", "python.exe")
		}
	}
	if path := os.Getenv("IDF_PATH"); path != "" {
		manual.path, manual.source = path, "IDF_PATH"
		if err := validateSDK(path); err != nil {
			return sdkConfig{}, fmt.Errorf("IDF_PATH: %w", err)
		}
		return manual, nil
	}

	config := os.Getenv("ESPCTL_EIM_CONFIG")
	customConfig := config != ""
	switch {
	case config != "":
		if !filepath.IsAbs(config) {
			return sdkConfig{}, errors.New("ESPCTL_EIM_CONFIG must be an absolute path")
		}
	case platform == "windows":
		config = filepath.Join(os.Getenv("SystemDrive"), `\Espressif\tools\eim_idf.json`)
		if !filepath.IsAbs(config) {
			config = `C:\Espressif\tools\eim_idf.json`
		}
	case home != "":
		config = filepath.Join(home, ".espressif", "tools", "eim_idf.json")
	}
	if config != "" {
		data, err := os.ReadFile(config)
		if err == nil {
			sdk, err := sdkFromRegistry(data)
			if err != nil {
				return sdkConfig{}, fmt.Errorf("EIM registry %q: %w", config, err)
			}
			if sdk.path != "" {
				if sdk.toolsPath == "" {
					sdk.toolsPath = manual.toolsPath
				}
				return sdk, nil
			}
		} else if !errors.Is(err, os.ErrNotExist) || customConfig {
			return sdkConfig{}, fmt.Errorf("read EIM registry: %w", err)
		}
	}

	if idf, err := exec.LookPath("idf.py"); err == nil {
		path := filepath.Dir(filepath.Dir(idf))
		if validateSDK(path) == nil {
			manual.path, manual.source = path, "PATH"
			return manual, nil
		}
	}
	if home != "" {
		for _, path := range []string{filepath.Join(home, "esp", "esp-idf"), filepath.Join(home, "esp-idf")} {
			if validateSDK(path) == nil {
				manual.path, manual.source = path, "standard checkout directory"
				return manual, nil
			}
		}
	}
	return sdkConfig{}, errSDKNotFound
}

func sdkFromRegistry(data []byte) (sdkConfig, error) {
	var registry eimRegistry
	if err := json.Unmarshal(data, &registry); err != nil {
		return sdkConfig{}, err
	}
	var candidates []sdkConfig
	for _, install := range registry.Installed {
		if registry.Selected != "" && registry.Selected != install.ID {
			continue
		}
		if install.Status != "" && install.Status != "finished" {
			if registry.Selected != "" {
				return sdkConfig{}, fmt.Errorf("selected installation %q has status %q; repair it or run eim select", install.ID, install.Status)
			}
			continue
		}
		if err := validateSDK(install.Path); err != nil {
			if registry.Selected != "" {
				return sdkConfig{}, fmt.Errorf("selected installation %q: %w", install.ID, err)
			}
			continue
		}
		candidates = append(candidates, sdkConfig{
			path: install.Path, toolsPath: install.ToolsPath, python: install.Python,
			source: "EIM", activationScript: install.ActivationScript,
		})
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if registry.Selected != "" || len(candidates) > 1 {
		return sdkConfig{}, errors.New("choose a valid ESP-IDF installation with eim select or set IDF_PATH")
	}
	return sdkConfig{}, nil
}

func validateSDK(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("SDK path %q must be absolute", path)
	}
	for _, name := range []string{"idf.py", "idf_tools.py"} {
		file := filepath.Join(path, "tools", name)
		info, err := os.Stat(file)
		if err != nil {
			return fmt.Errorf("invalid SDK at %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("invalid SDK: %q is not a regular file", file)
		}
	}
	return nil
}
