package fs

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestGitWorkflowBranchesStageDiffAndUnstage(t *testing.T) {
	root := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
		return string(output)
	}
	runGit("init", "-q")
	runGit("config", "user.name", "OFiles Test")
	runGit("config", "user.email", "ofiles@example.invalid")
	file := filepath.Join(root, "folder", "space name.txt")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "--", "folder/space name.txt")
	runGit("commit", "-qm", "initial")
	runGit("branch", "-M", "main")

	branches, err := ListGitBranches(root)
	if err != nil {
		t.Fatalf("list branches: %v", err)
	}
	if !containsString(branches, "main") {
		t.Fatalf("branch list %q does not include main", branches)
	}
	if err := CreateGitBranch(root, "feature/ofiles", ""); err != nil {
		t.Fatalf("create branch: %v", err)
	}
	if got := strings.TrimSpace(runGit("branch", "--show-current")); got != "feature/ofiles" {
		t.Fatalf("current branch after create = %q", got)
	}
	if err := SwitchGitBranch(root, "main"); err != nil {
		t.Fatalf("switch branch: %v", err)
	}

	if err := os.WriteFile(file, []byte("after\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StagePath(root, "folder/space name.txt"); err != nil {
		t.Fatalf("stage path containing spaces: %v", err)
	}
	snapshot := RefreshGitStatus(root)
	if got := snapshot.Status[path.Join("folder", "space name.txt")]; got != "M " {
		t.Fatalf("staged status = %q, want index modification", got)
	}
	diff, err := GetGitDiffContext(t.Context(), root, "folder/space name.txt", true)
	if err != nil {
		t.Fatalf("read staged diff: %v", err)
	}
	plainDiff := regexp.MustCompile("\\x1b\\[[0-9;]*m").ReplaceAllString(diff, "")
	if !strings.Contains(plainDiff, "+after") || !strings.Contains(plainDiff, "-before") {
		t.Fatalf("staged diff does not show the edit: %s", diff)
	}
	if err := UnstagePath(root, "folder/space name.txt"); err != nil {
		t.Fatalf("unstage path: %v", err)
	}
	snapshot = RefreshGitStatus(root)
	if got := snapshot.Status[path.Join("folder", "space name.txt")]; got != " M" {
		t.Fatalf("unstaged status = %q, want worktree modification", got)
	}
}

func TestGitPathCommandsRejectPathsOutsideWorktree(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := StagePath(root, outside); err == nil || !strings.Contains(err.Error(), "outside Git worktree") {
		t.Fatalf("StagePath outside worktree error = %v", err)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
