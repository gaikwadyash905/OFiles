package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestRestoreCommandRestoresSelectedTrashEntry(t *testing.T) {
	home := t.TempDir()
	dataHome := filepath.Join(home, ".local", "share")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", dataHome)
	trashFiles := filepath.Join(dataHome, "Trash", "files")
	trashInfo := filepath.Join(dataHome, "Trash", "info")
	if err := os.MkdirAll(trashFiles, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(trashInfo, 0o700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(t.TempDir(), "restored.txt")
	trashed := filepath.Join(trashFiles, "restored.txt")
	if err := os.WriteFile(trashed, []byte("restore through command"), 0o600); err != nil {
		t.Fatal(err)
	}
	metadata := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=2026-10-01T00:00:00\n", original)
	if err := os.WriteFile(filepath.Join(trashInfo, "restored.txt.trashinfo"), []byte(metadata), 0o600); err != nil {
		t.Fatal(err)
	}

	app, _ := createTestApp(t)
	app.state.Cwd = trashFiles
	app.state.Files = []models.FileInfo{{Name: "restored.txt"}}
	app.state.Cursor = 0
	_, cmd := app.runCommand(":restore")
	if cmd == nil {
		t.Fatal(":restore did not start the restore operation")
	}
	msg, ok := cmd().(fileMutationMsg)
	if !ok {
		t.Fatalf(":restore returned %T, want fileMutationMsg", cmd())
	}
	app.Update(msg)
	if msg.Err != nil {
		t.Fatalf(":restore failed: %v", msg.Err)
	}
	if got, err := os.ReadFile(original); err != nil || string(got) != "restore through command" {
		t.Fatalf("restored file = %q, %v", got, err)
	}
}

func TestTrashCommandOpensAndInitializesUserTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	app, _ := createTestApp(t)
	_, cmd := app.runCommand(":trash")
	if cmd == nil {
		t.Fatal(":trash did not start directory navigation")
	}
	msg, ok := cmd().(directoryLoadedMsg)
	if !ok {
		t.Fatalf(":trash returned %T, want directoryLoadedMsg", cmd())
	}
	app.Update(msg)
	want := filepath.Join(home, "data", "Trash", "files")
	if app.state.Cwd != want || app.state.LoadingDirectory {
		t.Fatalf(":trash navigation state = cwd %q loading %v, want %q loaded", app.state.Cwd, app.state.LoadingDirectory, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Fatalf(":trash did not create its destination: %v", err)
	}
}

func TestTrashCommandOpensTrashForExplicitDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	volumePath := filepath.Join(t.TempDir(), "external drive")
	if err := os.Mkdir(volumePath, 0o700); err != nil {
		t.Fatal(err)
	}
	app, _ := createTestApp(t)
	app.state.Cwd = home
	_, cmd := app.runCommand(":trash " + strconv.Quote(volumePath))
	if cmd == nil {
		t.Fatalf(":trash with a directory did not start navigation: %s", app.state.Message)
	}
	msg, ok := cmd().(directoryLoadedMsg)
	if !ok {
		t.Fatalf(":trash with a directory returned %T, want directoryLoadedMsg", cmd())
	}
	app.Update(msg)
	want, err := fs.EnsureTrashForPath(volumePath)
	if err != nil {
		t.Fatal(err)
	}
	if app.state.Cwd != want || app.state.Mode != models.ModeNormal {
		t.Fatalf(":trash for %q opened %q in mode %v, want %q", volumePath, app.state.Cwd, app.state.Mode, want)
	}
}
