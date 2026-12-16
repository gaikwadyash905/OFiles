package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestGitChangesPickerListsRepoAndJumpsFromNestedDirectory(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	runGitTestCommand(t, root, "add", "-A")
	runGitTestCommand(t, root, "-c", "user.name=OFiles Test", "-c", "user.email=ofiles@example.invalid", "commit", "-qm", "baseline")

	changedPath := filepath.Join(root, "changes.txt")
	if err := os.WriteFile(changedPath, []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "nested", "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := filepath.Join(root, "subdir")
	app.state.Cwd = start
	app.state.Files = []models.FileInfo{{Name: "here.txt"}}
	app.state.AllFiles = app.state.Files

	_, cmd := app.runCommand(":gfiles")
	if cmd == nil {
		t.Fatal("gfiles did not start")
	}
	message, ok := cmd().(GitChangesMsg)
	if !ok || message.Err != nil {
		t.Fatalf("git changes result: %#v", message)
	}
	app.Update(message)
	if app.state.Mode != models.ModeGitChanges || app.state.GitRepoRoot != root {
		t.Fatalf("picker did not open for repo: mode=%v root=%q", app.state.Mode, app.state.GitRepoRoot)
	}
	if len(app.state.GitChanges) != 2 || app.state.GitChanges[0].Path != "changes.txt" || app.state.GitChanges[1].Path != "nested/new.txt" {
		t.Fatalf("repository-wide changed files = %#v", app.state.GitChanges)
	}

	_, jump := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if jump == nil {
		t.Fatal("Enter did not start navigation to the selected change")
	}
	jumpResult := jump()
	loaded, ok := jumpResult.(directoryLoadedMsg)
	if !ok {
		t.Fatalf("jump result = %T", jumpResult)
	}
	app.Update(loaded)
	if app.state.Cwd != root || app.state.Mode != models.ModeNormal || len(app.state.Files) == 0 || app.state.Files[app.state.Cursor].Name != "changes.txt" {
		t.Fatalf("jump did not select changed file: cwd=%q mode=%v cursor=%d files=%#v", app.state.Cwd, app.state.Mode, app.state.Cursor, app.state.Files)
	}

}

func TestGitChangesPickerOpensContainingDirectoryForDeletedPath(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	deletedPath := filepath.Join(root, "gone.txt")
	if err := os.WriteFile(deletedPath, []byte("baseline\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCommand(t, root, "add", "-A")
	runGitTestCommand(t, root, "-c", "user.name=OFiles Test", "-c", "user.email=ofiles@example.invalid", "commit", "-qm", "baseline")
	if err := os.Remove(deletedPath); err != nil {
		t.Fatal(err)
	}
	app.state.Cwd = root
	_, cmd := app.runCommand(":gfiles")
	if cmd == nil {
		t.Fatal("gfiles did not start")
	}
	message, ok := cmd().(GitChangesMsg)
	if !ok || message.Err != nil {
		t.Fatalf("git changes result: %#v", message)
	}
	app.Update(message)
	if len(app.state.GitChanges) != 1 || app.state.GitChanges[0].Path != "gone.txt" || !strings.Contains(app.state.GitChanges[0].Status, "D") {
		t.Fatalf("deleted Git change not listed: %#v", app.state.GitChanges)
	}
	_, jump := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if jump == nil {
		t.Fatal("deleted Git path did not open its containing directory")
	}
	result := jump()
	loaded, ok := result.(directoryLoadedMsg)
	if !ok {
		t.Fatalf("deleted-path jump result = %T", result)
	}
	app.Update(loaded)
	if app.state.Cwd != root || app.state.Mode != models.ModeNormal || app.state.Message != "Showing directory for deleted Git path…" {
		t.Fatalf("deleted-path jump did not leave a useful directory view: cwd=%q mode=%v message=%q", app.state.Cwd, app.state.Mode, app.state.Message)
	}
}

func TestGitChangesPickerIgnoresStaleResult(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Message = "current view"
	_, cmd := app.Update(GitChangesMsg{Cwd: "/different", RepoRoot: "/different", Changes: []models.GitChange{{Path: "file"}}})
	if cmd != nil || app.state.Mode != models.ModeNormal || app.state.Message != "current view" {
		t.Fatal("stale Git changes result changed the current view")
	}
}
