package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var binaryPath string

// TestMain builds the revar binary once for all integration tests.
func TestMain(m *testing.M) {
	// Find the module root (one level up from tests/)
	_, thisFile, _, _ := runtime.Caller(0)
	moduleRoot := filepath.Dir(filepath.Dir(thisFile))

	binary := filepath.Join(moduleRoot, "revar_test_bin")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	binaryPath = binary

	// Build the binary
	cmd := exec.Command("go", "build", "-o", binary, ".")
	cmd.Dir = moduleRoot
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		panic("failed to build revar binary: " + err.Error())
	}

	code := m.Run()
	os.Remove(binary)
	os.Exit(code)
}

// ── helpers ──────────────────────────────────────────────────────────────────

// copyFixture copies a fixture directory into a temporary directory and returns the temp path.
func copyFixture(t *testing.T, fixtureName string) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	fixtureRoot := filepath.Join(filepath.Dir(thisFile), "fixtures", fixtureName)

	tmp := t.TempDir()
	err := filepath.Walk(fixtureRoot, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(fixtureRoot, path)
		dst := filepath.Join(tmp, rel)
		if fi.IsDir() {
			return os.MkdirAll(dst, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, fi.Mode())
	})
	if err != nil {
		t.Fatalf("copyFixture: %v", err)
	}
	return tmp
}

// run executes revar in dir with the given arguments and returns stdout+stderr combined.
func run(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = dir
	// Provide "y\ny\n" to answer all confirmations
	cmd.Stdin = strings.NewReader("y\ny\ny\n")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := run(t, dir, args...)
	if err != nil {
		t.Fatalf("revar %v failed:\n%s\nerr: %v", args, out, err)
	}
	return out
}

func fileContains(t *testing.T, path, needle string) bool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return strings.Contains(string(data), needle)
}

// ── tests ─────────────────────────────────────────────────────────────────

func TestSimpleRename_SingleFile(t *testing.T) {
	dir := copyFixture(t, "go_project")
	simplePath := filepath.Join(dir, "simple.go")

	out := mustRun(t, dir, "user_id", "userId", "--path", simplePath, "--force", "--no-backup")
	if !strings.Contains(out, "userId") {
		t.Errorf("expected success message with 'userId', got:\n%s", out)
	}

	if !fileContains(t, simplePath, "userId") {
		t.Error("expected 'userId' to appear in file after rename")
	}
	if fileContains(t, simplePath, "user_id") {
		t.Error("expected 'user_id' to be gone from file after rename")
	}
}

func TestSimpleRename_WholeDirectory(t *testing.T) {
	dir := copyFixture(t, "python_project")

	out := mustRun(t, dir, "user_id", "userId", "--force", "--no-backup")
	if !strings.Contains(out, "Successfully renamed") {
		t.Errorf("expected 'Successfully renamed', got:\n%s", out)
	}

	// Check that simple.py was modified
	simplePath := filepath.Join(dir, "simple.py")
	if !fileContains(t, simplePath, "userId") {
		t.Error("expected 'userId' in simple.py after rename")
	}
}

func TestDryRun_NoChanges(t *testing.T) {
	dir := copyFixture(t, "go_project")
	simplePath := filepath.Join(dir, "simple.go")

	originalData, _ := os.ReadFile(simplePath)

	out := mustRun(t, dir, "user_id", "userId", "--path", simplePath, "--dry-run")
	if !strings.Contains(out, "dry run") {
		t.Errorf("expected 'dry run' in output, got:\n%s", out)
	}

	afterData, _ := os.ReadFile(simplePath)
	if string(originalData) != string(afterData) {
		t.Error("dry run should not modify files")
	}
}

func TestConflictDetection(t *testing.T) {
	dir := copyFixture(t, "go_project")
	conflictsPath := filepath.Join(dir, "conflicts.go")

	// Rename user_id → userId when userId already exists
	out, _ := run(t, dir, "user_id", "userId", "--path", conflictsPath, "--force", "--no-backup")
	if !strings.Contains(out, "Warning") && !strings.Contains(out, "already exists") {
		t.Errorf("expected conflict warning, got:\n%s", out)
	}
}

func TestWholeWord_NoPartialMatch(t *testing.T) {
	dir := t.TempDir()
	content := "getUserId and user_id are different\n"
	testFile := filepath.Join(dir, "test.go")
	os.WriteFile(testFile, []byte(content), 0644)

	// With whole-word (default), "user_id" should NOT match inside "getUserId"
	mustRun(t, dir, "user_id", "userId", "--path", testFile, "--force", "--no-backup")

	data, _ := os.ReadFile(testFile)
	result := string(data)
	if strings.Contains(result, "getUserId") && strings.Contains(result, "userId") {
		// getUserId unchanged, user_id → userId: correct
	} else {
		t.Errorf("whole word matching failed, got:\n%s", result)
	}
	if strings.Contains(result, "getuserId") {
		t.Error("partial match occurred — whole word matching not working")
	}
}

func TestCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	content := "User_ID user_id USER_ID\n"
	testFile := filepath.Join(dir, "test.txt")
	os.WriteFile(testFile, []byte(content), 0644)

	mustRun(t, dir, "user_id", "userId", "--path", testFile, "--force", "--no-backup",
		"--whole-word=false", "--case-sensitive=false")

	data, _ := os.ReadFile(testFile)
	result := string(data)
	if !strings.Contains(result, "userId userId userId") {
		t.Errorf("case-insensitive rename failed, got: %q", result)
	}
}

func TestBackupAndUndo(t *testing.T) {
	dir := copyFixture(t, "go_project")
	simplePath := filepath.Join(dir, "simple.go")
	originalData, _ := os.ReadFile(simplePath)

	// Apply rename with backup
	mustRun(t, dir, "user_id", "userId", "--path", simplePath, "--force")

	// Verify file was changed
	if !fileContains(t, simplePath, "userId") {
		t.Fatal("file was not modified after rename")
	}

	// Undo
	out := mustRun(t, dir, "--undo")
	if !strings.Contains(out, "Undone") && !strings.Contains(out, "Restored") {
		t.Errorf("expected undo confirmation, got:\n%s", out)
	}

	// Verify original content restored
	restoredData, _ := os.ReadFile(simplePath)
	if string(originalData) != string(restoredData) {
		t.Errorf("undo did not restore file to original content\nwant: %q\ngot:  %q",
			string(originalData), string(restoredData))
	}
}

func TestListHistory(t *testing.T) {
	dir := copyFixture(t, "go_project")
	simplePath := filepath.Join(dir, "simple.go")

	// Run a rename to create history
	mustRun(t, dir, "user_id", "userId", "--path", simplePath, "--force", "--no-backup")

	out := mustRun(t, dir, "--list-history")
	if !strings.Contains(out, "user_id") || !strings.Contains(out, "userId") {
		t.Errorf("expected history entry for 'user_id' → 'userId', got:\n%s", out)
	}
}

func TestNoMatchesFound(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.go")
	os.WriteFile(testFile, []byte("package main\nfunc main() {}\n"), 0644)

	out := mustRun(t, dir, "nonexistent_var", "newName", "--path", testFile)
	if !strings.Contains(out, "No matches") {
		t.Errorf("expected 'No matches found', got:\n%s", out)
	}
}

// ── Regression: issue #1 – trailing newline / CRLF preservation ─────────────

func TestTrailingNewline_Preserved(t *testing.T) {
	dir := t.TempDir()
	// File ends WITH a newline — it must still end with a newline after rename.
	content := "var user_id = 1\nfunc get() {}\n"
	testFile := filepath.Join(dir, "trail.go")
	os.WriteFile(testFile, []byte(content), 0644)

	mustRun(t, dir, "user_id", "userId", "--path", testFile, "--force", "--no-backup")

	data, _ := os.ReadFile(testFile)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Errorf("trailing newline was lost; file bytes: %q", string(data))
	}
	if !strings.Contains(string(data), "userId") {
		t.Error("expected 'userId' in file after rename")
	}
}

func TestNoTrailingNewline_NotAdded(t *testing.T) {
	dir := t.TempDir()
	// File does NOT end with a newline — none should be added after rename.
	content := "var user_id = 1"
	testFile := filepath.Join(dir, "notrail.go")
	os.WriteFile(testFile, []byte(content), 0644)

	mustRun(t, dir, "user_id", "userId", "--path", testFile, "--force", "--no-backup")

	data, _ := os.ReadFile(testFile)
	if len(data) > 0 && data[len(data)-1] == '\n' {
		t.Errorf("trailing newline was wrongly added; file bytes: %q", string(data))
	}
	if !strings.Contains(string(data), "userId") {
		t.Error("expected 'userId' in file after rename")
	}
}

func TestCRLF_Preserved(t *testing.T) {
	dir := t.TempDir()
	// File uses Windows CRLF line endings — they must survive the rename.
	content := "var user_id = 1\r\nfunc get() {}\r\n"
	testFile := filepath.Join(dir, "crlf.go")
	os.WriteFile(testFile, []byte(content), 0644)

	mustRun(t, dir, "user_id", "userId", "--path", testFile, "--force", "--no-backup")

	data, _ := os.ReadFile(testFile)
	result := string(data)
	if !strings.Contains(result, "\r\n") {
		t.Errorf("CRLF line endings were lost; file bytes: %q", result)
	}
	if !strings.Contains(result, "userId") {
		t.Error("expected 'userId' in file after rename")
	}
}
