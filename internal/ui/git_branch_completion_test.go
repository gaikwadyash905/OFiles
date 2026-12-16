package ui

import (
	"os/exec"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestBranchCommandTabCompletionUsesGitBranchNames(t *testing.T) {
	_, root := createTestApp(t)
	initTestGitRepo(t, root)
	commit := exec.Command("git", "-c", "user.name=OFiles Test", "-c", "user.email=ofiles@example.invalid", "commit", "--allow-empty", "-qm", "initial")
	commit.Dir = root
	if output, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("create initial commit: %v: %s", err, output)
	}
	branch := exec.Command("git", "switch", "-q", "-c", "feature/fast-navigation")
	branch.Dir = root
	if output, err := branch.CombinedOutput(); err != nil {
		t.Fatalf("create feature branch: %v: %s", err, output)
	}

	completed := autocompleteCommandText(":gco feature/fast", root)
	if completed != ":gco feature/fast-navigation " {
		t.Fatalf("branch completion = %q", completed)
	}
}

func TestCommandCompletionIgnoresResultsFromPreviousDirectory(t *testing.T) {
	app, root := createTestApp(t)
	app.state.Mode = models.ModeCommand
	app.state.Command = ":cp a"
	cmd := app.autocompleteCommand()
	app.state.Cwd = root + "/subdir"
	app.Update(cmd())
	if app.state.Command != ":cp a" {
		t.Fatalf("stale completion changed current command to %q", app.state.Command)
	}
}
