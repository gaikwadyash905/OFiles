package ui

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func (a *App) consumeCount() int {
	if a.countBuffer == "" {
		return 1
	}
	count, err := strconv.Atoi(a.countBuffer)
	a.countBuffer = ""
	if err != nil || count < 1 {
		return 1
	}
	return count
}

func (a *App) clearCount() {
	a.countBuffer = ""
}

func (a *App) clearForwardHistory() {
	a.forwardHistory = a.forwardHistory[:0]
}

func (a *App) saveRuntimeConfig() {
	configPath := a.configPath
	if configPath == "" {
		configPath = "config/default.json"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		cfg = &config.Config{ShowPreviewText: a.state.ShowPreviewText}
	}
	cfg.ShowPreviewText = a.state.ShowPreviewText
	cfg.QuietMode = a.state.QuietMode
	cfg.NoNoiseMode = a.state.NoNoiseMode
	cfg.MinimalChrome = a.state.MinimalChrome
	cfg.Favourites = a.state.Favourites
	cfg.UIScale = a.uiScale
	cfg.GlobalMarks = make(map[string]config.MarkConfig, len(a.globalMarks))
	for name, mark := range a.globalMarks {
		cfg.GlobalMarks[name] = config.MarkConfig{Path: mark.Cwd, Cursor: mark.Cursor}
	}
	_ = cfg.SaveSettings(configPath)
}

func (a *App) repeatLastCommand() tea.Cmd {
	if a.lastFileAction != nil {
		return a.lastFileAction()
	}
	if a.lastCommand == "" {
		a.state.Message = "Nothing to repeat"
		return nil
	}
	_, cmd := a.runCommand(a.lastCommand)
	return cmd
}

func (a *App) handleGlobalInput(msg tea.KeyMsg) (bool, tea.Cmd) {
	if a.state.Mode != models.ModeNormal {
		return false, nil
	}

	if a.leaderActive {
		return a.handleLeaderInput(msg)
	}

	if key := msg.String(); key == "" {
		return false, nil
	}

	if key.Matches(msg, a.keys.Repeat) {
		return true, a.repeatLastCommand()
	}

	if key.Matches(msg, a.keys.Help) {
		a.showKeyHelp = !a.showKeyHelp
		return true, nil
	}

	if key.Matches(msg, a.keys.Palette) {
		a.state.Mode = models.ModeCommandPalette
		a.state.PaletteQuery = ""
		commands := GetAllCommands()
		a.state.PaletteResults = make([]string, 0, len(commands))
		for _, cmd := range commands {
			a.state.PaletteResults = append(a.state.PaletteResults, cmd.Name)
		}
		SortCommandNamesByUsage(a.state.PaletteResults, a.state.CommandUsageHistory)
		a.state.PaletteCursor = 0
		return true, nil
	}

	if key.Matches(msg, a.keys.ZoomIn) {
		if a.uiScale < 5 {
			a.uiScale++
			ApplyUIScale(a.uiScale)
			a.saveRuntimeConfig()
		}
		return true, a.triggerDebouncedPreview()
	}
	if key.Matches(msg, a.keys.ZoomOut) {
		if a.uiScale > -5 {
			a.uiScale--
			ApplyUIScale(a.uiScale)
			a.saveRuntimeConfig()
		}
		return true, a.triggerDebouncedPreview()
	}
	if key.Matches(msg, a.keys.ResetZoom) {
		a.uiScale = 0
		ApplyUIScale(a.uiScale)
		a.saveRuntimeConfig()
		return true, a.triggerDebouncedPreview()
	}

	if key := msg.String(); len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		a.countBuffer += key
		return true, nil
	}

	if key.Matches(msg, a.keys.MacroRecord) {
		a.state.Mode = models.ModeMacroRecord
		a.state.MacroRecordingInput = ""
		a.state.Message = "Enter macro name: "
		return true, nil
	}

	if key.Matches(msg, a.keys.MacroPlay) {
		if a.macroStore == nil {
			var err error
			a.macroStore, err = LoadMacroStore()
			if err != nil {
				return true, func() tea.Msg { return err }
			}
		}
		macros := a.macroStore.ListMacros()
		if len(macros) == 0 {
			a.state.Message = "No macros defined"
			return true, nil
		}
		a.state.Mode = models.ModeMacroPlay
		a.state.MacroPlayQuery = ""
		a.state.MacroPlayResults = make([]string, 0, len(macros))
		for _, m := range macros {
			a.state.MacroPlayResults = append(a.state.MacroPlayResults, m.Name)
		}
		a.state.MacroPlayCursor = 0
		return true, nil
	}

	if key.Matches(msg, a.keys.Leader) {
		a.leaderActive = true
		a.leaderAction = ""
		return true, nil
	}

	if key.Matches(msg, a.keys.Back) {
		_, cmd := a.goBackHistory()
		return true, cmd
	}

	if key.Matches(msg, a.keys.Forward) {
		_, cmd := a.goForward()
		return true, cmd
	}

	return false, nil
}

func (a *App) handleLeaderInput(msg tea.KeyMsg) (bool, tea.Cmd) {
	keyStr := msg.String()
	if keyStr == "esc" {
		a.leaderActive = false
		a.leaderAction = ""
		return true, nil
	}

	if a.leaderAction == "" {
		switch keyStr {
		case "m":
			a.leaderAction = "set-mark"
			a.state.Message = "Mark: choose slot"
			return true, nil
		case "'":
			a.leaderAction = "jump-mark"
			a.state.Message = "Jump: choose slot"
			return true, nil
		case "?":
			a.showKeyHelp = !a.showKeyHelp
			a.leaderActive = false
			return true, nil
		default:
			a.leaderActive = false
			return false, nil
		}
	}

	if len(keyStr) != 1 {
		a.leaderActive = false
		a.leaderAction = ""
		return true, nil
	}

	slot := keyStr
	switch a.leaderAction {
	case "set-mark":
		mark := models.NavMark{Cwd: a.state.Cwd, Cursor: a.state.Cursor}
		if slot[0] >= 'A' && slot[0] <= 'Z' {
			a.globalMarks[slot] = mark
			a.saveRuntimeConfig()
			a.state.Message = fmt.Sprintf("Saved global mark %s", slot)
		} else {
			a.localMarks[slot] = mark
			a.state.Message = fmt.Sprintf("Saved local mark %s", slot)
		}
	case "jump-mark":
		if mark, ok := a.localMarks[slot]; ok {
			a.leaderActive = false
			a.leaderAction = ""
			return a.finishJumpToMark(mark)
		}
		if mark, ok := a.globalMarks[slot]; ok {
			a.leaderActive = false
			a.leaderAction = ""
			return a.finishJumpToMark(mark)
		}
		a.state.Message = fmt.Sprintf("Unknown mark %s", slot)
	}

	a.leaderActive = false
	a.leaderAction = ""
	return true, nil
}

func (a *App) finishJumpToMark(mark models.NavMark) (bool, tea.Cmd) {
	files, err := fs.ListDir(mark.Cwd)
	if err != nil {
		a.state.Message = err.Error()
		return true, nil
	}
	a.forwardHistory = a.forwardHistory[:0]
	a.history = append(a.history, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})
	a.state.Cwd = mark.Cwd
	a.state.AllFiles = files
	a.state.Search = ""
	a.applySearch()
	a.state.Cursor = mark.Cursor
	if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}
	if a.state.Cursor < 0 {
		a.state.Cursor = 0
	}
	a.state.Offset = 0
	a.state.IsGitRepo = isGitRepo(mark.Cwd)
	a.state.GitStatus = fs.GetGitStatus(mark.Cwd)
	a.state.GitIgnored = nil
	return true, a.startPreviewUpdate()
}

func (a *App) goForward() (tea.Model, tea.Cmd) {
	if len(a.forwardHistory) == 0 {
		a.state.Message = "No forward history"
		return a, nil
	}
	item := a.forwardHistory[len(a.forwardHistory)-1]
	a.forwardHistory = a.forwardHistory[:len(a.forwardHistory)-1]
	files, err := fs.ListDir(item.Cwd)
	if err != nil {
		a.state.Message = err.Error()
		return a, nil
	}
	a.history = append(a.history, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})
	a.state.Cwd = item.Cwd
	a.state.AllFiles = files
	a.state.Search = ""
	a.applySearch()
	a.state.Cursor = item.Cursor
	if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}
	if a.state.Cursor < 0 {
		a.state.Cursor = 0
	}
	a.state.Offset = 0
	a.state.IsGitRepo = isGitRepo(item.Cwd)
	a.state.GitStatus = fs.GetGitStatus(item.Cwd)
	a.state.GitIgnored = nil
	return a, a.startPreviewUpdate()
}

func (a *App) goBackHistory() (tea.Model, tea.Cmd) {
	if len(a.history) == 0 {
		a.state.Message = "No back history"
		return a, nil
	}
	item := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.forwardHistory = append(a.forwardHistory, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})
	files, err := fs.ListDir(item.Cwd)
	if err != nil {
		a.state.Message = err.Error()
		return a, nil
	}
	a.state.Cwd = item.Cwd
	a.state.AllFiles = files
	a.state.Search = ""
	a.applySearch()
	a.state.Cursor = item.Cursor
	if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}
	if a.state.Cursor < 0 {
		a.state.Cursor = 0
	}
	a.state.Offset = 0
	a.state.IsGitRepo = isGitRepo(item.Cwd)
	a.state.GitStatus = fs.GetGitStatus(item.Cwd)
	a.state.GitIgnored = nil
	return a, a.startPreviewUpdate()
}
