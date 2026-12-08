package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFileWithAge(t *testing.T, dir string, name string, age time.Duration) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("could not create %s: %v", path, err)
	}
	modified := time.Now().Add(-age)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatalf("could not set time on %s: %v", path, err)
	}
}

func TestListingOrderLimitAndEllipsis(t *testing.T) {
	dir := t.TempDir()
	for index := 0; index < 12; index++ {
		writeFileWithAge(t, dir, "t"+string(rune('a'+index))+".test.ts", time.Duration(index)*time.Hour)
	}
	writeFileWithAge(t, dir, "helper.ts", 0)

	files, err := listTestFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	lines := formatTestListing(files, maxListedFiles)
	if len(lines) != 11 || lines[0] != "0. ta.test.ts" || lines[9] != "9. tj.test.ts" || lines[10] != "..." {
		t.Fatalf("unexpected listing: %v", lines)
	}
}

func TestResolveSelection(t *testing.T) {
	dir := t.TempDir()
	writeFileWithAge(t, dir, "a.test.ts", time.Hour)
	writeFileWithAge(t, dir, "b.test.ts", 0)
	files, _ := listTestFiles(dir)

	path, fromList, err := resolveTestSelection("0", files, dir, t.TempDir())
	if err != nil || !fromList || filepath.Base(path) != "b.test.ts" {
		t.Fatalf("number selection failed: %v %v %v", path, fromList, err)
	}
	if _, _, err := resolveTestSelection("5", files, dir, t.TempDir()); err == nil {
		t.Fatal("expected out-of-range error")
	}
	path, _, err = resolveTestSelection("a.test.ts", files, dir, t.TempDir())
	if err != nil || filepath.Base(path) != "a.test.ts" {
		t.Fatalf("filename selection failed: %v %v", path, err)
	}
}

func TestGitIgnoreAppendOnce(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	ignorePath := filepath.Join(root, ".gitignore")
	if err := os.WriteFile(ignorePath, []byte("node_modules"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "out.txt")

	for attempt, wantAdded := range []bool{true, false} {
		added, err := ensureGitIgnored(root, output)
		if err != nil || added != wantAdded {
			t.Fatalf("attempt %d: added=%v err=%v", attempt, added, err)
		}
	}
	content, _ := os.ReadFile(ignorePath)
	if string(content) != "node_modules\nout.txt\n" {
		t.Fatalf("unexpected .gitignore: %q", content)
	}
}

func TestBuildCommand(t *testing.T) {
	plan := runPlan{runner: runnerBun, testFile: "./test/a.test.ts", timeoutMs: 600000}
	name, args, _ := buildCommand(plan)
	if name != "bun" || strings.Join(args, " ") != "test --timeout 600000 ./test/a.test.ts" {
		t.Fatalf("unexpected bun command: %s %v", name, args)
	}
	plan.timeoutMs = 0
	_, args, _ = buildCommand(plan)
	if strings.Contains(strings.Join(args, " "), "timeout") {
		t.Fatalf("timeout should be omitted: %v", args)
	}
}

func TestScriptsDirUsesParent(t *testing.T) {
	if got := resolveInteractiveRoot(filepath.Join("proj", "scripts")); got != "proj" {
		t.Fatalf("expected proj, got %s", got)
	}
}

func TestFindFramework(t *testing.T) {
	if _, err := findFramework("Vitest"); err != nil {
		t.Fatalf("expected vitest to be found: %v", err)
	}
	_, err := findFramework("nope")
	if err == nil || !strings.Contains(err.Error(), "cypress") {
		t.Fatalf("expected an error listing the choices, got %v", err)
	}
}

func TestInstallCommandAndManagerDetection(t *testing.T) {
	name, args := installCommand(managerNpm, []string{"vitest"})
	if name != "npm" || strings.Join(args, " ") != "install --save-dev vitest" {
		t.Fatalf("unexpected npm command: %s %v", name, args)
	}
	name, args = installCommand(managerBun, []string{"jest"})
	if name != "bun" || strings.Join(args, " ") != "add --dev jest" {
		t.Fatalf("unexpected bun command: %s %v", name, args)
	}

	root := t.TempDir()
	if detectPackageManager(root) != managerNpm {
		t.Fatal("expected npm by default")
	}
	if err := os.WriteFile(filepath.Join(root, "bun.lock"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if detectPackageManager(root) != managerBun {
		t.Fatal("expected bun when bun.lock exists")
	}
}

func TestInstalledSection(t *testing.T) {
	root := t.TempDir()
	manifest := `{"dependencies":{"a":"1"},"devDependencies":{"vitest":"2"}}`
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{"vitest": "devDependencies", "a": "dependencies", "jest": ""}
	for pkg, want := range cases {
		got, err := installedSection(root, pkg)
		if err != nil || got != want {
			t.Fatalf("%s: got %q err %v, want %q", pkg, got, err, want)
		}
	}
}

func TestParseEnvText(t *testing.T) {
	text := "# comment\r\nFOO=bar\r\nexport BAZ=\"quoted value\"\nSINGLE='x y'\nINLINE=value # trailing\nEMPTY=\nbad line\n9BAD=1\nURL=https://a.b/c?x=1#frag\n"
	vars, warnings := parseEnvText(text, ".env", "file")
	got := map[string]string{}
	for _, item := range vars {
		got[item.key] = item.value
	}
	want := map[string]string{"FOO": "bar", "BAZ": "quoted value", "SINGLE": "x y", "INLINE": "value", "EMPTY": "", "URL": "https://a.b/c?x=1#frag"}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("%s: got %q want %q", key, got[key], value)
		}
	}
	if len(warnings) != 2 || strings.Contains(strings.Join(warnings, " "), "bad line") {
		t.Fatalf("expected 2 warnings that do not echo values, got %v", warnings)
	}
}

func TestFinalizeAndMergeEnv(t *testing.T) {
	vars := finalizeEnv([]envVar{{"A", "1", "file"}, {"B", "2", "file"}, {"A", "3", "entered"}})
	if len(vars) != 2 || vars[0].value != "3" || vars[0].source != "entered" {
		t.Fatalf("later value should win: %+v", vars)
	}
	merged := mergeEnv([]string{"A=0", "C=9"}, vars)
	if merged[len(merged)-2] != "A=3" || merged[len(merged)-1] != "B=2" {
		t.Fatalf("unexpected merge: %v", merged)
	}
	if strings.Contains(describeEnv(vars), "3") && strings.Contains(describeEnv(vars), "=") {
		t.Fatalf("summary must not print values: %s", describeEnv(vars))
	}
}
