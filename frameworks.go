package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// framework describes a testing framework that tstest can install.
type framework struct {
	name     string
	packages []string
	note     string // shown after a successful install
}

// frameworks is the list of installable testing frameworks. Add new entries here.
var frameworks []framework = []framework{
	{name: "vitest", packages: []string{"vitest"}},
	{name: "jest", packages: []string{"jest"}},
	{name: "cypress", packages: []string{"cypress"}, note: "Cypress downloads its test binary on first install; this can take a few minutes."},
	{name: "playwright", packages: []string{"@playwright/test"}, note: "Run 'npx playwright install' next to download the browsers."},
	{name: "mocha", packages: []string{"mocha"}},
}

type packageManager string

const (
	managerNpm  packageManager = "npm"
	managerBun  packageManager = "bun"
	managerPnpm packageManager = "pnpm"
	managerYarn packageManager = "yarn"
)

func frameworkNames() []string {
	names := make([]string, 0, len(frameworks))
	for _, item := range frameworks {
		names = append(names, item.name)
	}
	sort.Strings(names)
	return names
}

func findFramework(name string) (framework, error) {
	wanted := strings.ToLower(strings.TrimSpace(name))
	for _, item := range frameworks {
		if item.name == wanted {
			return item, nil
		}
	}
	return framework{}, fmt.Errorf("unknown testing framework %q: choose one of %s", name, strings.Join(frameworkNames(), ", "))
}

// detectPackageManager prefers the manager that created the project's lock
// file so a second, conflicting lock file is not created. npm is the default.
func detectPackageManager(projectRoot string) packageManager {
	lockFiles := []struct {
		file    string
		manager packageManager
	}{
		{"bun.lock", managerBun},
		{"bun.lockb", managerBun},
		{"pnpm-lock.yaml", managerPnpm},
		{"yarn.lock", managerYarn},
	}
	for _, lock := range lockFiles {
		if fileExists(filepath.Join(projectRoot, lock.file)) {
			return lock.manager
		}
	}
	return managerNpm
}

// installCommand returns the executable and arguments that add packages as dev dependencies.
func installCommand(manager packageManager, packages []string) (string, []string) {
	switch manager {
	case managerBun:
		return "bun", append([]string{"add", "--dev"}, packages...)
	case managerPnpm:
		return "pnpm", append([]string{"add", "-D"}, packages...)
	case managerYarn:
		return "yarn", append([]string{"add", "-D"}, packages...)
	default:
		return "npm", append([]string{"install", "--save-dev"}, packages...)
	}
}

// installedSection reports which package.json section lists the package, or "" if none does.
func installedSection(projectRoot string, packageName string) (string, error) {
	path := filepath.Join(projectRoot, "package.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("could not read %q: %w", path, err)
	}
	var manifest struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return "", fmt.Errorf("%q is not valid JSON: %w", path, err)
	}
	if _, found := manifest.DevDependencies[packageName]; found {
		return "devDependencies", nil
	}
	if _, found := manifest.Dependencies[packageName]; found {
		return "dependencies", nil
	}
	return "", nil
}

// installFramework installs the named framework into the project that contains
// startDir. It returns the install command's exit code.
func installFramework(name string, startDir string) (int, error) {
	selected, err := findFramework(name)
	if err != nil {
		return 2, err
	}
	projectRoot := findProjectRoot(startDir, "")
	if projectRoot == "" {
		return 1, fmt.Errorf("no package.json found in %q or any parent folder; run 'npm init -y' in your project folder first", startDir)
	}

	var missing []string
	for _, packageName := range selected.packages {
		section, err := installedSection(projectRoot, packageName)
		if err != nil {
			return 1, err
		}
		if section != "" {
			fmt.Printf("%s is already listed in %s of %s\n", packageName, section, filepath.Join(projectRoot, "package.json"))
			continue
		}
		missing = append(missing, packageName)
	}
	if len(missing) == 0 {
		return 0, nil
	}

	manager := detectPackageManager(projectRoot)
	executable, args := installCommand(manager, missing)
	if _, err := exec.LookPath(executable); err != nil {
		return 1, fmt.Errorf("could not find %q on PATH; install it or add it to PATH, then try again: %w", executable, err)
	}
	fmt.Printf("Installing %s in %s\n> %s %s\n", selected.name, projectRoot, executable, strings.Join(args, " "))

	command := exec.Command(executable, args...)
	command.Dir = projectRoot
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Stdin = os.Stdin
	if runErr := command.Run(); runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			return exitErr.ExitCode(), fmt.Errorf("%s exited with code %d while installing %s; see the output above", executable, exitErr.ExitCode(), selected.name)
		}
		return 1, fmt.Errorf("could not run %q in %q: %w", executable, projectRoot, runErr)
	}
	fmt.Printf("Installed %s.\n", selected.name)
	if selected.note != "" {
		fmt.Println(selected.note)
	}
	return 0, nil
}

// promptInstallFramework is the Options menu flow for installing a framework.
func promptInstallFramework(startDir string) error {
	names := frameworkNames()
	fmt.Println()
	for index, name := range names {
		fmt.Printf("  %d. %s\n", index+1, name)
	}
	answer, err := promptLine("Framework to install (number or name, blank to cancel): ")
	if err != nil {
		return err
	}
	if answer == "" {
		return nil
	}
	chosen := answer
	if number := strings.TrimSpace(answer); len(number) <= 2 {
		var selection int
		if _, scanErr := fmt.Sscanf(number, "%d", &selection); scanErr == nil {
			if selection < 1 || selection > len(names) {
				return fmt.Errorf("%d is not a valid choice: pick 1 to %d", selection, len(names))
			}
			chosen = names[selection-1]
		}
	}
	if _, err := installFramework(chosen, startDir); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	return nil
}
