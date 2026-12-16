package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestRefreshPreservesSelectionAndFeedback(t *testing.T) {
	app, _ := createTestApp(t)
	for i, file := range app.state.Files {
		if file.Name == "beta.txt" {
			app.state.Cursor = i
		}
	}
	app.state.Message = "Job completed"
	files := append([]models.FileInfo{{Name: "aardvark.txt"}}, app.state.AllFiles...)
	app.Update(files)
	if app.state.Files[app.state.Cursor].Name != "beta.txt" {
		t.Fatal("refresh moved selection")
	}
	if app.state.Message != "Job completed" {
		t.Fatal("refresh erased feedback")
	}
}

func TestRefreshRejectsStaleResults(t *testing.T) {
	app, dir := createTestApp(t)
	first := app.reloadDir()
	second := app.reloadDir()
	old := first().(directoryLoadedMsg)
	old.Files = []models.FileInfo{{Name: "stale"}}
	app.Update(old)
	if len(app.state.Files) == 1 {
		t.Fatal("old request applied")
	}
	current := second().(directoryLoadedMsg)
	app.state.Cwd = dir + "/subdir"
	app.Update(current)
	if app.state.AllFiles[0].Name == "stale" {
		t.Fatal("stale files installed")
	}
	current.Files = []models.FileInfo{{Name: "wrong-directory"}}
	app.Update(current)
	for _, file := range app.state.AllFiles {
		if file.Name == "wrong-directory" {
			t.Fatal("other directory applied")
		}
	}
}

func TestRefreshKeyReloadsExternalChanges(t *testing.T) {
	app, dir := createTestApp(t)
	created := filepath.Join(dir, "created-by-tool.txt")
	if err := os.WriteFile(created, []byte("external"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil {
		t.Fatal("ctrl+r did not start a directory refresh")
	}
	_, _ = app.Update(cmd())
	for _, file := range app.state.Files {
		if file.Name == filepath.Base(created) {
			return
		}
	}
	t.Fatal("refreshed listing omitted externally created file")
}

func TestRefreshCommandReloadsCurrentDirectory(t *testing.T) {
	app, dir := createTestApp(t)
	created := filepath.Join(dir, "command-refresh.txt")
	if err := os.WriteFile(created, []byte("external"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.runCommand(":refresh")
	if cmd == nil {
		t.Fatal(":refresh did not start a directory refresh")
	}
	_, _ = app.Update(cmd())
	if !strings.Contains(app.state.Message, "Refreshing") {
		t.Fatal("refresh feedback disappeared before listing was applied")
	}
	for _, file := range app.state.Files {
		if file.Name == filepath.Base(created) {
			return
		}
	}
	t.Fatal(":refresh listing omitted externally created file")
}
