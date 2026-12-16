package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestGitConflictJumpNavigatesToNestedConflict(t *testing.T) {
	app, root := createTestApp(t)
	conflictDir := filepath.Join(root, "nested", "deeper")
	if err := os.MkdirAll(conflictDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conflictDir, "conflict.go"), []byte("<<<<<<< ours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Mode = models.ModeGitConflict
	app.state.GitConflicts = []string{"nested/deeper/conflict.go"}

	cmd := app.jumpToConflict(0)
	if cmd == nil || !app.state.LoadingDirectory {
		t.Fatal("nested conflict jump did not start directory navigation")
	}
	_, followUp := app.Update(cmd())
	if app.state.Cwd != conflictDir {
		t.Fatalf("conflict navigation landed at %q, want %q", app.state.Cwd, conflictDir)
	}
	if app.state.Mode != models.ModeNormal {
		t.Fatalf("conflict navigation left mode %q active", app.state.Mode)
	}
	if len(app.state.Files) != 1 || app.state.Files[app.state.Cursor].Name != "conflict.go" {
		t.Fatalf("selected conflict after navigation = %+v cursor=%d", app.state.Files, app.state.Cursor)
	}
	if followUp == nil {
		t.Fatal("conflict navigation did not request preview refresh")
	}
}

func TestGitConflictJumpRejectsEscapingPath(t *testing.T) {
	app, root := createTestApp(t)
	app.state.Mode = models.ModeGitConflict
	app.state.GitConflicts = []string{"../outside.txt"}

	if cmd := app.jumpToConflict(0); cmd != nil {
		t.Fatal("escaping conflict path started navigation")
	}
	if app.state.Cwd != root || app.state.Message != "Cannot open conflict: path escapes the current directory" {
		t.Fatalf("invalid conflict path changed state: cwd=%q message=%q", app.state.Cwd, app.state.Message)
	}
}
