package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxListedFiles int = 10

var testFilePattern *regexp.Regexp = regexp.MustCompile(`(?i)\.(test|spec)\.(ts|tsx|mts|cts|js|jsx|mjs|cjs)$`)

type testFileInfo struct {
	name     string
	modified time.Time
}

// resolveInteractiveRoot returns the directory whose ./test folder is listed.
// When run from a "scripts" directory, the parent directory is used instead.
func resolveInteractiveRoot(cwd string) string {
	if strings.EqualFold(filepath.Base(cwd), "scripts") {
		return filepath.Dir(cwd)
	}
	return cwd
}

// findProjectRoot walks up from startDir looking for package.json.
func findProjectRoot(startDir string, fallback string) string {
	dir := startDir
	for {
		if info, err := os.Stat(filepath.Join(dir, "package.json")); err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return fallback
		}
		dir = parent
	}
}

// listTestFiles returns test files in dir, newest first. A missing directory
// yields (nil, nil) so callers can fall back to a plain filename prompt.
func listTestFiles(dir string) ([]testFileInfo, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read test directory %q: %w", dir, err)
	}
	files := make([]testFileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !testFilePattern.MatchString(entry.Name()) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil, fmt.Errorf("could not read file info for %q: %w", filepath.Join(dir, entry.Name()), infoErr)
		}
		files = append(files, testFileInfo{name: entry.Name(), modified: info.ModTime()})
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].modified.Equal(files[j].modified) {
			return files[i].name < files[j].name
		}
		return files[i].modified.After(files[j].modified)
	})
	return files, nil
}

// formatTestListing numbers files from 0 and appends "..." when more exist.
func formatTestListing(files []testFileInfo, limit int) []string {
	shown := min(len(files), limit)
	lines := make([]string, 0, shown+1)
	for index := 0; index < shown; index++ {
		lines = append(lines, fmt.Sprintf("%d. %s", index, files[index].name))
	}
	if len(files) > limit {
		lines = append(lines, "...")
	}
	return lines
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// resolveTestSelection turns user input (list number or filename/path) into an
// absolute path. fromList is true when the file was found via the ./test
// listing, in which case the interactive root is the project root.
func resolveTestSelection(input string, files []testFileInfo, testDir string, cwd string) (path string, fromList bool, err error) {
	trimmed := strings.Trim(strings.TrimSpace(input), `"`)
	if trimmed == "" {
		return "", false, errors.New("no test file was entered; enter a number from the list or a filename")
	}

	if number, convErr := strconv.Atoi(trimmed); convErr == nil {
		shown := min(len(files), maxListedFiles)
		if number < 0 || number >= shown {
			if shown == 0 {
				return "", false, fmt.Errorf("%d is not a valid selection: no test files were listed", number)
			}
			return "", false, fmt.Errorf("%d is not a valid selection: choose a number from 0 to %d", number, shown-1)
		}
		return filepath.Join(testDir, files[number].name), true, nil
	}

	candidates := []string{trimmed}
	if !filepath.IsAbs(trimmed) {
		candidates = []string{filepath.Join(cwd, trimmed)}
	}
	for _, candidate := range candidates {
		if fileExists(candidate) {
			return candidate, false, nil
		}
	}
	inTestDir := filepath.Join(testDir, trimmed)
	if fileExists(inTestDir) {
		return inTestDir, true, nil
	}
	return "", false, fmt.Errorf("test file %q was not found (looked in %q and %q)", trimmed, cwd, testDir)
}
