package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type runnerKind string

const (
	runnerBun  runnerKind = "bun"
	runnerNpm  runnerKind = "npm"
	runnerVite runnerKind = "vite"
)

type runPlan struct {
	runner      runnerKind
	projectRoot string
	testFile    string // path passed to the runner, relative to projectRoot when possible
	timeoutMs   int    // 0 means "do not pass a timeout"
	outputPath  string
	env         []envVar // extra environment variables for the test run
}

func parseTimeout(value string) (int, error) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid timeout %q: expected a positive whole number of milliseconds", value)
	}
	return parsed, nil
}

func parseRunner(value string) (runnerKind, error) {
	switch runnerKind(strings.ToLower(value)) {
	case runnerBun:
		return runnerBun, nil
	case runnerNpm:
		return runnerNpm, nil
	case runnerVite:
		return runnerVite, nil
	}
	return "", fmt.Errorf("unknown runner %q: use bun, npm or vite", value)
}

// runnerTestFileArg formats the test path for the runner (./relative/with/forward/slashes).
func runnerTestFileArg(projectRoot string, testPath string) string {
	relative, err := filepath.Rel(projectRoot, testPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return testPath
	}
	return "./" + filepath.ToSlash(relative)
}

// buildCommand returns the executable and arguments for the plan, plus a note
// when an option could not be applied to the chosen runner.
func buildCommand(plan runPlan) (name string, args []string, note string) {
	switch plan.runner {
	case runnerNpm:
		if plan.timeoutMs > 0 {
			note = "npm test has no standard timeout flag; the timeout was not applied."
		}
		return "npm", []string{"test", "--", plan.testFile}, note
	case runnerVite:
		args = []string{"vitest", "run"}
		if plan.timeoutMs > 0 {
			args = append(args, "--testTimeout", strconv.Itoa(plan.timeoutMs))
		}
		return "npx", append(args, plan.testFile), ""
	default:
		args = []string{"test"}
		if plan.timeoutMs > 0 {
			args = append(args, "--timeout", strconv.Itoa(plan.timeoutMs))
		}
		return "bun", append(args, plan.testFile), ""
	}
}

// displayCommand renders the equivalent shell command for the user.
func displayCommand(name string, args []string, outputPath string) string {
	return fmt.Sprintf("%s %s > %s 2>&1", name, strings.Join(args, " "), outputPath)
}

// executePlan runs the command with stdout and stderr redirected to the
// output file. A failing test run is reported through the exit code, not an
// error; the error is reserved for problems launching the command.
func executePlan(name string, args []string, plan runPlan) (int, error) {
	if _, err := exec.LookPath(name); err != nil {
		return 1, fmt.Errorf("could not find %q on PATH; install it (bun: https://bun.sh) or add it to PATH, then try again: %w", name, err)
	}
	if err := os.MkdirAll(filepath.Dir(plan.outputPath), 0o755); err != nil {
		return 1, fmt.Errorf("could not create output folder %q: %w", filepath.Dir(plan.outputPath), err)
	}
	outputFile, err := os.Create(plan.outputPath)
	if err != nil {
		return 1, fmt.Errorf("could not create output file %q: %w", plan.outputPath, err)
	}
	defer outputFile.Close()

	command := exec.Command(name, args...)
	command.Dir = plan.projectRoot
	if len(plan.env) > 0 {
		command.Env = mergeEnv(os.Environ(), plan.env)
	}
	command.Stdout = outputFile
	command.Stderr = outputFile
	command.Stdin = os.Stdin

	runErr := command.Run()
	if runErr == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, fmt.Errorf("could not run %q in %q: %w", name, plan.projectRoot, runErr)
}
