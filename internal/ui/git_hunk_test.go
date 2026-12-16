package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func runGitTestCommand(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return string(output)
}

func runGitMutationCommand(t *testing.T, app *App, command string) error {
	t.Helper()
	_, cmd := app.runCommand(command)
	if cmd == nil {
		return fmt.Errorf("%s did not start a Git operation: %s", command, app.state.Message)
	}
	message := cmd()
	result, ok := message.(fileMutationMsg)
	if !ok {
		return fmt.Errorf("%s returned %T instead of a file mutation", command, message)
	}
	app.Update(result)
	return result.Err
}

func TestGitHunkActionsStayScopedAndNeverFallBackToWholeFile(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	app.state.Files = []models.FileInfo{{Name: "changes.txt"}}
	app.state.AllFiles = app.state.Files
	app.state.Cursor = 0
	path := filepath.Join(root, "changes.txt")
	var baseline strings.Builder
	for i := 0; i < 24; i++ {
		baseline.WriteString("line-")
		baseline.WriteString(string(rune('a' + i)))
		baseline.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(baseline.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, root, "add", "--", "changes.txt")
	runGitTestCommand(t, root, "-c", "user.name=OFiles Test", "-c", "user.email=ofiles@example.invalid", "commit", "-qm", "baseline")

	changed := strings.Replace(baseline.String(), "line-b\n", "first-change\n", 1)
	changed = strings.Replace(changed, "line-w\n", "last-change\n", 1)
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	preview := runGitTestCommand(t, root, "diff", "--", "changes.txt")
	if strings.Count(preview, "@@ ") < 2 {
		t.Fatalf("fixture did not produce multiple hunks:\n%s", preview)
	}
	if _, cmd := app.runCommand(":ghs 0"); cmd != nil || app.state.Message != "hunk number must be a positive integer" {
		t.Fatalf("invalid hunk index handling: cmd=%v message=%q", cmd != nil, app.state.Message)
	}

	if err := runGitMutationCommand(t, app, ":ghs 99"); err == nil {
		t.Fatal("out-of-range hunk number unexpectedly succeeded")
	}
	if got := runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt"); got != "" {
		t.Fatalf("out-of-range hunk changed the index:\n%s", got)
	}
	if err := runGitMutationCommand(t, app, ":ghs 2"); err != nil {
		t.Fatalf("stage second hunk: %v", err)
	}
	staged := runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt")
	unstaged := runGitTestCommand(t, root, "diff", "--", "changes.txt")
	if !strings.Contains(staged, "+last-change") || strings.Contains(staged, "+first-change") {
		t.Fatalf("staged diff is not limited to the selected second hunk:\n%s", staged)
	}
	if !strings.Contains(unstaged, "+first-change") || strings.Contains(unstaged, "+last-change") {
		t.Fatalf("unstaged diff did not retain the first hunk:\n%s", unstaged)
	}
	mixedPreview := gitDiffPreview(context.Background(), root, "changes.txt", "MM")
	mixedPlain := stripANSI(mixedPreview)
	if !strings.Contains(mixedPlain, "STAGED CHANGES") || !strings.Contains(mixedPlain, "+last-change") ||
		!strings.Contains(mixedPlain, "WORKTREE CHANGES") || !strings.Contains(mixedPlain, "+first-change") {
		t.Fatalf("mixed Git preview omitted one side of the changes:\n%s", mixedPreview)
	}

	// A mixed staged/unstaged file stages the next worktree hunk, not the stale
	// hunk still visible in the UI's previously rendered preview.
	if err := runGitMutationCommand(t, app, ":ghs"); err != nil {
		t.Fatalf("stage remaining worktree hunk: %v", err)
	}
	staged = runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt")
	if !strings.Contains(staged, "+first-change") || !strings.Contains(staged, "+last-change") {
		t.Fatalf("second hunk was not staged from the worktree diff:\n%s", staged)
	}
	if err := runGitMutationCommand(t, app, ":ghu 2"); err != nil {
		t.Fatalf("unstage second cached hunk: %v", err)
	}
	staged = runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt")
	unstaged = runGitTestCommand(t, root, "diff", "--", "changes.txt")
	if !strings.Contains(staged, "+first-change") || strings.Contains(staged, "+last-change") {
		t.Fatalf("unstage hunk did not use the cached diff:\n%s", staged)
	}
	if !strings.Contains(unstaged, "+last-change") {
		t.Fatalf("unstaged hunk was not restored to the worktree diff:\n%s", unstaged)
	}
	if err := runGitMutationCommand(t, app, ":ghu"); err != nil {
		t.Fatalf("unstage remaining cached hunk: %v", err)
	}
	if got := runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt"); got != "" {
		t.Fatalf("unstage hunk left an unexpected staged diff:\n%s", got)
	}

	// Whole-file staging remains intentionally broader than hunk staging.
	if err := runGitMutationCommand(t, app, ":ga"); err != nil {
		t.Fatalf("stage whole file: %v", err)
	}
	staged = runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt")
	if got := runGitTestCommand(t, root, "diff", "--", "changes.txt"); got != "" {
		t.Fatalf("whole-file stage left an unstaged diff:\n%s", got)
	}
	stagedPreview := gitDiffPreview(context.Background(), root, "changes.txt", "M ")
	stagedPlain := stripANSI(stagedPreview)
	if !strings.Contains(stagedPlain, "+first-change") || !strings.Contains(stagedPlain, "+last-change") || strings.Contains(stagedPlain, "WORKTREE CHANGES") {
		t.Fatalf("staged-only preview is incorrect:\n%s", stagedPreview)
	}
	if err := runGitMutationCommand(t, app, ":ghs"); err == nil {
		t.Fatal("stage-hunk succeeded without an unstaged diff")
	}
	if got := runGitTestCommand(t, root, "diff", "--cached", "--", "changes.txt"); got != staged {
		t.Fatalf("failed stage-hunk changed the index:\n%s", got)
	}
	if err := runGitMutationCommand(t, app, ":gu"); err != nil {
		t.Fatalf("unstage whole file: %v", err)
	}
	unstaged = runGitTestCommand(t, root, "diff", "--", "changes.txt")
	unstagedPreview := gitDiffPreview(context.Background(), root, "changes.txt", " M")
	unstagedPlain := stripANSI(unstagedPreview)
	if !strings.Contains(unstagedPlain, "+first-change") || !strings.Contains(unstagedPlain, "+last-change") || strings.Contains(unstagedPlain, "STAGED CHANGES") {
		t.Fatalf("worktree-only preview is incorrect:\n%s", unstagedPreview)
	}
	if err := runGitMutationCommand(t, app, ":ghu"); err == nil {
		t.Fatal("unstage-hunk succeeded without a cached diff")
	}
	if got := runGitTestCommand(t, root, "diff", "--", "changes.txt"); got != unstaged {
		t.Fatalf("failed unstage-hunk changed the worktree:\n%s", got)
	}
}

func TestGitHunkActionRejectsSelectedDirectory(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Files = []models.FileInfo{{Name: "nested", IsDir: true}}
	app.state.Cursor = 0

	if cmd := app.stageSelectedHunk(true, 1); cmd != nil {
		t.Fatal("hunk action on a directory started a Git operation")
	}
	if app.state.Message != "Git hunk actions require a file selection" {
		t.Fatalf("directory hunk feedback = %q", app.state.Message)
	}
}
