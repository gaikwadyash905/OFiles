package ui

import (
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestSearchAcceptsNavigationLettersAndPastedUnicode(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.Mode = models.ModeSearch
	app.state.Search = "/"
	for _, input := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("h")},
		{Type: tea.KeyRunes, Runes: []rune("j")},
		{Type: tea.KeyRunes, Runes: []rune("k")},
		{Type: tea.KeyRunes, Runes: []rune("l")},
		{Type: tea.KeyRunes, Runes: []rune("日本語"), Paste: true},
	} {
		app.Update(input)
	}
	if app.state.Search != "/hjkl日本語" || app.state.Cwd != dir || app.state.Mode != models.ModeSearch {
		t.Fatalf("search was intercepted: %+v", app.state)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if app.state.Search != "/hjkl日本" || !utf8.ValidString(app.state.Search) {
		t.Fatalf("invalid backspace: %q", app.state.Search)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.state.Mode != models.ModeNormal || app.state.Search != "/hjkl日本" {
		t.Fatal("enter should retain the filter")
	}
}

func TestUnicodeTextEditing(t *testing.T) {
	for _, mode := range []models.Mode{models.ModeCommand, models.ModeNewItem, models.ModeRename} {
		t.Run(string(rune('A'+mode)), func(t *testing.T) {
			app, _ := createTestApp(t)
			app.state.Mode = mode
			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("café文"), Paste: true})
			app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
			var got string
			switch mode {
			case models.ModeCommand:
				got = app.state.Command
			case models.ModeNewItem:
				got = app.state.NewItemInput
			case models.ModeRename:
				got = app.state.RenameInput
			}
			if got != "café" {
				t.Fatalf("text = %q, want café", got)
			}
		})
	}
}

func TestCommandAndSearchInputsPreserveSpaces(t *testing.T) {
	app, _ := createTestApp(t)
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("rename")},
		{Type: tea.KeySpace, Runes: []rune(" ")},
		{Type: tea.KeyRunes, Runes: []rune(`"old`)},
		{Type: tea.KeySpace, Runes: []rune(" ")},
		{Type: tea.KeyRunes, Runes: []rune(`name.txt"`)},
		{Type: tea.KeySpace, Runes: []rune(" ")},
		{Type: tea.KeyRunes, Runes: []rune(`"new`)},
		{Type: tea.KeySpace, Runes: []rune(" ")},
		{Type: tea.KeyRunes, Runes: []rune(`name.txt"`)},
	} {
		app.Update(key)
	}
	args, err := parseCommandArgs(app.state.Command[1:])
	if err != nil || len(args) != 3 || args[1] != "old name.txt" || args[2] != "new name.txt" {
		t.Fatalf("command input = %q, parsed args=%#v err=%v", app.state.Command, args, err)
	}

	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("draft")})
	app.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("file")})
	if want := "/draft file"; app.state.Search != want {
		t.Fatalf("search input = %q, want %q", app.state.Search, want)
	}
}

func TestFuzzySelectionUsesVisibleIndex(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Search = "/alpha"
	app.applySearch()
	app.state.Mode = models.ModeFZF
	app.state.FzfResults = []string{"beta.txt"}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("finder jump did not start")
	}
	app.Update(cmd())
	if app.state.Search != "" || app.state.Files[app.state.Cursor].Name != "beta.txt" {
		t.Fatalf("selected wrong file: %+v", app.captureHistory())
	}
}

func TestFailedRenameKeepsEditorOpen(t *testing.T) {
	app, _ := createTestApp(t)
	for i, file := range app.state.Files {
		if file.Name == "alpha.txt" {
			app.state.Cursor = i
		}
	}
	app.state.Mode = models.ModeRename
	app.state.RenameInput = "beta.txt"
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("rename did not start in the background")
	}
	app.Update(cmd())
	if app.state.Mode != models.ModeRename || app.state.RenameInput != "beta.txt" || app.state.Message == "" || app.state.PendingSelect != "" {
		t.Fatal("failed rename discarded editor state")
	}
}

func TestEscapeClearsRetainedFilterBeforePreview(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.ShowPreview = true
	app.state.Search = "/absent"
	app.applySearch()
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.state.Search != "" || len(app.state.Files) == 0 || !app.state.ShowPreview {
		t.Fatal("escape did not clear filter while retaining preview")
	}
}
