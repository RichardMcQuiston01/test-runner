package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// envMode controls when tstest asks about environment variables.
type envMode string

const (
	// envModeOff never loads or asks for environment variables (unless flags are given).
	envModeOff envMode = "off"
	// envModeAuto loads <project>/.env when it exists, without asking.
	envModeAuto envMode = "auto"
	// envModeAsk shows a window (or console prompts) before every run.
	envModeAsk envMode = "ask"
)

var errEnvCancelled error = errors.New("cancelled at the environment prompt; no test was run")

var envKeyPattern *regexp.Regexp = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// envVar is one environment variable for the test run. Values are never printed or logged.
type envVar struct {
	key    string
	value  string
	source string // "file" or "entered"
}

// parseEnvText parses .env style text (KEY=VALUE per line). Blank lines and
// lines starting with # are ignored, an optional "export " prefix is allowed,
// and matching single or double quotes around a value are removed. Bad lines
// are skipped and reported as warnings that name the line but never the value.
func parseEnvText(text string, label string, source string) ([]envVar, []string) {
	var vars []envVar
	var warnings []string
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	for index, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		key, value, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !found || !envKeyPattern.MatchString(key) {
			warnings = append(warnings, fmt.Sprintf("%s line %d is not KEY=VALUE (key may use letters, digits and _); skipped", label, index+1))
			continue
		}
		vars = append(vars, envVar{key: key, value: cleanEnvValue(value), source: source})
	}
	return vars, warnings
}

func cleanEnvValue(raw string) string {
	value := strings.TrimSpace(raw)
	if len(value) >= 2 {
		first, last := value[0], value[len(value)-1]
		if (first == '"' || first == '\'') && first == last {
			return value[1 : len(value)-1]
		}
	}
	if cut := strings.Index(value, " #"); cut >= 0 {
		value = strings.TrimSpace(value[:cut])
	}
	return value
}

func loadEnvFile(path string) ([]envVar, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("could not read environment file %q: %w", path, err)
	}
	vars, warnings := parseEnvText(string(data), filepath.Base(path), "file")
	return vars, warnings, nil
}

// resolveEnvFilePath finds an environment file given as an absolute path or a
// path relative to the current folder or the project root.
func resolveEnvFilePath(input string, cwd string, projectRoot string) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(input), `"`)
	if filepath.IsAbs(trimmed) {
		if fileExists(trimmed) {
			return trimmed, nil
		}
		return "", fmt.Errorf("environment file %q was not found", trimmed)
	}
	for _, base := range []string{cwd, projectRoot} {
		candidate := filepath.Join(base, trimmed)
		if fileExists(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("environment file %q was not found (looked in %q and %q)", trimmed, cwd, projectRoot)
}

// mergeEnv returns base with vars applied on top. Later entries win, which is
// the same result as running SET KEY=VALUE for each variable before the test.
func mergeEnv(base []string, vars []envVar) []string {
	merged := make([]string, 0, len(base)+len(vars))
	merged = append(merged, base...)
	for _, item := range vars {
		merged = append(merged, item.key+"="+item.value)
	}
	return merged
}

// finalizeEnv keeps the last value for each key (case-insensitively on
// Windows) so the summary matches what the test will see.
func finalizeEnv(vars []envVar) []envVar {
	positions := map[string]int{}
	var result []envVar
	for _, item := range vars {
		name := item.key
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		if position, seen := positions[name]; seen {
			result[position] = item
			continue
		}
		positions[name] = len(result)
		result = append(result, item)
	}
	return result
}

func describeEnv(vars []envVar) string {
	names := make([]string, 0, len(vars))
	fromFile, entered := 0, 0
	for _, item := range vars {
		names = append(names, item.key)
		if item.source == "file" {
			fromFile++
		} else {
			entered++
		}
	}
	return fmt.Sprintf("Environment: %s (%d from file, %d entered; values hidden)", strings.Join(names, ", "), fromFile, entered)
}

const envDialogScript string = `
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
function Pt($x, $y) { New-Object System.Drawing.Point($x, $y) }
function Sz($w, $h) { New-Object System.Drawing.Size($w, $h) }

$form = New-Object System.Windows.Forms.Form
$form.Text = 'TS Test Runner - Environment variables'
$form.ClientSize = Sz 548 400
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.MinimizeBox = $false
$form.TopMost = $true

$fileLabel = New-Object System.Windows.Forms.Label
$fileLabel.Text = 'Environment file (.env) - optional:'
$fileLabel.Location = Pt 16 14
$fileLabel.AutoSize = $true

$fileBox = New-Object System.Windows.Forms.TextBox
$fileBox.Location = Pt 16 38
$fileBox.Size = Sz 420 24
$fileBox.Text = $env:TSTEST_ENV_FILE

$browse = New-Object System.Windows.Forms.Button
$browse.Text = 'Browse...'
$browse.Location = Pt 446 36
$browse.Size = Sz 86 27
$browse.Add_Click({
  $dialog = New-Object System.Windows.Forms.OpenFileDialog
  $dialog.Filter = 'Environment files (.env, *.env)|.env;*.env|All files (*.*)|*.*'
  $dialog.CheckFileExists = $true
  if ($fileBox.Text -and (Test-Path -LiteralPath (Split-Path -Parent $fileBox.Text) -ErrorAction SilentlyContinue)) {
    $dialog.InitialDirectory = Split-Path -Parent $fileBox.Text
  } elseif ($env:TSTEST_PROJECT_DIR) {
    $dialog.InitialDirectory = $env:TSTEST_PROJECT_DIR
  }
  if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { $fileBox.Text = $dialog.FileName }
})

$varsLabel = New-Object System.Windows.Forms.Label
$varsLabel.Text = 'Extra variables - one KEY=VALUE per line (these override the file):'
$varsLabel.Location = Pt 16 78
$varsLabel.AutoSize = $true

$varsBox = New-Object System.Windows.Forms.TextBox
$varsBox.Location = Pt 16 102
$varsBox.Size = Sz 516 232
$varsBox.Multiline = $true
$varsBox.AcceptsReturn = $true
$varsBox.ScrollBars = 'Vertical'
$varsBox.WordWrap = $false
$varsBox.Font = New-Object System.Drawing.Font('Consolas', 10)
$varsBox.Text = $env:TSTEST_ENV_VARS

$note = New-Object System.Windows.Forms.Label
$note.Text = 'Used for this run only. Values are not saved, printed or written to the output file.'
$note.Location = Pt 16 344
$note.AutoSize = $true

$ok = New-Object System.Windows.Forms.Button
$ok.Text = 'Run Tests'
$ok.Location = Pt 340 366
$ok.Size = Sz 94 27
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK

$cancel = New-Object System.Windows.Forms.Button
$cancel.Text = 'Cancel'
$cancel.Location = Pt 440 366
$cancel.Size = Sz 92 27
$cancel.DialogResult = [System.Windows.Forms.DialogResult]::Cancel

$form.CancelButton = $cancel
$form.Controls.AddRange(@($fileLabel, $fileBox, $browse, $varsLabel, $varsBox, $note, $ok, $cancel))

if ($form.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {
  @{ file = $fileBox.Text; vars = $varsBox.Text } | ConvertTo-Json -Compress
  exit 0
}
exit 2
`

type envDialogResult struct {
	File string `json:"file"`
	Vars string `json:"vars"`
}

// showEnvDialog opens a Windows form for choosing an .env file and typing
// KEY=VALUE lines. It returns errEnvCancelled when the user cancels.
func showEnvDialog(defaultFile string, defaultVars string, projectRoot string) (envDialogResult, error) {
	var result envDialogResult
	if runtime.GOOS != "windows" || os.Getenv("TSTEST_NO_DIALOG") != "" {
		return result, errors.New("the environment window is only available on Windows")
	}
	command := exec.Command(systemTool(`WindowsPowerShell\v1.0\powershell.exe`),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShell(envDialogScript))
	command.Env = append(os.Environ(),
		"TSTEST_ENV_FILE="+defaultFile,
		"TSTEST_ENV_VARS="+defaultVars,
		"TSTEST_PROJECT_DIR="+projectRoot)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 {
			return result, errEnvCancelled
		}
		return result, fmt.Errorf("the environment window failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &result); err != nil {
		return result, fmt.Errorf("the environment window returned unexpected output: %w", err)
	}
	return result, nil
}

// promptEnvConsole is the text version of the environment window.
func promptEnvConsole(defaultFile string, defaultVars string) (envDialogResult, error) {
	var result envDialogResult
	label := "Environment file (blank for none): "
	if defaultFile != "" {
		label = fmt.Sprintf("Environment file [%s] (type none to skip): ", defaultFile)
	}
	answer, err := promptLine(label)
	if err != nil {
		return result, err
	}
	switch {
	case strings.EqualFold(answer, "none"):
		result.File = ""
	case answer == "":
		result.File = defaultFile
	default:
		result.File = answer
	}

	var lines []string
	if defaultVars != "" {
		lines = append(lines, defaultVars)
	}
	fmt.Println("Extra variables, one KEY=VALUE per line. Press Enter on an empty line to finish.")
	for {
		line, err := promptLine("> ")
		if err != nil {
			return result, err
		}
		if line == "" {
			break
		}
		lines = append(lines, line)
	}
	result.Vars = strings.Join(lines, "\n")
	return result, nil
}

// collectEnvironment decides which environment variables the test run gets,
// from flags, the project's .env (auto mode) and the optional window.
func collectEnvironment(opts cliOptions, cfg config, cwd string, projectRoot string) ([]envVar, error) {
	mode := cfg.EnvMode
	if opts.noEnv {
		mode = envModeOff
	}
	if opts.askEnv {
		mode = envModeAsk
	}

	fileInput := opts.envFile
	pairText := strings.Join(opts.envPairs, "\n")
	if fileInput == "" && mode != envModeOff {
		if candidate := filepath.Join(projectRoot, ".env"); fileExists(candidate) {
			fileInput = candidate
		}
	}
	if mode == envModeOff && fileInput == "" && pairText == "" {
		return nil, nil
	}

	if mode == envModeAsk {
		answer, err := showEnvDialog(fileInput, pairText, projectRoot)
		if errors.Is(err, errEnvCancelled) {
			return nil, err
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "note:", err, "- using console prompts instead")
			answer, err = promptEnvConsole(fileInput, pairText)
			if err != nil {
				return nil, err
			}
		}
		fileInput, pairText = strings.TrimSpace(answer.File), answer.Vars
	}

	var vars []envVar
	var warnings []string
	if fileInput != "" {
		path, err := resolveEnvFilePath(fileInput, cwd, projectRoot)
		if err != nil {
			return nil, err
		}
		fileVars, fileWarnings, err := loadEnvFile(path)
		if err != nil {
			return nil, err
		}
		vars = append(vars, fileVars...)
		warnings = append(warnings, fileWarnings...)
	}
	enteredVars, enteredWarnings := parseEnvText(pairText, "entered text", "entered")
	vars = append(vars, enteredVars...)
	warnings = append(warnings, enteredWarnings...)
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, "warning:", warning)
	}
	return finalizeEnv(vars), nil
}
