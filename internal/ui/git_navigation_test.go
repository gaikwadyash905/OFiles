package ui

import (
	"os/exec"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestGitRootNavigationRunsLookupAsynchronously(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	app, root := createTestApp(t)
	init := exec.Command("git", "init", "-q")
	init.Dir = root
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	nested := filepath.Join(root, "subdir")
	_, navigationCmd := app.changeDirTo(nested)
	applyNavigationCmd(app, navigationCmd)

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})
	if cmd == nil || app.state.Message != "Finding Git root…" {
		t.Fatal("Git root lookup did not start in the background")
	}
	_, loadCmd := app.Update(cmd())
	applyNavigationCmd(app, loadCmd)
	if app.state.Cwd != root {
		t.Fatalf("Git root navigation landed at %q, want %q", app.state.Cwd, root)
	}
}

func TestGitRootLookupIgnoresResultAfterNavigation(t *testing.T) {
	app, root := createTestApp(t)
	app.state.Cwd = filepath.Join(root, "subdir")
	app.state.Message = "current message"
	app.Update(GitRootLookupMsg{Cwd: root, Root: root})
	if app.state.Cwd != filepath.Join(root, "subdir") || app.state.Message != "current message" {
		t.Fatal("stale Git root result changed the current view")
	}
}
