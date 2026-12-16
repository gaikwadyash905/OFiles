package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSymlinkCommandPreservesTargetAndUndoMovesOnlyLinkToTrash(t *testing.T) {
	app, root := createTestApp(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))

	model, cmd := app.runCommand(`:ln "missing target/file.txt" "link with spaces"`)
	app = model.(*App)
	if cmd == nil {
		t.Fatalf("symlink command did not start: %s", app.state.Message)
	}
	result, ok := cmd().(fileMutationMsg)
	if ok && result.Err != nil && runtime.GOOS == "windows" {
		t.Skipf("symbolic links are unavailable in this Windows environment: %v", result.Err)
	}
	if !ok || result.Err != nil {
		t.Fatalf("symlink result = %#v", result)
	}
	app.Update(result)
	linkPath := filepath.Join(root, "link with spaces")
	if got, err := os.Readlink(linkPath); err != nil || got != "missing target/file.txt" {
		t.Fatalf("symlink target = %q, %v", got, err)
	}
	if len(app.undoHistory) != 1 || app.undoHistory[0].Action != "symbolic link" {
		t.Fatalf("symlink undo record = %#v", app.undoHistory)
	}

	model, undo := app.runCommand(":undo")
	app = model.(*App)
	if undo == nil {
		t.Fatal("undo did not start")
	}
	undoResult, ok := undo().(fileMutationMsg)
	if !ok || undoResult.Err != nil {
		t.Fatalf("undo result = %#v", undoResult)
	}
	app.Update(undoResult)
	if _, err := os.Lstat(linkPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("undo left link path behind: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "missing target", "file.txt")); err == nil {
		t.Fatalf("undo unexpectedly created or changed the link target: %q", got)
	}
	if len(app.undoHistory) != 0 {
		t.Fatalf("undo history still contains symlink: %#v", app.undoHistory)
	}
}

func TestSymlinkCommandDefaultsLinkNameToTargetBasename(t *testing.T) {
	app, root := createTestApp(t)
	model, cmd := app.runCommand(":ln ../shared/config.lua")
	app = model.(*App)
	if cmd == nil {
		t.Fatalf("symlink command did not start: %s", app.state.Message)
	}
	result, ok := cmd().(fileMutationMsg)
	if ok && result.Err != nil && runtime.GOOS == "windows" {
		t.Skipf("symbolic links are unavailable in this Windows environment: %v", result.Err)
	}
	if !ok || result.Err != nil {
		t.Fatalf("symlink result = %#v", result)
	}
	got, err := os.Readlink(filepath.Join(root, "config.lua"))
	if err != nil || got != "../shared/config.lua" {
		t.Fatalf("default symlink target = %q, %v", got, err)
	}
}
