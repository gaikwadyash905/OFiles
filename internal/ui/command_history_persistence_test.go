package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestExecutingCommandWritesPersistentHistory(t *testing.T) {
	app, _ := createTestApp(t)
	path := filepath.Join(t.TempDir(), "command-history.json")
	lock, err := acquireUndoJournalLease(path)
	if err != nil {
		t.Fatal(err)
	}
	app.commandHistoryPath = path
	app.commandHistoryLock = lock
	t.Cleanup(app.Shutdown)

	app.startCommandMode(":unknown-command")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got, err := loadCommandHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{":unknown-command"}) {
		t.Fatalf("history after command execution = %#v", got)
	}

	app.startCommandMode(":unknown-command")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got, err = loadCommandHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{":unknown-command"}) {
		t.Fatalf("consecutive duplicate command history = %#v", got)
	}
}

func TestCommandHistoryLoadsAtStartup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(t.TempDir(), "command-history.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"commands":[":gs",":gco feature/ui"],"usage":{"gs":3,"gco":2}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(dir, AppOptions{CommandHistoryPath: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Shutdown)
	want := []string{":gs", ":gco feature/ui"}
	if !reflect.DeepEqual(app.state.CommandHistory, want) {
		t.Fatalf("startup command history = %#v, want %#v", app.state.CommandHistory, want)
	}
	if app.state.HistoryIndex != len(want) {
		t.Fatalf("startup history index = %d, want %d", app.state.HistoryIndex, len(want))
	}
	if app.state.CommandUsageHistory["gs"] != 3 || app.state.CommandUsageHistory["gco"] != 2 {
		t.Fatalf("startup command usage = %#v", app.state.CommandUsageHistory)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if len(app.state.PaletteResults) == 0 || app.state.PaletteResults[0] != "gs" {
		t.Fatalf("startup palette ranking = %v, want most-used gs first", app.state.PaletteResults[:min(3, len(app.state.PaletteResults))])
	}
}

func TestHistoryClearRemovesSavedAndSessionCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "command-history.json")
	lock, err := acquirePersistentFileLease(path, "command history")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{
		state: models.UIState{
			CommandHistory:      []string{":gs", ":history-clear"},
			CommandUsageHistory: map[string]int{"gs": 4},
		},
		commandHistoryPath: path,
		commandHistoryLock: lock,
	}
	t.Cleanup(app.Shutdown)

	if _, cmd := app.runCommand("history-clear"); cmd != nil {
		t.Fatal("history-clear unexpectedly returned asynchronous work")
	}
	if len(app.state.CommandHistory) != 0 || len(app.state.CommandUsageHistory) != 0 || app.state.HistoryIndex != 0 {
		t.Fatalf("history clear left session data: history=%v usage=%v index=%d", app.state.CommandHistory, app.state.CommandUsageHistory, app.state.HistoryIndex)
	}
	saved, err := loadSavedCommandHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Commands) != 0 || len(saved.Usage) != 0 {
		t.Fatalf("history clear left saved data: commands=%v usage=%v", saved.Commands, saved.Usage)
	}
}

func TestPaletteSelectionPersistsUsageCount(t *testing.T) {
	app, _ := createTestApp(t)
	path := filepath.Join(t.TempDir(), "command-history.json")
	lock, err := acquirePersistentFileLease(path, "command history")
	if err != nil {
		t.Fatal(err)
	}
	app.commandHistoryPath = path
	app.commandHistoryLock = lock
	app.state.Mode = models.ModeCommandPalette
	app.state.PaletteResults = []string{"gs"}
	t.Cleanup(app.Shutdown)

	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	saved, err := loadSavedCommandHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Usage["gs"] != 1 {
		t.Fatalf("persisted gs usage = %d, want 1", saved.Usage["gs"])
	}
}

func TestCommandHistoryPersistsPrivatelyAcrossInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "command-history.json")
	lock, err := acquireUndoJournalLease(path)
	if err != nil {
		t.Fatal(err)
	}
	first := &App{
		state: models.UIState{
			CommandHistory:      []string{":gs", ":gco feature/ui"},
			CommandUsageHistory: map[string]int{"gs": 3, "gco": 2},
		},
		commandHistoryPath: path,
		commandHistoryLock: lock,
	}
	first.persistCommandHistory()
	if strings.Contains(first.state.Message, "not saved") {
		t.Fatal(first.state.Message)
	}
	if err := unlockCheckpointFile(lock); err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	first.commandHistoryLock = nil

	saved, err := loadSavedCommandHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Commands, first.state.CommandHistory) {
		t.Fatalf("persisted history = %#v, want %#v", saved.Commands, first.state.CommandHistory)
	}
	if !reflect.DeepEqual(saved.Usage, first.state.CommandUsageHistory) {
		t.Fatalf("persisted command usage = %#v, want %#v", saved.Usage, first.state.CommandUsageHistory)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("history permissions = %04o, want 0600", info.Mode().Perm())
	}
}

func TestCommandHistoryRejectsUnsafeOrMalformedEntries(t *testing.T) {
	for _, command := range []string{"", "  ", ":cd one\ntwo", strings.Repeat("x", maxCommandHistoryEntryRunes+1)} {
		if validCommandHistoryEntry(command) {
			t.Errorf("accepted invalid command history entry %q", command)
		}
	}

	path := filepath.Join(t.TempDir(), "command-history.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"commands":[":ok",":bad\nentry"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCommandHistory(path); err == nil {
		t.Fatal("loaded command history containing a control character")
	}
}

func TestCommandHistoryRejectsSymlinkAndOversizedFiles(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular.json")
	if err := os.WriteFile(regular, []byte(`{"version":1,"commands":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(regular, link); err == nil {
		if _, err := loadCommandHistory(link); err == nil {
			t.Fatal("loaded command history through a symlink")
		}
	}

	oversized := filepath.Join(dir, "oversized.json")
	if err := os.WriteFile(oversized, []byte(strings.Repeat("x", maxCommandHistorySize+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCommandHistory(oversized); err == nil {
		t.Fatal("loaded oversized command history")
	}
}
