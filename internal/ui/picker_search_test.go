package ui

import (
	"reflect"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestSecondaryPickersUseSmartCaseFuzzyFiltering(t *testing.T) {
	items := []string{"Docs/README.md", "docs/readme.md", "docs/other.md"}
	if got, want := filterList(items, "readme"), items[:2]; !reflect.DeepEqual(got, want) {
		t.Fatalf("case-insensitive fuzzy results = %v, want %v", got, want)
	}
	if got, want := filterList(items, "README"), items[:1]; !reflect.DeepEqual(got, want) {
		t.Fatalf("case-sensitive fuzzy results = %v, want %v", got, want)
	}

	store := NewMacroStore()
	store.Macros["build-test"] = &Macro{Name: "build-test"}
	store.Macros["release"] = &Macro{Name: "release"}
	store.Macros["build-app"] = &Macro{Name: "build-app"}
	app, _ := createTestApp(t)
	app.macroStore = store
	app.state.Mode = models.ModeMacroPlay
	app.state.MacroPlayCursor = 2
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("bldapp")})
	if !reflect.DeepEqual(app.state.MacroPlayResults, []string{"build-app"}) || app.state.MacroPlayCursor != 0 {
		t.Fatalf("macro fuzzy results=%v cursor=%d", app.state.MacroPlayResults, app.state.MacroPlayCursor)
	}
}

func TestMacroListOrderingIsStable(t *testing.T) {
	store := NewMacroStore()
	store.Macros["zeta"] = &Macro{Name: "zeta"}
	store.Macros["alpha"] = &Macro{Name: "alpha"}
	macros := store.ListMacros()
	if len(macros) != 2 || macros[0].Name != "alpha" || macros[1].Name != "zeta" {
		t.Fatalf("macro order = %+v, want alpha then zeta", macros)
	}
}
