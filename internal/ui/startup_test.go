package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestStartupSelectsRequestedFileAndHidesOthers(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "target.txt", ".hidden.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app, err := newAppModel(dir, AppOptions{InitialSelect: "target.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if app.state.Files[app.state.Cursor].Name != "target.txt" || app.state.Offset != app.state.Cursor {
		t.Fatalf("selected=%q cursor=%d offset=%d", app.state.Files[app.state.Cursor].Name, app.state.Cursor, app.state.Offset)
	}
	for _, file := range app.state.Files {
		if file.Name == ".hidden.txt" {
			t.Fatal("hidden file visible on ordinary startup")
		}
	}
	hidden, err := newAppModel(dir, AppOptions{InitialSelect: ".hidden.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !hidden.state.ShowHidden || hidden.state.Files[hidden.state.Cursor].Name != ".hidden.txt" {
		t.Fatalf("hidden startup selection: hidden=%v cursor=%d", hidden.state.ShowHidden, hidden.state.Cursor)
	}
}

func TestStartupWarnsAndUsesDefaultsForMalformedSectionConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keymap.json"), []byte(`{"back":[}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(dir, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(app.state.Message, "Settings could not be loaded; using defaults") {
		t.Fatalf("malformed section settings were not reported: %q", app.state.Message)
	}
}

func TestStartupAppliesLuaMillerLayoutRatios(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(filepath.Join(filepath.Dir(configPath), "init.lua"), []byte(`return {
  layout = { parent = 1, current = 7, preview = 2 },
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(dir, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	want := models.LayoutRatios{Parent: 1, Current: 7, Preview: 2}
	if app.state.LayoutRatios != want {
		t.Fatalf("startup layout ratios = %#v, want %#v", app.state.LayoutRatios, want)
	}
}

func TestLazyStartupLoadsDirectoryAndSelectsRequestedFile(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"alpha.txt", "target.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app, err := newAppModelWithListing(dir, AppOptions{
		InitialSelect:   "target.txt",
		UndoJournalPath: filepath.Join(t.TempDir(), "undo.json"),
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	if !app.state.LoadingDirectory || len(app.state.Files) != 0 {
		t.Fatalf("lazy startup state: loading=%v files=%v", app.state.LoadingDirectory, app.state.Files)
	}
	if !app.showKeyHelp {
		t.Fatal("first-run startup did not open key help")
	}
	initCmd := app.Init()
	if initCmd == nil {
		t.Fatal("lazy startup produced no initialization work")
	}
	initMsg := initCmd()
	batch, ok := initMsg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Init returned %T, want a batch of startup commands", initMsg)
	}
	for _, command := range batch {
		if message := command(); message != nil {
			app.Update(message)
		}
	}
	if app.state.LoadingDirectory || len(app.state.Files) != 2 {
		t.Fatalf("initial listing was not applied: loading=%v files=%v", app.state.LoadingDirectory, app.state.Files)
	}
	if app.state.Files[app.state.Cursor].Name != "target.txt" {
		t.Fatalf("initial selection = %q, want target.txt", app.state.Files[app.state.Cursor].Name)
	}
}

func TestStartupRejectsAFileAsTheWorkingDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewApp(file, AppOptions{UndoJournalPath: filepath.Join(t.TempDir(), "undo.json")}); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("NewApp(file) error = %v, want a not-directory error", err)
	}
}
