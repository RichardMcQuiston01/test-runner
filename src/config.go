package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// outputDirMode controls where the output file is written when the output
// filename is not an absolute path.
type outputDirMode string

const (
	// outputDirProject writes next to package.json (the directory the runner executes in).
	outputDirProject outputDirMode = "project"
	// outputDirTestFile writes into the same folder as the test file.
	outputDirTestFile outputDirMode = "testfile"
	// outputDirDefined writes into config.OutputDir.
	outputDirDefined outputDirMode = "defined"
)

type config struct {
	DefaultOutputFile string        `json:"defaultOutputFile"`
	OutputDirMode     outputDirMode `json:"outputDirMode"`
	OutputDir         string        `json:"outputDir"`
	DefaultTimeoutMs  int           `json:"defaultTimeoutMs"`
	UpdateGitIgnore   bool          `json:"updateGitIgnore"`
	EnvMode           envMode       `json:"envMode"`
}

func defaultConfig() config {
	return config{
		DefaultOutputFile: "out.txt",
		OutputDirMode:     outputDirProject,
		OutputDir:         "",
		DefaultTimeoutMs:  0,
		UpdateGitIgnore:   true,
		EnvMode:           envModeOff,
	}
}

func configFilePath() (string, error) {
	baseDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not locate the user config directory (%%APPDATA%% on Windows): %w", err)
	}
	return filepath.Join(baseDir, "tstest", "config.json"), nil
}

// loadConfig returns defaults when no config file exists yet.
func loadConfig() (config, error) {
	cfg := defaultConfig()
	path, err := configFilePath()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return defaultConfig(), fmt.Errorf("could not read config file %q: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultConfig(), fmt.Errorf("config file %q is not valid JSON (delete it to reset to defaults): %w", path, err)
	}
	if strings.TrimSpace(cfg.DefaultOutputFile) == "" {
		cfg.DefaultOutputFile = "out.txt"
	}
	switch cfg.OutputDirMode {
	case outputDirProject, outputDirTestFile, outputDirDefined:
	default:
		cfg.OutputDirMode = outputDirProject
	}
	switch cfg.EnvMode {
	case envModeOff, envModeAuto, envModeAsk:
	default:
		cfg.EnvMode = envModeOff
	}
	return cfg, nil
}

func saveConfig(cfg config) error {
	path, err := configFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("could not create config directory %q: %w", filepath.Dir(path), err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode config as JSON: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("could not write config file %q: %w", path, err)
	}
	return nil
}

func describeTimeout(timeoutMs int) string {
	if timeoutMs <= 0 {
		return "(none - runner default)"
	}
	return strconv.Itoa(timeoutMs) + " ms"
}

func onOff(value bool) string {
	if value {
		return "ON"
	}
	return "OFF"
}

func describeOutputDir(dir string) string {
	if dir == "" {
		return "(not set)"
	}
	return dir
}

// menuStartDir turns an optional file or folder argument into the folder the
// Options menu works from (used to find the project for framework installs).
func menuStartDir(startPath string) (string, error) {
	if startPath == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("could not determine the current directory: %w", err)
		}
		return cwd, nil
	}
	info, err := os.Stat(startPath)
	if err != nil {
		return "", fmt.Errorf("could not read %q: %w", startPath, err)
	}
	if info.IsDir() {
		return startPath, nil
	}
	return filepath.Dir(startPath), nil
}

// runConfigMenu is the interactive "Options" screen. startPath is an optional
// file or folder that identifies the project for framework installs.
func runConfigMenu(startPath string) error {
	startDir, err := menuStartDir(startPath)
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
		cfg = defaultConfig()
	}
	for {
		fmt.Println()
		fmt.Println("TS Test Runner - Options")
		fmt.Printf("  1. Default output filename : %s\n", cfg.DefaultOutputFile)
		fmt.Printf("  2. Output folder mode      : %s  (project | testfile | defined)\n", cfg.OutputDirMode)
		fmt.Printf("  3. Defined output folder   : %s\n", describeOutputDir(cfg.OutputDir))
		fmt.Printf("  4. Default timeout         : %s\n", describeTimeout(cfg.DefaultTimeoutMs))
		fmt.Println("  5. Install a testing framework in this project")
		fmt.Printf("  6. Add output file to .gitignore : %s\n", onOff(cfg.UpdateGitIgnore))
		fmt.Printf("  7. Environment variables         : %s  (off | auto | ask)\n", cfg.EnvMode)
		fmt.Println("       off = none, auto = load the project's .env, ask = show a window before each run")
		fmt.Println("  S. Save and exit      Q. Quit without saving")

		choice, err := promptLine("Choose an option: ")
		if err != nil {
			return err
		}
		switch strings.ToLower(choice) {
		case "1":
			value, err := promptLine("Default output filename: ")
			if err != nil {
				return err
			}
			if value == "" {
				fmt.Println("Filename cannot be empty; keeping the previous value.")
				continue
			}
			cfg.DefaultOutputFile = value
		case "2":
			value, err := promptLine("Mode (project / testfile / defined): ")
			if err != nil {
				return err
			}
			mode := outputDirMode(strings.ToLower(value))
			if mode != outputDirProject && mode != outputDirTestFile && mode != outputDirDefined {
				fmt.Printf("%q is not a valid mode; use project, testfile or defined.\n", value)
				continue
			}
			cfg.OutputDirMode = mode
		case "3":
			value, err := promptLine("Defined output folder (absolute path): ")
			if err != nil {
				return err
			}
			cfg.OutputDir = value
		case "4":
			value, err := promptLine("Default timeout in ms (blank for none): ")
			if err != nil {
				return err
			}
			if value == "" {
				cfg.DefaultTimeoutMs = 0
				continue
			}
			parsed, parseErr := parseTimeout(value)
			if parseErr != nil {
				fmt.Println(parseErr)
				continue
			}
			cfg.DefaultTimeoutMs = parsed
		case "5":
			if err := promptInstallFramework(startDir); err != nil {
				return err
			}
		case "6":
			cfg.UpdateGitIgnore = !cfg.UpdateGitIgnore
			fmt.Println("Add output file to .gitignore is now", onOff(cfg.UpdateGitIgnore))
		case "7":
			value, err := promptLine("Environment variables (off / auto / ask): ")
			if err != nil {
				return err
			}
			mode := envMode(strings.ToLower(value))
			if mode != envModeOff && mode != envModeAuto && mode != envModeAsk {
				fmt.Printf("%q is not a valid mode; use off, auto or ask.\n", value)
				continue
			}
			cfg.EnvMode = mode
		case "s", "":
			if cfg.OutputDirMode == outputDirDefined && cfg.OutputDir == "" {
				fmt.Println("Mode is 'defined' but no folder is set (option 3). Set one or change the mode.")
				continue
			}
			if err := saveConfig(cfg); err != nil {
				return err
			}
			path, _ := configFilePath()
			fmt.Println("Saved to", path)
			return nil
		case "q":
			return nil
		default:
			fmt.Printf("%q is not a menu option.\n", choice)
		}
	}
}
