package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestStageKeyHintNamesSpacebarAndDeduplicatesAliases(t *testing.T) {
	if got := DefaultKeyHints().Stage; got != "space" {
		t.Fatalf("default stage hint = %q, want space", got)
	}
	for _, bindings := range [][]string{{" "}, {"space", " "}} {
		got := LoadKeyHints(config.KeymapConfig{Stage: bindings}).Stage
		if got != "space" {
			t.Errorf("stage hint for %q = %q, want space", bindings, got)
		}
	}
}

func TestEscapeClosesFirstRunHelpOverlay(t *testing.T) {
	app, _ := createTestApp(t)
	app.showKeyHelp = true
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.showKeyHelp {
		t.Fatal("Esc left the key help overlay open")
	}
	if got := app.View(); got == "" || strings.Contains(got, "Keyboard Help") {
		t.Fatalf("view after closing help is empty or still shows help: %q", got)
	}
}

func TestCommandAndSearchKeysDismissFirstRunHelpAndShowPrompt(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  rune
		mode models.Mode
		text string
	}{
		{name: "command", key: ':', mode: models.ModeCommand, text: "COMMAND"},
		{name: "search", key: '/', mode: models.ModeSearch, text: "SEARCH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			configPath := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(configPath, []byte(`{"first_run_done":false}`), 0o600); err != nil {
				t.Fatal(err)
			}
			app, err := newAppModel(dir, AppOptions{ConfigPath: configPath, UseConfig: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(app.Shutdown)
			if !app.showKeyHelp {
				t.Fatal("first-run setup did not open the keyboard guide")
			}
			app.state.Width, app.state.Height = 80, 24
			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{tc.key}})
			if app.showKeyHelp {
				t.Fatal("mode key left the first-run help overlay open")
			}
			if app.state.Mode != tc.mode || !strings.Contains(app.View(), tc.text) {
				t.Fatalf("mode key left input hidden: mode=%v view=%q", app.state.Mode, app.View())
			}
		})
	}
}

func TestRefreshBindingCanBeConfigured(t *testing.T) {
	if got := DefaultKeyHints().Refresh; got != "ctrl+r" {
		t.Fatalf("default refresh hint = %q, want ctrl+r", got)
	}
	keys := LoadKeyMap(config.KeymapConfig{Refresh: []string{"ctrl+shift+r"}})
	if !keys.Refresh.Enabled() || strings.Join(keys.Refresh.Keys(), ",") != "ctrl+shift+r" {
		t.Fatalf("configured refresh binding = %v", keys.Refresh.Keys())
	}
}

func TestToggleSizesBindingCanBeConfiguredAndUsed(t *testing.T) {
	keys := LoadKeyMap(config.KeymapConfig{ToggleSizes: []string{"f7"}})
	hints := LoadKeyHints(config.KeymapConfig{ToggleSizes: []string{"f7"}})
	if strings.Join(keys.ToggleSizes.Keys(), ",") != "f7" {
		t.Fatalf("configured size-column binding = %v", keys.ToggleSizes.Keys())
	}
	if hints.ToggleSizes != "f7" {
		t.Fatalf("configured size-column hint = %q", hints.ToggleSizes)
	}
	app, _ := createTestApp(t)
	app.keys = keys
	app.Update(tea.KeyMsg{Type: tea.KeyF7})
	if !app.state.ShowSizes {
		t.Fatal("configured toggle_sizes binding did not show the size column")
	}
}

func TestReloadConfigBindingDefaultsToF5AndCanBeCustomized(t *testing.T) {
	if got := DefaultKeyHints().ReloadConfig; got != "f5" {
		t.Fatalf("default config reload hint = %q, want f5", got)
	}
	keys := LoadKeyMap(config.KeymapConfig{ReloadConfig: []string{"ctrl+shift+r"}})
	if !keys.ReloadConfig.Enabled() || strings.Join(keys.ReloadConfig.Keys(), ",") != "ctrl+shift+r" {
		t.Fatalf("configured reload binding = %v", keys.ReloadConfig.Keys())
	}
}

func TestExplicitEmptyBindingDisablesDefault(t *testing.T) {
	keys := LoadKeyMap(config.KeymapConfig{Up: []string{}})
	if keys.Up.Enabled() {
		t.Fatalf("explicitly empty up binding retained keys %v", keys.Up.Keys())
	}
	if got := LoadKeyHints(config.KeymapConfig{Up: []string{}}).Up; got != "—" {
		t.Fatalf("disabled up binding hint = %q, want em dash", got)
	}
	if !DefaultKeyMap().Up.Enabled() {
		t.Fatal("omitted up binding did not retain its default")
	}
}

func TestPreviewScrollBindingsCanBeConfigured(t *testing.T) {
	keys := LoadKeyMap(config.KeymapConfig{PreviewDown: []string{"alt+j"}, PreviewUp: []string{"alt+k"}})
	hints := LoadKeyHints(config.KeymapConfig{PreviewDown: []string{"alt+j"}, PreviewUp: []string{"alt+k"}})
	if strings.Join(keys.PreviewDown.Keys(), ",") != "alt+j" || strings.Join(keys.PreviewUp.Keys(), ",") != "alt+k" {
		t.Fatalf("preview scroll bindings = down %v up %v", keys.PreviewDown.Keys(), keys.PreviewUp.Keys())
	}
	if hints.PreviewDown != "alt+j" || hints.PreviewUp != "alt+k" {
		t.Fatalf("preview scroll hints = down %q up %q", hints.PreviewDown, hints.PreviewUp)
	}
}

func TestUndoBindingCanBeConfigured(t *testing.T) {
	if got := DefaultKeyHints().Undo; got != "u" {
		t.Fatalf("default undo hint = %q, want u", got)
	}
	cfg := config.KeymapConfig{Undo: []string{"ctrl+z"}}
	keys, hints := LoadKeyMap(cfg), LoadKeyHints(cfg)
	if strings.Join(keys.Undo.Keys(), ",") != "ctrl+z" || hints.Undo != "ctrl+z" {
		t.Fatalf("configured undo binding=%v hint=%q", keys.Undo.Keys(), hints.Undo)
	}
}

func TestFuzzyFinderNavigationBindingsCanBeConfigured(t *testing.T) {
	defaults := DefaultKeyHints()
	if defaults.FinderUp != "ctrl+p" || defaults.FinderDown != "ctrl+n" {
		t.Fatalf("default fuzzy finder navigation hints = %q/%q, want ctrl+p/ctrl+n", defaults.FinderUp, defaults.FinderDown)
	}
	cfg := config.KeymapConfig{FinderUp: []string{"alt+k"}, FinderDown: []string{"alt+j"}}
	keys, hints := LoadKeyMap(cfg), LoadKeyHints(cfg)
	if strings.Join(keys.FinderUp.Keys(), ",") != "alt+k" || hints.FinderUp != "alt+k" {
		t.Fatalf("finder up binding=%v hint=%q", keys.FinderUp.Keys(), hints.FinderUp)
	}
	if strings.Join(keys.FinderDown.Keys(), ",") != "alt+j" || hints.FinderDown != "alt+j" {
		t.Fatalf("finder down binding=%v hint=%q", keys.FinderDown.Keys(), hints.FinderDown)
	}

	app, _ := createTestApp(t)
	app.keys = keys
	app.state.AllFiles = []models.FileInfo{{Name: "alpha.txt"}, {Name: "beta.txt"}}
	_, cmd := app.runCommand(":fzf")
	app.Update(cmd())
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}, Alt: true})
	if app.state.FzfCursor != 1 {
		t.Fatalf("configured fuzzy finder down key left cursor at %d, want 1", app.state.FzfCursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}, Alt: true})
	if app.state.FzfCursor != 0 {
		t.Fatalf("configured fuzzy finder up key left cursor at %d, want 0", app.state.FzfCursor)
	}
}
