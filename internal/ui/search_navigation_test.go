package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestCreateKeyAndFilteredSearchNavigation(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Search = "/txt"
	app.applySearch()
	if len(app.state.Files) != 3 || app.state.Files[app.state.Cursor].Name != "alpha.txt" {
		t.Fatalf("unexpected filtered files: %v", app.state.Files)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("N")})
	if app.state.Mode != models.ModeNormal || app.state.Files[app.state.Cursor].Name != "gamma.txt" {
		t.Fatal("N did not wrap to the previous search result")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if app.state.Files[app.state.Cursor].Name != "alpha.txt" {
		t.Fatal("n did not wrap to the next search result")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if app.state.Files[app.state.Cursor].Name != "gamma.txt" {
		t.Fatal("count did not move across two results")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if app.state.Mode != models.ModeNewItem {
		t.Fatal("a did not open the create editor")
	}
}

func TestPreviousSearchDoesNotOpenCreateWhenNoResults(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Search = "/absent"
	app.applySearch()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("N")})
	if app.state.Mode != models.ModeNormal {
		t.Fatal("N opened create editor with an active empty search")
	}
	app.state.Search = ""
	app.applySearch()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("N")})
	if app.state.Mode != models.ModeNewItem {
		t.Fatal("N no longer opened create editor without a search")
	}
}

func TestSearchMovesToFirstMatchWhenSelectionFallsOut(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Height = 10
	app.Update([]models.FileInfo{{Name: "alpha.txt"}, {Name: "beta.txt"}, {Name: "gamma.txt"}})
	for i, file := range app.state.Files {
		if file.Name == "gamma.txt" {
			app.state.Cursor = i
		}
	}
	app.state.Offset = 2
	app.state.Search = "/alpha"
	app.applySearch()
	if len(app.state.Files) != 1 || app.state.Files[app.state.Cursor].Name != "alpha.txt" {
		t.Fatalf("search result selection = files %v cursor %d", app.state.Files, app.state.Cursor)
	}
	if app.state.Cursor != 0 || app.state.Offset != 0 {
		t.Fatalf("search did not return to first visible match: cursor=%d offset=%d", app.state.Cursor, app.state.Offset)
	}
}

func TestLiveSearchUsesSmartCase(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.AllFiles = []models.FileInfo{
		{Name: "README.md"},
		{Name: "readme.md"},
		{Name: "Readme.txt"},
	}
	app.state.Search = "/readme"
	app.applySearch()
	if len(app.state.Files) != 3 {
		t.Fatalf("lowercase search matched %v, want all case variants", app.state.Files)
	}
	app.state.Search = "/README"
	app.applySearch()
	if len(app.state.Files) != 1 || app.state.Files[0].Name != "README.md" {
		t.Fatalf("uppercase search matched %v, want only exact-case README.md", app.state.Files)
	}
}
