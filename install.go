package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

const menuKeyName string = "TSTestRunner"

var contextMenuExtensions []string = []string{".ts", ".tsx", ".mts", ".js"}

type menuEntry struct {
	keyName string
	label   string
	args    string // appended after the quoted exe path; %1 is the clicked file
}

var menuEntries []menuEntry = []menuEntry{
	{keyName: "1bun", label: "Bun Test", args: `--runner bun --pause "%1"`},
	{keyName: "2npm", label: "NPM Test", args: `--runner npm --pause "%1"`},
	{keyName: "3vite", label: "Vite Test", args: `--runner vite --pause "%1"`},
	{keyName: "4options", label: "Options...", args: `config "%1"`},
}

const pathScript string = `
$ProgressPreference = 'SilentlyContinue'
$dir = $env:TSTEST_DIR
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
$current = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
$entries = @($current -split ';' | Where-Object { $_ -ne '' })
if ($env:TSTEST_MODE -eq 'remove') {
  $entries = @($entries | Where-Object { $_ -ne $dir })
  $result = 'removed'
} elseif ($entries -notcontains $dir) {
  $entries += $dir
  $result = 'added'
} else {
  $result = 'already present'
}
$key.SetValue('Path', ($entries -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
$key.Close()
# Setting and clearing a user variable makes Windows broadcast the environment change.
[Environment]::SetEnvironmentVariable('TSTEST_REFRESH', '1', 'User')
[Environment]::SetEnvironmentVariable('TSTEST_REFRESH', $null, 'User')
Write-Output $result
`

func requireWindows(action string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("%s is only supported on Windows (this build targets %s)", action, runtime.GOOS)
	}
	return nil
}

func installDir() (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return "", errors.New("the LOCALAPPDATA environment variable is not set; cannot choose an install folder")
	}
	return filepath.Join(localAppData, "tstest"), nil
}

func copyFile(source string, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("could not open %q: %w", source, err)
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("could not write %q (is tstest still running from there?): %w", destination, err)
	}
	defer output.Close()
	if _, err := io.Copy(output, input); err != nil {
		return fmt.Errorf("could not copy %q to %q: %w", source, destination, err)
	}
	return nil
}

// systemTool returns the full path of a Windows tool under System32. The
// program must not depend on System32 being on PATH, so it looks there first
// and only falls back to a PATH lookup of the bare name.
func systemTool(relativePath string) string {
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	fullPath := filepath.Join(systemRoot, "System32", relativePath)
	if fileExists(fullPath) {
		return fullPath
	}
	return filepath.Base(relativePath)
}

// encodePowerShell converts a script to the Base64 UTF-16 form that
// powershell.exe -EncodedCommand expects, which avoids all quoting problems.
func encodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		raw = append(raw, byte(unit), byte(unit>>8))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func runPowerShell(script string, extraEnv []string) (string, error) {
	command := exec.Command(systemTool(`WindowsPowerShell\v1.0\powershell.exe`),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShell(script))
	command.Env = append(os.Environ(), extraEnv...)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("PowerShell failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func regAdd(keyPath string, valueName string, value string) error {
	args := []string{"add", keyPath}
	if valueName == "" {
		args = append(args, "/ve")
	} else {
		args = append(args, "/v", valueName)
	}
	args = append(args, "/t", "REG_SZ", "/d", value, "/f")
	if output, err := exec.Command(systemTool("reg.exe"), args...).CombinedOutput(); err != nil {
		return fmt.Errorf("reg add %q failed: %w: %s", keyPath, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func registerContextMenu(exePath string) error {
	quotedExe := `"` + exePath + `"`
	for _, extension := range contextMenuExtensions {
		root := `HKCU\Software\Classes\SystemFileAssociations\` + extension + `\shell\` + menuKeyName
		if err := regAdd(root, "MUIVerb", "TS Test Runner"); err != nil {
			return err
		}
		if err := regAdd(root, "SubCommands", ""); err != nil {
			return err
		}
		if err := regAdd(root, "Icon", exePath); err != nil {
			return err
		}
		for _, entry := range menuEntries {
			entryKey := root + `\shell\` + entry.keyName
			if err := regAdd(entryKey, "MUIVerb", entry.label); err != nil {
				return err
			}
			if err := regAdd(entryKey+`\command`, "", quotedExe+" "+entry.args); err != nil {
				return err
			}
		}
	}
	return nil
}

func installSelf() error {
	if err := requireWindows("install"); err != nil {
		return err
	}
	currentExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not determine the path of the running program: %w", err)
	}
	dir, err := installDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create install folder %q: %w", dir, err)
	}
	installedExe := filepath.Join(dir, "tstest.exe")
	if !strings.EqualFold(currentExe, installedExe) {
		if err := copyFile(currentExe, installedExe); err != nil {
			return err
		}
	}
	fmt.Println("Installed program:", installedExe)

	result, err := runPowerShell(pathScript, []string{"TSTEST_DIR=" + dir, "TSTEST_MODE=add"})
	if err != nil {
		return fmt.Errorf("could not update the user PATH: %w", err)
	}
	fmt.Printf("User PATH: %s (%s)\n", result, dir)

	if err := registerContextMenu(installedExe); err != nil {
		return fmt.Errorf("could not register the Explorer context menu: %w", err)
	}
	fmt.Println("Context menu: registered 'TS Test Runner' for", strings.Join(contextMenuExtensions, ", "))
	fmt.Println("Open a new terminal to use 'tstest'. On Windows 11, use 'Show more options' (Shift+F10) in Explorer.")
	return nil
}

func uninstallSelf() error {
	if err := requireWindows("uninstall"); err != nil {
		return err
	}
	var failures []string
	for _, extension := range contextMenuExtensions {
		key := `HKCU\Software\Classes\SystemFileAssociations\` + extension + `\shell\` + menuKeyName
		output, err := exec.Command(systemTool("reg.exe"), "delete", key, "/f").CombinedOutput()
		if err != nil && !strings.Contains(string(output), "unable to find") {
			failures = append(failures, fmt.Sprintf("%s: %s", key, strings.TrimSpace(string(output))))
		}
	}
	dir, err := installDir()
	if err != nil {
		return err
	}
	if _, err := runPowerShell(pathScript, []string{"TSTEST_DIR=" + dir, "TSTEST_MODE=remove"}); err != nil {
		failures = append(failures, err.Error())
	}
	if len(failures) > 0 {
		return fmt.Errorf("uninstall finished with problems:\n  %s", strings.Join(failures, "\n  "))
	}
	fmt.Println("Removed the context menu and PATH entry. You can delete", dir, "once this program has exited.")
	return nil
}
