package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ensureGitIgnored appends outputPath to <root>/.gitignore when both .git and
// .gitignore exist, the output lies inside root, and no equivalent entry is
// present yet. It reports whether the file was modified.
func ensureGitIgnored(root string, outputPath string) (bool, error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return false, nil
	}
	gitignorePath := filepath.Join(root, ".gitignore")
	existing, err := os.ReadFile(gitignorePath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("could not read %q: %w", gitignorePath, err)
	}

	relative, err := filepath.Rel(root, outputPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return false, nil
	}
	entry := filepath.ToSlash(relative)

	for _, line := range strings.Split(string(existing), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == entry || trimmed == "/"+entry {
			return false, nil
		}
	}

	addition := entry + "\n"
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		addition = "\n" + addition
	}
	file, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return false, fmt.Errorf("could not open %q for appending: %w", gitignorePath, err)
	}
	defer file.Close()
	if _, err := file.WriteString(addition); err != nil {
		return false, fmt.Errorf("could not append %q to %q: %w", entry, gitignorePath, err)
	}
	return true, nil
}
