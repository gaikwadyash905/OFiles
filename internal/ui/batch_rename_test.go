package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestRegexRenameUsesStagedFilesAndRemapsFavourites(t *testing.T) {
	app, dir := createTestApp(t)
	first := filepath.Join(dir, "draft-one.txt")
	second := filepath.Join(dir, "draft-two.txt")
	for path, contents := range map[string]string{first: "one", second: "two"} {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		app.state.Staged[path] = true
	}
	app.state.Staged[filepath.Join(filepath.Dir(dir), "elsewhere.txt")] = true
	app.state.Favourites = []string{first}
	app.applySearch()

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	if app.state.Mode != models.ModeCommand {
		t.Fatalf("colon after staging entered mode %v, want command mode", app.state.Mode)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("rename-regex ^draft- note-"), Paste: true})
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.state.ConfirmAction == "" {
		t.Fatal("batch rename should request confirmation before changing names")
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("source changed before confirmation: %v", err)
	}
	if err := app.state.ConfirmDestructor(); err != nil {
		t.Fatal(err)
	}
	if app.confirmCmd == nil {
		t.Fatal("confirmation did not prepare the rename job")
	}
	msg, ok := app.confirmCmd().(fileMutationMsg)
	if !ok {
		t.Fatalf("rename job returned %T, want fileMutationMsg", app.confirmCmd())
	}
	app.clearConfirmation()
	app.Update(msg)
	if msg.Err != nil {
		t.Fatalf("batch rename failed: %v", msg.Err)
	}
	for name, want := range map[string]string{"note-one.txt": "one", "note-two.txt": "two"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Errorf("renamed file %s = %q, %v; want %q", name, got, err, want)
		}
	}
	if len(app.state.Staged) != 3 || !app.state.Staged[filepath.Join(dir, "note-one.txt")] || !app.state.Staged[filepath.Join(dir, "note-two.txt")] {
		t.Fatalf("staged paths after rename were not remapped: %#v", app.state.Staged)
	}
	if len(app.state.Favourites) != 1 || app.state.Favourites[0] != filepath.Join(dir, "note-one.txt") {
		t.Fatalf("favourite was not remapped: %#v", app.state.Favourites)
	}
}

func TestRegexRenameRequiresCurrentDirectoryStaging(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.Staged[filepath.Join(filepath.Dir(dir), "other.txt")] = true
	app.runCommand(":rename-regex old new")
	if app.state.ConfirmAction != "" || app.state.Message == "" {
		t.Fatal("rename-regex should require at least one staged file in the current directory")
	}
}
