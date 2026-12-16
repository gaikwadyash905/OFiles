package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func luaConfigPathForUI(configPath string) (string, error) {
	if configPath == "" {
		return "", fmt.Errorf("configuration path is unavailable")
	}
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return "", err
	}
	if info, statErr := os.Stat(absConfigPath); statErr == nil && info.IsDir() {
		return filepath.Join(absConfigPath, "init.lua"), nil
	}
	return filepath.Join(filepath.Dir(absConfigPath), "init.lua"), nil
}

type configReloadMsg struct {
	Sequence uint64
	Config   *config.Config
	Profile  string
	Theme    string
	Err      error
}

func (a *App) showConfigReloadError() {
	a.state.ShellCommand = ":reload-config"
	a.state.ShellOutput = a.state.Message + "\n\nYour current settings are still active.\nEsc closes this report; :config opens your configuration.\n" + a.hints.ReloadConfig + " retries loading the configuration."
	a.state.ShellOutputOffset = 0
	a.state.Mode = models.ModeShellOutput
}

func (a *App) reloadConfig() tea.Cmd {
	if !a.configWritable || a.configPath == "" {
		a.state.Message = "Config loading is disabled"
		return nil
	}
	a.configReloadSequence++
	sequence := a.configReloadSequence
	path := a.configPath
	a.state.Message = "Reloading config…"
	return func() tea.Msg {
		cfg, err := config.LoadOrDefault(path)
		return configReloadMsg{Sequence: sequence, Config: cfg, Err: err}
	}
}

func (a *App) applyProfile(name string) tea.Cmd {
	if !a.configWritable || a.configPath == "" {
		a.state.Message = "Config loading is disabled"
		return nil
	}
	a.configReloadSequence++
	sequence := a.configReloadSequence
	path := a.configPath
	a.state.Message = "Loading profile " + name + "…"
	return func() tea.Msg {
		cfg, err := config.LoadProfile(path, name)
		return configReloadMsg{Sequence: sequence, Config: cfg, Profile: name, Err: err}
	}
}

func (a *App) applyTheme(name string) tea.Cmd {
	if !a.configWritable || a.configPath == "" {
		a.state.Message = "Config loading is disabled"
		return nil
	}
	a.configReloadSequence++
	sequence := a.configReloadSequence
	path := a.configPath
	a.state.Message = "Loading theme " + name + "…"
	return func() tea.Msg {
		cfg, err := config.LoadTheme(path, name)
		return configReloadMsg{Sequence: sequence, Config: cfg, Theme: name, Err: err}
	}
}

func (a *App) profileCommand(parts []string) (tea.Model, tea.Cmd) {
	if !a.configWritable || a.configPath == "" {
		a.state.Message = "Config loading is disabled"
		return a, nil
	}
	if len(parts) > 2 {
		a.state.Message = "Usage: :profile [name]"
		return a, nil
	}
	if len(parts) == 1 {
		names, err := config.LuaProfileNames(a.configPath)
		if err != nil {
			a.state.Message = "Could not list Lua profiles: " + err.Error()
			return a, nil
		}
		if len(names) == 0 {
			a.state.Message = "No Lua profiles installed; run make install-config"
			return a, nil
		}
		a.state.Message = "Profiles: " + strings.Join(names, ", ") + " · :profile <name>"
		return a, nil
	}
	return a, a.applyProfile(parts[1])
}

func (a *App) themeCommand(parts []string) (tea.Model, tea.Cmd) {
	if !a.configWritable || a.configPath == "" {
		a.state.Message = "Config loading is disabled"
		return a, nil
	}
	if len(parts) > 2 {
		a.state.Message = "Usage: :theme [name]"
		return a, nil
	}
	if len(parts) == 1 {
		names, err := config.LuaThemeNames(a.configPath)
		if err != nil {
			a.state.Message = "Could not list Lua themes: " + err.Error()
			return a, nil
		}
		if len(names) == 0 {
			a.state.Message = "No Lua themes installed; run make install-config"
			return a, nil
		}
		a.state.Message = "Themes: " + strings.Join(names, ", ") + " · :theme <name>"
		return a, nil
	}
	return a, a.applyTheme(parts[1])
}

// applyRuntimeConfig changes all configurable behavior as one UI-thread update.
// Call only after the entire JSON/Lua config has loaded and validated.
func (a *App) applyRuntimeConfig(cfg *config.Config) {
	a.state.ShowPreviewText = cfg.ShowPreviewText
	a.state.ShowPreview = cfg.ShowPreview
	a.state.SortMode = cfg.SortMode
	a.state.SortReverse = cfg.SortReverse
	a.state.ShowHidden = cfg.ShowHidden
	a.state.ShowSizes = cfg.ShowSizes
	a.state.ShowIcons = a.showIconsAllowed && !cfg.NoIcons
	a.state.QuietMode = a.quietModeOverride || cfg.QuietMode
	a.state.NoNoiseMode = a.noNoiseModeOverride || cfg.NoNoiseMode
	a.state.MinimalChrome = a.minimalChromeOverride || cfg.MinimalChrome
	a.state.LayoutRatios = models.LayoutRatios{
		Parent: cfg.Layout.Parent, Current: cfg.Layout.Current, Preview: cfg.Layout.Preview,
	}
	a.state.Favourites = append([]string(nil), cfg.Favourites...)
	a.keys = LoadKeyMap(cfg.Keymap)
	a.hints = LoadKeyHints(cfg.Keymap)
	a.fileOps = cfg.FileOps
	a.commandAliases = cloneStringMap(cfg.CommandAliases)
	a.extensions = newExtensionSurface(cfg)
	a.uiScale = cfg.UIScale
	ApplyUIScale(a.uiScale)
	ApplyBorderStyle(cfg.BorderStyle)
	ApplyThemePack(cfg.ThemePack)
	ApplyIconPack(cfg.IconPack)

	a.globalMarks = make(map[string]models.NavMark, len(cfg.GlobalMarks))
	for name, mark := range cfg.GlobalMarks {
		a.globalMarks[name] = models.NavMark{Cwd: mark.Path, Cursor: mark.Cursor}
	}
	a.allFilesSorted = false
	a.applySearch()
	a.updateFavouritesFilter()
}

func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func (a *App) reloadConfigCommand(parts []string) (tea.Model, tea.Cmd) {
	if len(parts) != 1 {
		a.state.Message = fmt.Sprintf("Usage: :%s", parts[0])
		return a, nil
	}
	return a, a.reloadConfig()
}
