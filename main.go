package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const version string = "1.0.0"

const usageText string = `tstest - run TypeScript tests and save the output to a file

Usage:
  tstest [options] [testfile | number]
  tstest install | uninstall | config | help

Options:
  -r, --runner <bun|npm|vite>   Test runner (default: bun)
  -t, --timeout <ms>            Timeout in milliseconds (omitted when not given)
  -o, --out <file>              Output file (default: out.txt, see 'tstest config')
      --pause                   Wait for Enter before exiting (used by the context menu)
      --install <framework>     Install a testing framework as a dev dependency, then exit
                                (vitest, jest, cypress, playwright, mocha)
      --no-gitignore            Do not add the output file to .gitignore on this run
      --env-file <file>         Load KEY=VALUE lines from a .env file for the test run
      --env KEY=VALUE           Set one variable for the test run (repeat for more)
      --ask-env                 Show the environment window on this run
      --no-env                  Ignore the environment settings on this run

With no test file, ./test is listed (newest first, numbered from 0) and you are
prompted for a number or filename. From a ./scripts folder, ../test is used.
If .git and .gitignore exist, the output file is added to .gitignore.
`

var stdinReader *bufio.Reader = bufio.NewReader(os.Stdin)

type cliOptions struct {
	subcommand string
	runner     runnerKind
	timeoutMs  int
	outputFile string
	pause      bool
	testInput  string
	installFw  string

	noGitIgnore bool
	envFile     string
	envPairs    []string
	askEnv      bool
	noEnv       bool
}

func promptLine(prompt string) (string, error) {
	fmt.Print(prompt)
	line, err := stdinReader.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", fmt.Errorf("could not read input (is stdin a terminal?): %w", err)
	}
	return strings.TrimSpace(line), nil
}

func waitForEnter() {
	fmt.Print("\nPress Enter to close...")
	_, _ = stdinReader.ReadString('\n')
}

func parseArgs(args []string) (cliOptions, error) {
	opts := cliOptions{runner: runnerBun}
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "install", "uninstall", "config", "help", "-h", "--help", "version", "-v", "--version":
			opts.subcommand = strings.TrimLeft(strings.ToLower(args[0]), "-")
			if opts.subcommand == "config" && len(args) > 1 {
				opts.testInput = args[1] // file or folder that identifies the project
			}
			return opts, nil
		}
	}

	for index := 0; index < len(args); index++ {
		arg := args[index]
		name, inlineValue, hasInline := strings.Cut(arg, "=")
		nextValue := func() (string, error) {
			if hasInline {
				return inlineValue, nil
			}
			if index+1 >= len(args) {
				return "", fmt.Errorf("option %s needs a value", name)
			}
			index++
			return args[index], nil
		}

		switch name {
		case "-r", "--runner":
			value, err := nextValue()
			if err != nil {
				return opts, err
			}
			parsed, err := parseRunner(value)
			if err != nil {
				return opts, err
			}
			opts.runner = parsed
		case "-t", "--timeout":
			value, err := nextValue()
			if err != nil {
				return opts, err
			}
			parsed, err := parseTimeout(value)
			if err != nil {
				return opts, err
			}
			opts.timeoutMs = parsed
		case "-o", "--out":
			value, err := nextValue()
			if err != nil {
				return opts, err
			}
			opts.outputFile = value
		case "--install":
			value, err := nextValue()
			if err != nil {
				return opts, fmt.Errorf("%w (choose one of %s)", err, strings.Join(frameworkNames(), ", "))
			}
			opts.installFw = value
		case "--no-gitignore":
			opts.noGitIgnore = true
		case "--ask-env":
			opts.askEnv = true
		case "--no-env":
			opts.noEnv = true
		case "--env-file":
			value, err := nextValue()
			if err != nil {
				return opts, err
			}
			opts.envFile = value
		case "--env":
			value, err := nextValue()
			if err != nil {
				return opts, err
			}
			if key, _, found := strings.Cut(value, "="); !found || !envKeyPattern.MatchString(strings.TrimSpace(key)) {
				return opts, fmt.Errorf("invalid --env value: expected KEY=VALUE where KEY uses letters, digits and _")
			}
			opts.envPairs = append(opts.envPairs, value)
		case "--pause":
			opts.pause = true
		default:
			if strings.HasPrefix(arg, "-") && len(arg) > 1 {
				return opts, fmt.Errorf("unknown option %q (run 'tstest help')", arg)
			}
			if opts.testInput != "" {
				return opts, fmt.Errorf("unexpected extra argument %q; only one test file can be given", arg)
			}
			opts.testInput = arg
		}
	}
	return opts, nil
}

func resolveOutputPath(outputFile string, cfg config, projectRoot string, testPath string) (string, error) {
	if filepath.IsAbs(outputFile) {
		return outputFile, nil
	}
	switch cfg.OutputDirMode {
	case outputDirTestFile:
		return filepath.Join(filepath.Dir(testPath), outputFile), nil
	case outputDirDefined:
		if cfg.OutputDir == "" {
			return "", errors.New("output folder mode is 'defined' but no folder is set; run 'tstest config' (option 3)")
		}
		return filepath.Join(cfg.OutputDir, outputFile), nil
	default:
		return filepath.Join(projectRoot, outputFile), nil
	}
}

func promptTimeout() (int, error) {
	for attempt := 0; attempt < 3; attempt++ {
		value, err := promptLine("Timeout in ms (blank for none): ")
		if err != nil {
			return 0, err
		}
		if value == "" {
			return 0, nil
		}
		parsed, parseErr := parseTimeout(value)
		if parseErr == nil {
			return parsed, nil
		}
		fmt.Println(parseErr)
	}
	return 0, errors.New("no valid timeout was entered after 3 attempts")
}

func runTests(opts cliOptions) (int, error) {
	cfg, cfgErr := loadConfig()
	if cfgErr != nil {
		fmt.Fprintln(os.Stderr, "warning:", cfgErr)
		cfg = defaultConfig()
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 1, fmt.Errorf("could not determine the current directory: %w", err)
	}

	interactiveRoot := resolveInteractiveRoot(cwd)
	testDir := filepath.Join(interactiveRoot, "test")
	files, err := listTestFiles(testDir)
	if err != nil {
		return 1, err
	}

	input := opts.testInput
	interactive := input == ""
	if interactive {
		for _, line := range formatTestListing(files, maxListedFiles) {
			fmt.Println(line)
		}
		input, err = promptLine("Test file (number or filename): ")
		if err != nil {
			return 1, err
		}
	}

	testPath, fromList, err := resolveTestSelection(input, files, testDir, cwd)
	if err != nil {
		return 1, err
	}
	projectRoot := interactiveRoot
	if !fromList {
		projectRoot = findProjectRoot(filepath.Dir(testPath), interactiveRoot)
	}

	timeoutMs := opts.timeoutMs
	outputFile := opts.outputFile
	if interactive {
		if timeoutMs == 0 {
			if timeoutMs, err = promptTimeout(); err != nil {
				return 1, err
			}
		}
		if outputFile == "" {
			answer, promptErr := promptLine(fmt.Sprintf("Output file [%s]: ", cfg.DefaultOutputFile))
			if promptErr != nil {
				return 1, promptErr
			}
			outputFile = answer
		}
	}
	if timeoutMs == 0 {
		timeoutMs = cfg.DefaultTimeoutMs
	}
	if outputFile == "" {
		outputFile = cfg.DefaultOutputFile
	}

	outputPath, err := resolveOutputPath(outputFile, cfg, projectRoot, testPath)
	if err != nil {
		return 1, err
	}
	envVars, err := collectEnvironment(opts, cfg, cwd, projectRoot)
	if err != nil {
		return 1, err
	}
	plan := runPlan{
		runner:      opts.runner,
		projectRoot: projectRoot,
		testFile:    runnerTestFileArg(projectRoot, testPath),
		timeoutMs:   timeoutMs,
		outputPath:  outputPath,
		env:         envVars,
	}

	if cfg.UpdateGitIgnore && !opts.noGitIgnore {
		added, gitErr := ensureGitIgnored(projectRoot, outputPath)
		if gitErr != nil {
			fmt.Fprintln(os.Stderr, "warning:", gitErr)
		} else if added {
			fmt.Println("Added", filepath.Base(outputPath), "to .gitignore")
		}
	}
	if len(envVars) > 0 {
		fmt.Println(describeEnv(envVars))
	}

	name, args, note := buildCommand(plan)
	if note != "" {
		fmt.Fprintln(os.Stderr, "note:", note)
	}
	fmt.Println(displayCommand(name, args, outputPath))
	fmt.Println("Running in", projectRoot, "...")

	exitCode, err := executePlan(name, args, plan)
	if err != nil {
		return exitCode, err
	}
	status := "passed"
	if exitCode != 0 {
		status = "failed"
	}
	fmt.Printf("Tests %s (exit code %d). Output saved to %s\n", status, exitCode, outputPath)
	return exitCode, nil
}

func runFrameworkInstall(name string) (int, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return 1, fmt.Errorf("could not determine the current directory: %w", err)
	}
	return installFramework(name, cwd)
}

func run(args []string) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}

	switch opts.subcommand {
	case "help", "h":
		fmt.Print(usageText)
		return 0
	case "version", "v":
		fmt.Println("tstest", version)
		return 0
	case "install":
		if err := installSelf(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		return 0
	case "uninstall":
		if err := uninstallSelf(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		return 0
	case "config":
		if err := runConfigMenu(opts.testInput); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		return 0
	}

	var exitCode int
	if opts.installFw != "" {
		exitCode, err = runFrameworkInstall(opts.installFw)
	} else {
		exitCode, err = runTests(opts)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if exitCode == 0 {
			exitCode = 1
		}
	}
	if opts.pause {
		waitForEnter()
	}
	return exitCode
}

func main() {
	os.Exit(run(os.Args[1:]))
}
