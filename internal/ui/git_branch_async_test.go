package ui

import (
	"os/exec"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func initTestGitRepo(t *testing.T, root string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	cmd := exec.Command("git", "init", "-q", "-b", "main")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
}

func TestGitBranchListingRunsAsynchronously(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	_, cmd := app.runCommand(":gbr")
	if cmd == nil || app.state.Message != "Loading Git branches…" {
		t.Fatal("branch listing did not start in the background")
	}
	message, ok := cmd().(GitBranchesMsg)
	if !ok || message.Err != nil || message.Cwd != root {
		t.Fatalf("branch listing result: %#v", message)
	}
	app.Update(message)
	if app.state.Message == "Loading Git branches…" {
		t.Fatal("branch listing result was not applied")
	}
}

func TestCleanGitBranchCreationRunsAsynchronously(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	app.state.IsGitRepo = true
	_, cmd := app.runCommand(":gcb feature")
	if cmd == nil || app.state.Message != "Creating branch feature…" {
		t.Fatalf("branch creation did not start in the background: cmd=%v message=%q", cmd != nil, app.state.Message)
	}
	currentBranch := func() string {
		t.Helper()
		check := exec.Command("git", "branch", "--show-current")
		check.Dir = root
		out, err := check.Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if got := currentBranch(); got != "main\n" {
		t.Fatalf("branch creation happened on the key path: current branch %q", got)
	}
	message, ok := cmd().(GitBranchChangedMsg)
	if !ok || message.Err != nil {
		t.Fatalf("branch creation result: %#v", message)
	}
	_, refreshCmd := app.Update(message)
	if refreshCmd != nil {
		app.Update(refreshCmd())
	}
	if got := currentBranch(); got != "feature\n" {
		t.Fatalf("branch creation did not finish: current branch %q", got)
	}
}

func TestGitBranchResultDoesNotReloadDifferentDirectory(t *testing.T) {
	app, root := createTestApp(t)
	app.state.Cwd = filepath.Join(root, "subdir")
	app.state.Message = "current view"
	_, cmd := app.Update(GitBranchChangedMsg{Cwd: root, Action: "Created branch feature"})
	if cmd != nil || app.state.Message != "Created branch feature" {
		t.Fatal("branch result reloaded or obscured the current view")
	}
	_, cmd = app.Update(GitBranchesMsg{Cwd: root, Branches: []string{"main"}})
	if cmd != nil || app.state.Message != "Created branch feature" {
		t.Fatal("stale branch listing changed the current view")
	}
}

func TestDirtyGitBranchCreationKeepsTypedConfirmation(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	app.state.IsGitRepo = true
	app.state.GitStatus = map[string]string{"file.txt": " M"}
	_, cmd := app.runCommand(":gcb feature")
	if cmd != nil || app.state.ConfirmRequired != "yes" {
		t.Fatal("dirty branch change did not request confirmation")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("yes")})
	if app.state.ConfirmAction == "" {
		t.Fatal("typing confirmation ran the branch change before Enter")
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("confirmed branch change did not start")
	}
	if result, ok := cmd().(GitBranchChangedMsg); ok {
		if result.Err != nil {
			t.Fatalf("branch change failed: %v (cwd %q)", result.Err, result.Cwd)
		}
		return
	}
	t.Fatal("confirmed branch worker did not return a result")
}
