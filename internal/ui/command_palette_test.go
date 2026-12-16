package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/search"
)

func TestCommandPalettePrioritizesFileManagement(t *testing.T) {
	app, _ := createTestApp(t)
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	available := make(map[string]bool, len(app.state.PaletteResults))
	for _, name := range app.state.PaletteResults {
		available[name] = true
	}
	for _, name := range []string{"gs", "gfiles", "ln", "profile", "theme", "preview", "jump", "pin", "lazygit"} {
		if !available[name] {
			t.Errorf("command palette omitted %q", name)
		}
	}
	for _, name := range []string{"ga", "gu", "gbr", "gco", "gcb", "gconflicts", "workflow", "macro", "vs", "sp"} {
		if available[name] {
			t.Errorf("default palette still includes advanced or duplicate action %q", name)
		}
	}
	for _, name := range []string{"gco", "workflow"} {
		found := false
		for _, command := range app.commandPaletteCommands(name) {
			if command.Name == name {
				found = true
			}
		}
		if !found {
			t.Errorf("compatibility action %q is no longer searchable", name)
		}
	}
}

func TestGitCommandPaletteExplainsFileAndHunkScope(t *testing.T) {
	for _, name := range []string{"ga", "gu"} {
		description := strings.ToLower(CommandRegistry[name].Description)
		if !strings.Contains(description, "all changes") || strings.Contains(description, "hunk") {
			t.Errorf(":%s description does not clearly describe whole-file scope: %q", name, CommandRegistry[name].Description)
		}
	}
	for _, name := range []string{"ghs", "ghu"} {
		if !strings.Contains(strings.ToLower(CommandRegistry[name].Description), "hunk") {
			t.Errorf(":%s description does not describe hunk scope: %q", name, CommandRegistry[name].Description)
		}
	}
}

func TestPalettePresentsRequiredCommandArgumentsForEditing(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Mode = models.ModeCommandPalette
	app.state.PaletteResults = []string{"gco"}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || app.state.Mode != models.ModeCommand || app.state.Command != ":gco " {
		t.Fatalf("required command was not prepared for input: mode=%v command=%q cmd=%v", app.state.Mode, app.state.Command, cmd != nil)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("feature")})
	if app.state.Command != ":gco feature" {
		t.Fatalf("command input = %q", app.state.Command)
	}
}

func TestPaletteMarksDestructiveCommands(t *testing.T) {
	state := models.UIState{
		Width:          100,
		PaletteResults: []string{"pdel"},
	}
	view := renderCommandPaletteOverlay(state, DefaultKeyHints())
	if !strings.Contains(view, "⚠ Permanently delete") {
		t.Fatalf("permanent delete lacks a visible warning: %q", view)
	}
}

func TestCommandPaletteHighlightsDescriptionMatches(t *testing.T) {
	state := models.UIState{
		Width:          100,
		Height:         30,
		PaletteQuery:   "perdelete",
		PaletteResults: []string{"pdel"},
	}
	view := renderCommandPaletteOverlay(state, DefaultKeyHints())
	if !strings.Contains(view, "Permanently delete") {
		t.Fatalf("description match was not rendered: %q", view)
	}
	if len(search.FuzzyMatchPositions("Permanently delete", state.PaletteQuery)) == 0 {
		t.Fatal("test query no longer matches the description")
	}
}

func TestCommandPaletteShowsConfiguredShortcut(t *testing.T) {
	state := models.UIState{Width: 100, Height: 30}
	hints := LoadKeyHints(config.KeymapConfig{Palette: []string{"alt+p"}})
	view := renderCommandPaletteOverlay(state, hints)
	if !strings.Contains(view, "Command Palette (alt+p)") {
		t.Fatalf("palette title omitted configured shortcut: %q", view)
	}
	if strings.Contains(view, "ctrl+p") {
		t.Fatalf("palette title advertised default shortcut after remap: %q", view)
	}
	status := statusHintForState(models.UIState{}, hints)
	if !strings.Contains(status, "alt+p palette") || strings.Contains(status, "ctrl+p palette") {
		t.Fatalf("status line did not honor configured shortcut: %q", status)
	}
}

func TestCommandPaletteRanksNamesBeforeDescriptionsAndUsesUnicodeRunes(t *testing.T) {
	nameKey, descriptionKey, byteTrapKey := "palette-test-name", "palette-test-description", "palette-test-byte-trap"
	for key, command := range map[string]CommandMetadata{
		nameKey:        {Name: "m1-tool", Description: "A command with a ranked name"},
		descriptionKey: {Name: "description-only", Description: "m1 helper"},
		byteTrapKey:    {Name: "Ãx©", Description: "No matching command"},
	} {
		if _, exists := CommandRegistry[key]; exists {
			t.Fatalf("test key %q is already registered", key)
		}
		CommandRegistry[key] = command
	}
	t.Cleanup(func() {
		delete(CommandRegistry, nameKey)
		delete(CommandRegistry, descriptionKey)
		delete(CommandRegistry, byteTrapKey)
	})

	results := FuzzyMatchCommands("m1")
	if len(results) < 2 || results[0].Name != "m1-tool" {
		t.Fatalf("name matches were not ranked ahead of description matches: %+v", results[:min(2, len(results))])
	}
	if results[1].Name != "description-only" {
		t.Fatalf("description match order = %+v; want description-only after name match", results[:min(2, len(results))])
	}

	for _, result := range FuzzyMatchCommands("é") {
		if result.Name == "Ãx©" {
			t.Fatalf("byte subsequence produced a false Unicode match: %+v", result)
		}
	}
}

func TestCommandUsageSortPreservesFuzzyRelevanceOnTies(t *testing.T) {
	names := []string{"exact", "weaker"}
	SortCommandNamesByUsage(names, map[string]int{"weaker": 2, "exact": 2})
	if !reflect.DeepEqual(names, []string{"exact", "weaker"}) {
		t.Fatalf("equal usage changed relevance order: %v", names)
	}
	SortCommandNamesByUsage(names, map[string]int{"weaker": 3, "exact": 2})
	if !reflect.DeepEqual(names, []string{"weaker", "exact"}) {
		t.Fatalf("usage score did not promote frequently used command: %v", names)
	}
}

func TestCommandPaletteAliasesDoNotDuplicateCanonicalNames(t *testing.T) {
	primaryKey, aliasKey := "palette-test-primary", "palette-test-alias"
	CommandRegistry[primaryKey] = CommandMetadata{Name: "palette-shared"}
	CommandRegistry[aliasKey] = CommandMetadata{Name: "palette-owner", Aliases: []string{"palette-shared", "palette-extra", "palette-extra"}}
	t.Cleanup(func() {
		delete(CommandRegistry, primaryKey)
		delete(CommandRegistry, aliasKey)
	})

	first := GetAllCommands()
	second := GetAllCommands()
	if !reflect.DeepEqual(first, second) {
		t.Fatal("command palette order changed between reads")
	}
	counts := make(map[string]int)
	for _, command := range first {
		counts[command.Name]++
	}
	if counts["palette-shared"] != 1 || counts["palette-extra"] != 0 {
		t.Fatalf("default palette contains duplicate aliases: shared=%d extra=%d", counts["palette-shared"], counts["palette-extra"])
	}
}
