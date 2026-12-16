package ui

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestReloadConfigAppliesLuaSettingsWithoutRestart(t *testing.T) {
	t.Setenv("SHELL", "")
	defer ApplyThemePack(config.ThemePackConfig{})
	defer ApplyIconPack(config.IconPackConfig{})
	defer ApplyBorderStyle("rounded")

	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	initPath := filepath.Join(configDir, "init.lua")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initial := `return { minimal_chrome = false, layout = { parent = 2, current = 5, preview = 3 }, command_aliases = { oldalias = "set hidden" } }`
	if err := os.WriteFile(initPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true, ShowIcons: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()

	updated := `return {
  minimal_chrome = true,
  border_style = "ascii",
  show_preview_text = false,
  layout = { parent = 1, current = 7, preview = 2 },
  keymap = { up = { "ctrl+k" }, toggle_sizes = { "f7" }, finder_up = { "alt+k" }, finder_down = { "alt+j" } },
  theme_pack = { purple = "#123456" },
  icon_pack = { exts = { test = "T" } },
  command_aliases = { hiddenfiles = "set hidden" },
  preview_providers = { { name = "live-test", extensions = { "txt" }, command = "echo lua-reloaded" } },
  openers = { { extensions = { "pdf" }, command = "pdf-viewer", args = { "{file}" } } },
}`
	if err := os.WriteFile(initPath, []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyF5})
	if cmd == nil {
		t.Fatal("F5 did not start loading config")
	}
	model, followup := app.Update(cmd())
	app = model.(*App)
	if followup == nil || app.state.Message != "Reloaded config" {
		t.Fatalf("reload result: message=%q followup=%v", app.state.Message, followup != nil)
	}
	if !app.state.MinimalChrome || app.state.ShowPreviewText || app.state.LayoutRatios.Parent != 1 || app.state.LayoutRatios.Current != 7 || app.state.LayoutRatios.Preview != 2 {
		t.Fatalf("Lua settings not applied: minimal=%t previewText=%t layout=%#v", app.state.MinimalChrome, app.state.ShowPreviewText, app.state.LayoutRatios)
	}
	if got := app.keys.Up.Keys(); len(got) != 1 || got[0] != "ctrl+k" || app.hints.Up != "ctrl+k" {
		t.Fatalf("keymap was not reloaded: keys=%v hint=%q", got, app.hints.Up)
	}
	if got := app.keys.ToggleSizes.Keys(); len(got) != 1 || got[0] != "f7" {
		t.Fatalf("toggle_sizes keymap was not reloaded: %v", got)
	}
	if got := app.keys.FinderUp.Keys(); len(got) != 1 || got[0] != "alt+k" {
		t.Fatalf("finder_up keymap was not reloaded: %v", got)
	}
	if got := app.keys.FinderDown.Keys(); len(got) != 1 || got[0] != "alt+j" {
		t.Fatalf("finder_down keymap was not reloaded: %v", got)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyF7})
	if !app.state.ShowSizes {
		t.Fatal("reloaded toggle_sizes binding did not enable the size column")
	}
	app.state.AllFiles = []models.FileInfo{{Name: "alpha.txt"}, {Name: "beta.txt"}}
	_, fzfCmd := app.runCommand(":fzf")
	if fzfCmd == nil {
		t.Fatal(":fzf did not start after Lua keymap reload")
	}
	app.Update(fzfCmd())
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}, Alt: true})
	if app.state.FzfCursor != 1 {
		t.Fatalf("reloaded finder_down binding left cursor at %d, want 1", app.state.FzfCursor)
	}
	if colorPurple != "#123456" || IconFor("example.test", false) != "T" {
		t.Fatalf("theme/icon pack not applied: purple=%q icon=%q", colorPurple, IconFor("example.test", false))
	}
	previewCmd := app.extensions.previewCmd(context.Background(), cwd, "alpha.txt", 99, false)
	if previewCmd == nil {
		t.Fatal("reloaded preview provider was not installed")
	}
	previewResult := previewCmd()
	preview, ok := previewResult.(PreviewDiffMsg)
	if !ok || strings.TrimSpace(preview.Diff) != "lua-reloaded" {
		t.Fatalf("reloaded preview provider result = %#v", previewResult)
	}
	openerPath := filepath.Join(cwd, "guide.PDF")
	opener, configured, err := app.externalOpenCommand(openerPath)
	if err != nil || !configured || !reflect.DeepEqual(opener.Args, []string{"pdf-viewer", openerPath}) {
		t.Fatalf("reloaded opener = %v configured=%v err=%v", opener, configured, err)
	}
	if !strings.Contains(activeBorder.Render("panel"), "+") {
		t.Fatal("border style was not applied by live config reload")
	}
	model, _ = app.runCommand(":hiddenfiles")
	if !model.(*App).state.ShowHidden {
		t.Fatal("command aliases were not applied by live config reload")
	}
}

func TestReloadConfigFailureKeepsActiveSettings(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	initPath := filepath.Join(configDir, "init.lua")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(initPath, []byte(`return { minimal_chrome = true, theme_pack = { purple = "#654321" }, keymap = { reload_config = { "f8" } } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	if !app.state.MinimalChrome {
		t.Fatal("initial Lua settings were not loaded")
	}
	if err := os.WriteFile(initPath, []byte(`return { minimal_chrome = false, keymap = { reload_config = { "f7" } }, not_a_setting = true }`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.runCommand(":reload-config")
	if cmd == nil {
		t.Fatal(":reload-config did not start loading config")
	}
	model, _ := app.Update(cmd())
	app = model.(*App)
	if !app.state.MinimalChrome || colorPurple != "#654321" || !strings.Contains(app.state.Message, "Could not reload config") {
		t.Fatalf("invalid reload changed active settings or hid error: minimal=%t purple=%q message=%q", app.state.MinimalChrome, colorPurple, app.state.Message)
	}
	if app.state.Mode != models.ModeShellOutput || !strings.Contains(app.state.ShellOutput, filepath.Base(initPath)) || !strings.Contains(app.state.ShellOutput, "not_a_setting") {
		t.Fatalf("reload error is not available in a scrollable report: %q", app.state.ShellOutput)
	}
	if got := app.keys.ReloadConfig.Keys(); len(got) != 1 || got[0] != "f8" {
		t.Fatalf("invalid reload changed the recovery keymap: reload_config=%v", got)
	}

	if err := os.WriteFile(initPath, []byte(`return { minimal_chrome = false, keymap = { reload_config = { "f7" } } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyF8})
	if cmd == nil {
		t.Fatal("previously active F8 recovery binding did not start reload")
	}
	model, _ = app.Update(cmd())
	app = model.(*App)
	if app.state.MinimalChrome {
		t.Fatal("corrected config did not apply through the retained recovery key")
	}
	if got := app.keys.ReloadConfig.Keys(); len(got) != 1 || got[0] != "f7" {
		t.Fatalf("corrected reload binding = %v, want [f7]", got)
	}
}

func TestReloadConfigJSONTypoKeepsActiveLuaSettings(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	initPath := filepath.Join(configDir, "init.lua")
	if err := os.WriteFile(configPath, []byte(`{"version":4,"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(initPath, []byte(`return { minimal_chrome = true, theme_pack = { purple = "#654321" } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	if err := os.WriteFile(configPath, []byte(`{"version":4,"first_run_done":true,"miniml_chrome":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyF5})
	if cmd == nil {
		t.Fatal("F5 did not start config reload")
	}
	model, _ := app.Update(cmd())
	app = model.(*App)
	if !app.state.MinimalChrome || colorPurple != "#654321" || !strings.Contains(app.state.Message, `unknown field "miniml_chrome"`) {
		t.Fatalf("invalid JSON changed active Lua settings or hid its error: minimal=%t purple=%q message=%q", app.state.MinimalChrome, colorPurple, app.state.Message)
	}
}

func TestReloadConfigUnavailableWhenConfigIsDisabled(t *testing.T) {
	app, _ := createTestApp(t)
	app.configWritable = false
	_, cmd := app.runCommand(":reload-config")
	if cmd != nil || app.state.Message != "Config loading is disabled" {
		t.Fatalf("disabled config reload: cmd=%v message=%q", cmd != nil, app.state.Message)
	}
}

func TestProfileCommandListsAndAppliesSessionProfileWithoutWritingConfig(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	defer ApplyBorderStyle("rounded")
	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	initPath := filepath.Join(configDir, "init.lua")
	profilesDir := filepath.Join(configDir, "profiles")
	if err := os.MkdirAll(profilesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initBody := `return { show_preview = false, minimal_chrome = false }`
	if err := os.WriteFile(initPath, []byte(initBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profilesDir, "compact.lua"), []byte(`return { minimal_chrome = true, border_style = "ascii", theme_pack = { purple = "#123456" } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	_, cmd := app.runCommand(":profile")
	if cmd != nil || app.state.Message != "Profiles: compact · :profile <name>" {
		t.Fatalf("profile listing: cmd=%v message=%q", cmd != nil, app.state.Message)
	}
	_, cmd = app.runCommand(":profile missing")
	if cmd == nil {
		t.Fatal("missing profile did not start validation")
	}
	model, _ := app.Update(cmd())
	app = model.(*App)
	if !strings.Contains(app.state.Message, `Could not load profile "missing"`) || app.state.MinimalChrome || app.state.ShowPreview {
		t.Fatalf("failed profile changed settings or hid its error: minimal=%v preview=%v message=%q", app.state.MinimalChrome, app.state.ShowPreview, app.state.Message)
	}
	_, cmd = app.runCommand(":profile compact")
	if cmd == nil {
		t.Fatal(":profile did not start asynchronous config loading")
	}
	model, followup := app.Update(cmd())
	app = model.(*App)
	if followup == nil || app.state.Message != `Applied profile "compact" for this session · set selected_profile in init.lua to keep it` {
		t.Fatalf("profile application: followup=%v message=%q", followup != nil, app.state.Message)
	}
	if !app.state.MinimalChrome || app.state.ShowPreview || !strings.Contains(activeBorder.Render("panel"), "+") || colorPurple != "#123456" {
		t.Fatalf("profile settings were not applied: minimal=%v preview=%v border=%q purple=%q", app.state.MinimalChrome, app.state.ShowPreview, activeBorder.Render("panel"), colorPurple)
	}
	if got, err := os.ReadFile(initPath); err != nil || string(got) != initBody {
		t.Fatalf(":profile rewrote user config: %q, %v", got, err)
	}
}

func TestThemeCommandListsAndChangesOnlyPaletteForSession(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	initPath := filepath.Join(configDir, "init.lua")
	themesDir := filepath.Join(configDir, "themes")
	if err := os.MkdirAll(themesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initBody := `return { show_preview = false, minimal_chrome = true, theme_pack = { purple = "#654321" } }`
	if err := os.WriteFile(initPath, []byte(initBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "tokyo-night.lua"), []byte(`return { background = "#101010", purple = "#123456" }`), 0o600); err != nil {
		t.Fatal(err)
	}
	latte, err := os.ReadFile(filepath.Join("..", "..", "config", "themes", "catppuccin-latte.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "catppuccin-latte.lua"), latte, 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	_, cmd := app.runCommand(":theme")
	if cmd != nil || app.state.Message != "Themes: catppuccin-latte, tokyo-night · :theme <name>" {
		t.Fatalf("theme listing: cmd=%v message=%q", cmd != nil, app.state.Message)
	}
	app.state.ShowHidden = true // Preserve session-only :set changes.
	app.state.SortMode = "size"
	_, cmd = app.runCommand(":theme missing")
	if cmd == nil {
		t.Fatal("missing theme did not start validation")
	}
	model, _ := app.Update(cmd())
	app = model.(*App)
	if !strings.Contains(app.state.Message, `Could not load theme "missing"`) || colorPurple != "#654321" {
		t.Fatalf("failed theme changed active colors or hid its error: purple=%q message=%q", colorPurple, app.state.Message)
	}
	_, cmd = app.runCommand(":theme tokyo-night")
	if cmd == nil {
		t.Fatal(":theme did not start asynchronous loading")
	}
	model, followup := app.Update(cmd())
	app = model.(*App)
	if followup != nil || app.state.Message != `Applied theme "tokyo-night" for this session · set theme_pack = require("themes.tokyo-night") in init.lua to keep it` {
		t.Fatalf("theme application: followup=%v message=%q", followup != nil, app.state.Message)
	}
	if colorPurple != "#123456" || !app.state.MinimalChrome || app.state.ShowPreview || !app.state.ShowHidden || app.state.SortMode != "size" {
		t.Fatalf("theme changed non-palette settings or missed color: purple=%q minimal=%v preview=%v hidden=%v sort=%q", colorPurple, app.state.MinimalChrome, app.state.ShowPreview, app.state.ShowHidden, app.state.SortMode)
	}
	if got, err := os.ReadFile(initPath); err != nil || string(got) != initBody {
		t.Fatalf(":theme rewrote user config: %q, %v", got, err)
	}
	_, cmd = app.runCommand(":theme catppuccin-latte")
	if cmd == nil {
		t.Fatal(":theme did not load the bundled light palette")
	}
	model, followup = app.Update(cmd())
	app = model.(*App)
	if followup != nil || configuredBackground != "#eff1f5" || colorPurple != "#8839ef" {
		t.Fatalf("light palette not applied: background=%q purple=%q followup=%v", configuredBackground, colorPurple, followup != nil)
	}
}

func TestLuaConfigPathForUIAcceptsFileAndDirectory(t *testing.T) {
	configDir := t.TempDir()
	configFile := filepath.Join(configDir, "settings.json")
	for _, input := range []string{configDir, configFile} {
		got, err := luaConfigPathForUI(input)
		if err != nil || got != filepath.Join(configDir, "init.lua") {
			t.Fatalf("luaConfigPathForUI(%q) = %q, %v", input, got, err)
		}
	}
	if _, err := luaConfigPathForUI(""); err == nil {
		t.Fatal("empty config path unexpectedly resolved")
	}
}

func TestConfigCommandExplainsHowToSeedMissingLuaConfig(t *testing.T) {
	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	_, cmd := app.runCommand(":config")
	if cmd != nil || !strings.Contains(app.state.Message, "make install-config") {
		t.Fatalf(":config missing-file response: cmd=%v message=%q", cmd != nil, app.state.Message)
	}
}

func TestConfiguredAppKeepsCommandAndSearchPromptsVisible(t *testing.T) {
	cwd := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true,"minimal_chrome":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "init.lua"), []byte(`return {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(cwd, AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	app.state.Width, app.state.Height = 60, 16
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	if app.state.Mode != models.ModeCommand || !strings.Contains(app.View(), "COMMAND") || !strings.Contains(app.View(), ":") {
		t.Fatalf("configured app hid command mode: mode=%v view=%q", app.state.Mode, app.View())
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	if app.state.Mode != models.ModeSearch || !strings.Contains(app.View(), "SEARCH") || !strings.Contains(app.View(), "/") {
		t.Fatalf("configured app hid search mode: mode=%v view=%q", app.state.Mode, app.View())
	}
}
