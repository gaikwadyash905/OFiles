package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func completeFileMutation(t *testing.T, app *App, cmd tea.Cmd, wantAction string) {
	t.Helper()
	if cmd == nil {
		t.Fatal("mutation did not return a worker command")
	}
	message, ok := cmd().(fileMutationMsg)
	if !ok || message.Action != wantAction {
		t.Fatalf("mutation message = %#v", message)
	}
	_, refreshCmd := app.Update(message)
	if refreshCmd != nil {
		app.Update(refreshCmd())
	}
}

func TestFileMutatingCommandsRunOutsideCommandHandler(t *testing.T) {
	t.Run("documented grouped create paths", func(t *testing.T) {
		app, dir := createTestApp(t)
		base := filepath.Join(dir, "base")
		if err := os.Mkdir(base, 0o700); err != nil {
			t.Fatal(err)
		}
		_, cmd := app.runCommand(":N base/ {file1,dir1/,file2}")
		completeFileMutation(t, app, cmd, "Created items")
		for _, path := range []string{"file1", "file2"} {
			if _, err := os.Stat(filepath.Join(base, path)); err != nil {
				t.Errorf("grouped create did not create %s: %v", path, err)
			}
		}
		if info, err := os.Stat(filepath.Join(base, "dir1")); err != nil || !info.IsDir() {
			t.Errorf("grouped create did not create dir1: info=%v err=%v", info, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "base", " file1")); !os.IsNotExist(err) {
			t.Errorf("group separator leaked into created filename, stat error=%v", err)
		}
	})

	t.Run("new item modal", func(t *testing.T) {
		app, dir := createTestApp(t)
		app.state.Mode = models.ModeNewItem
		app.state.NewItemInput = "nested/"
		_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if _, err := os.Stat(filepath.Join(dir, "nested")); !os.IsNotExist(err) {
			t.Fatal("new item modal wrote to disk before its worker ran")
		}
		completeFileMutation(t, app, cmd, "Created items")
		if info, err := os.Stat(filepath.Join(dir, "nested")); err != nil || !info.IsDir() {
			t.Fatalf("new item modal did not create directory: info=%v err=%v", info, err)
		}
	})

	t.Run("touch", func(t *testing.T) {
		app, dir := createTestApp(t)
		_, cmd := app.runCommand(":touch nested/new.txt")
		if _, err := os.Stat(filepath.Join(dir, "nested", "new.txt")); !os.IsNotExist(err) {
			t.Fatal("touch performed filesystem work before its worker command ran")
		}
		completeFileMutation(t, app, cmd, "Created files")
		if _, err := os.Stat(filepath.Join(dir, "nested", "new.txt")); err != nil {
			t.Fatalf("touch did not create file: %v", err)
		}
		if len(app.undoHistory) != 1 {
			t.Fatalf("new touch undo history = %#v", app.undoHistory)
		}
	})

	t.Run("mkdir", func(t *testing.T) {
		app, dir := createTestApp(t)
		_, cmd := app.runCommand(":mkdir nested/child")
		if _, err := os.Stat(filepath.Join(dir, "nested")); !os.IsNotExist(err) {
			t.Fatal("mkdir performed filesystem work before its worker command ran")
		}
		completeFileMutation(t, app, cmd, "Created directories")
		if info, err := os.Stat(filepath.Join(dir, "nested", "child")); err != nil || !info.IsDir() {
			t.Fatalf("mkdir did not create directory: info=%v err=%v", info, err)
		}
		if len(app.undoHistory) != 1 {
			t.Fatalf("mkdir undo history = %#v", app.undoHistory)
		}
	})

	t.Run("rename", func(t *testing.T) {
		app, dir := createTestApp(t)
		oldPath := filepath.Join(dir, "alpha.txt")
		newPath := filepath.Join(dir, "renamed.txt")
		app.state.Favourites = []string{oldPath}
		_, cmd := app.runCommand(":rename alpha.txt renamed.txt")
		if _, err := os.Stat(oldPath); err != nil {
			t.Fatalf("rename ran before its worker command: %v", err)
		}
		completeFileMutation(t, app, cmd, "Renamed")
		if _, err := os.Stat(newPath); err != nil {
			t.Fatalf("rename did not create destination: %v", err)
		}
		if len(app.state.Favourites) != 1 || app.state.Favourites[0] != newPath {
			t.Fatalf("favourite after rename = %v", app.state.Favourites)
		}
	})
}

func TestTouchingExistingFileDoesNotCreateUndoRecord(t *testing.T) {
	app, dir := createTestApp(t)
	_, cmd := app.runCommand(":touch alpha.txt")
	if cmd == nil {
		t.Fatal("touch command did not start")
	}
	message, ok := cmd().(fileMutationMsg)
	if !ok || message.Err != nil {
		t.Fatalf("touch result = %#v", message)
	}
	if len(message.UndoRecords) != 0 {
		t.Fatalf("touching an existing file created undo history: %#v", message.UndoRecords)
	}
	if contents, err := os.ReadFile(filepath.Join(dir, "alpha.txt")); err != nil || string(contents) != "alpha content" {
		t.Fatalf("existing file contents changed: %q, %v", contents, err)
	}
}

func TestCreatedItemsCanBeUndoneAfterEdits(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	app, dir := createTestApp(t)
	newDir := filepath.Join(dir, "newtree")
	newFile := filepath.Join(newDir, "nested", "note.txt")
	_, cmd := app.runCommand(":N newtree/ newtree/nested/note.txt")
	completeFileMutation(t, app, cmd, "Created items")
	if len(app.undoHistory) != 1 || len(app.undoHistory[0].Moves) != 1 || app.undoHistory[0].Moves[0].Destination != newDir {
		t.Fatalf("creation undo history = %#v, want one root directory", app.undoHistory)
	}
	if err := os.WriteFile(newFile, []byte("keep my later edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	undoCmd := app.undoLastOperation()
	if undoCmd == nil {
		t.Fatal("undo did not start")
	}
	message, ok := undoCmd().(fileMutationMsg)
	if !ok || message.Err != nil {
		t.Fatalf("undo result = %#v", message)
	}
	app.Update(message)
	if _, err := os.Lstat(newDir); !os.IsNotExist(err) {
		t.Fatalf("created tree remains after undo: %v", err)
	}
	trashedFile := filepath.Join(dataHome, "Trash", "files", "newtree", "nested", "note.txt")
	if contents, err := os.ReadFile(trashedFile); err != nil || string(contents) != "keep my later edit" {
		t.Fatalf("edited tree was not preserved in Trash: contents=%q err=%v", contents, err)
	}
}

func TestCreateDirectoryRejectsExistingFileTarget(t *testing.T) {
	app, dir := createTestApp(t)
	_, cmd := app.runCommand(":N alpha.txt/")
	if cmd == nil {
		t.Fatal("create command did not start")
	}
	message, ok := cmd().(fileMutationMsg)
	if !ok || message.Err == nil {
		t.Fatalf("create result = %#v, want an existing-file error", message)
	}
	if len(message.UndoRecords) != 0 {
		t.Fatalf("failed create claimed undo paths: %#v", message.UndoRecords)
	}
	if contents, err := os.ReadFile(filepath.Join(dir, "alpha.txt")); err != nil || string(contents) != "alpha content" {
		t.Fatalf("existing file changed: contents=%q err=%v", contents, err)
	}
}

func TestPartialCreateReportsAndCanUndoSuccessfulPaths(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	app, dir := createTestApp(t)
	created := filepath.Join(dir, "first.txt")
	_, cmd := app.runCommand(":N first.txt alpha.txt")
	if cmd == nil {
		t.Fatal("create command did not start")
	}
	message, ok := cmd().(fileMutationMsg)
	if !ok || message.Err == nil || !message.PartialSuccess || len(message.UndoRecords) != 1 {
		t.Fatalf("partial create result = %#v", message)
	}
	app.Update(message)
	if !strings.Contains(app.state.Message, "some items created") || !strings.Contains(app.state.Message, "undo available") {
		t.Fatalf("partial create feedback = %q", app.state.Message)
	}
	undo := app.undoLastOperation()()
	undoResult, ok := undo.(fileMutationMsg)
	if !ok || undoResult.Err != nil {
		t.Fatalf("undo successful create item = %#v", undo)
	}
	app.Update(undoResult)
	if _, err := os.Lstat(created); !os.IsNotExist(err) {
		t.Fatalf("successful item remained after undo: %v", err)
	}
	if contents, err := os.ReadFile(filepath.Join(dir, "alpha.txt")); err != nil || string(contents) != "alpha content" {
		t.Fatalf("preexisting collision target changed: contents=%q err=%v", contents, err)
	}
}

func TestStaleFileMutationDoesNotReloadNewDirectory(t *testing.T) {
	app, root := createTestApp(t)
	app.state.Cwd = filepath.Join(root, "subdir")
	app.state.Message = "current view"
	_, cmd := app.Update(fileMutationMsg{Action: "Created files", Cwd: root})
	if cmd != nil || app.state.Message != "Created files" {
		t.Fatal("stale mutation result reloaded or damaged the current view")
	}
}

func TestRenameMovesStagedPathToNewName(t *testing.T) {
	app, dir := createTestApp(t)
	oldPath := filepath.Join(dir, "alpha.txt")
	newPath := filepath.Join(dir, "renamed.txt")
	app.state.Staged[oldPath] = true
	_, cmd := app.runCommand(":rename alpha.txt renamed.txt")
	if cmd == nil {
		t.Fatal("rename did not start")
	}
	result := cmd()
	message, ok := result.(fileMutationMsg)
	if !ok {
		t.Fatalf("rename result = %T", result)
	}
	app.Update(message)
	if app.state.Staged[oldPath] || !app.state.Staged[newPath] {
		t.Fatalf("staged paths after rename = %v", app.state.Staged)
	}
}

func TestDeleteMutationDropsStagedPathOnlyOnSuccess(t *testing.T) {
	app, dir := createTestApp(t)
	staged := filepath.Join(dir, "alpha.txt")
	app.state.Staged[staged] = true
	failed := fileMutationMsg{Cwd: dir, Err: os.ErrPermission, DropStaged: []string{staged}}
	app.Update(failed)
	if !app.state.Staged[staged] {
		t.Fatal("failed delete discarded staged path")
	}
	app.Update(fileMutationMsg{Cwd: dir, DropStaged: []string{staged}})
	if app.state.Staged[staged] {
		t.Fatal("successful delete left a stale staged path")
	}
}
