package ui

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func (a *App) startCommandMode(initial string) {
	a.state.Mode = models.ModeCommand
	a.state.Command = initial
	a.state.HistoryIndex = len(a.state.CommandHistory)
	a.commandHistoryDraft = initial
	a.commandHistoryPrefix = ""
}

func findCommandHistory(history []string, start, step int, prefix string) int {
	for index := start; index >= 0 && index < len(history); index += step {
		if strings.HasPrefix(history[index], prefix) {
			return index
		}
	}
	return -1
}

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

func typedInputText(msg tea.KeyMsg) (string, bool) {
	if msg.Alt {
		return "", false
	}
	switch msg.Type {
	case tea.KeySpace:
		return " ", true
	case tea.KeyRunes:
		if len(msg.Runes) > 0 {
			return string(msg.Runes), true
		}
	}
	return "", false
}

func typedInputMatches(msg tea.KeyMsg) bool {
	_, ok := typedInputText(msg)
	return ok
}

func (a *App) clearForwardHistory() {
	a.forwardHistory = a.forwardHistory[:0]
}

func (a *App) saveRuntimeConfig() error {
	if !a.configWritable || a.configPath == "" {
		return fmt.Errorf("config persistence is disabled")
	}
	configPath := a.configPath
	if configPath == "" {
		configPath = "config/default.json"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("load config: %w", err)
		}
		cfg = &config.Config{ShowPreviewText: a.state.ShowPreviewText}
	}
	cfg.ShowPreviewText = a.state.ShowPreviewText
	cfg.QuietMode = a.state.QuietMode
	cfg.NoNoiseMode = a.state.NoNoiseMode
	cfg.MinimalChrome = a.state.MinimalChrome
	cfg.SortMode = a.state.SortMode
	cfg.SortReverse = a.state.SortReverse
	cfg.ShowHidden = a.state.ShowHidden
	cfg.ShowSizes = a.state.ShowSizes
	cfg.ShowPreview = a.state.ShowPreview
	cfg.NoIcons = !a.state.ShowIcons
	cfg.Favourites = a.state.Favourites
	cfg.UIScale = a.uiScale
	cfg.GlobalMarks = make(map[string]config.MarkConfig, len(a.globalMarks))
	for name, mark := range a.globalMarks {
		cfg.GlobalMarks[name] = config.MarkConfig{Path: mark.Cwd, Cursor: mark.Cursor}
	}
	if err := cfg.SaveBrowsingState(configPath); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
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
	if key.Matches(msg, a.keys.Undo) {
		return true, a.undoLastOperation()
	}

	if key.Matches(msg, a.keys.Help) {
		a.showKeyHelp = !a.showKeyHelp
		return true, nil
	}

	if key.Matches(msg, a.keys.Palette) {
		a.state.Mode = models.ModeCommandPalette
		a.state.PaletteQuery = ""
		commands := a.commandPaletteCommands("")
		a.state.PaletteResults = make([]string, 0, len(commands))
		for _, cmd := range commands {
			a.state.PaletteResults = append(a.state.PaletteResults, cmd.Name)
		}
		SortCommandNamesByUsage(a.state.PaletteResults, a.state.CommandUsageHistory)
		a.state.PaletteCursor = 0
		return true, nil
	}
	if key.Matches(msg, a.keys.Find) {
		return true, a.openRecursiveFinder(false, a.state.PendingKey == "g")
	}

	if key.Matches(msg, a.keys.ZoomIn) {
		if a.uiScale < 5 {
			a.uiScale++
			ApplyUIScale(a.uiScale)
			a.persistRuntimeConfig()
		}
		return true, a.triggerDebouncedPreview()
	}
	if key.Matches(msg, a.keys.ZoomOut) {
		if a.uiScale > -5 {
			a.uiScale--
			ApplyUIScale(a.uiScale)
			a.persistRuntimeConfig()
		}
		return true, a.triggerDebouncedPreview()
	}
	if key.Matches(msg, a.keys.ResetZoom) {
		a.uiScale = 0
		ApplyUIScale(a.uiScale)
		a.persistRuntimeConfig()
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

func (a *App) persistRuntimeConfig() {
	if err := a.saveRuntimeConfig(); err != nil && a.configWritable {
		a.state.Message = "Settings changed for this session; " + err.Error()
	}
}

func (a *App) handleLeaderInput(msg tea.KeyMsg) (bool, tea.Cmd) {
	keyStr := msg.String()
	if keyStr == "esc" {
		a.leaderActive = false
		a.leaderAction = ""
		return true, nil
	}

	if a.leaderAction == "" {
		if len(keyStr) == 1 && keyStr[0] >= '1' && keyStr[0] <= '9' {
			a.leaderActive = false
			return true, a.jumpToFavourite(int(keyStr[0] - '1'))
		}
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
			if err := a.saveRuntimeConfig(); err != nil {
				a.state.Message = fmt.Sprintf("Global mark %s saved for this session; %v", slot, err)
			} else {
				a.state.Message = fmt.Sprintf("Saved global mark %s", slot)
			}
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
	cursor := mark.Cursor
	return true, a.loadDirectory(mark.Cwd, &directoryNavigation{Target: mark.Cwd, Source: a.captureHistory(), Cursor: &cursor})
}

func (a *App) goForward() (tea.Model, tea.Cmd) {
	if len(a.forwardHistory) == 0 {
		a.state.Message = "No forward history"
		return a, nil
	}
	item := a.forwardHistory[len(a.forwardHistory)-1]
	return a, a.loadDirectory(item.Cwd, &directoryNavigation{Target: item.Cwd, Source: a.captureHistory(), Restore: &item, HistoryAction: "forward"})
}

func (a *App) goBackHistory() (tea.Model, tea.Cmd) {
	if len(a.history) == 0 {
		a.state.Message = "No back history"
		return a, nil
	}
	item := a.history[len(a.history)-1]
	return a, a.loadDirectory(item.Cwd, &directoryNavigation{Target: item.Cwd, Source: a.captureHistory(), Restore: &item, HistoryAction: "back"})
}

// removeLastRune keeps UTF-8 text intact when editing a filename or query.
func removeLastRune(value string) string {
	if value == "" {
		return value
	}
	_, size := utf8.DecodeLastRuneInString(value)
	return value[:len(value)-size]
}

func (a *App) captureHistory() HistoryItem {
	item := HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor, Search: a.state.Search, Offset: a.state.Offset}
	if a.state.Cursor >= 0 && a.state.Cursor < len(a.state.Files) {
		item.Selected = a.state.Files[a.state.Cursor].Name
	}
	return item
}

func (a *App) restoreHistory(item HistoryItem) {
	a.state.Search = item.Search
	a.applySearch()
	a.state.Cursor = item.Cursor
	for i, file := range a.state.Files {
		if file.Name == item.Selected {
			a.state.Cursor = i
			break
		}
	}
	a.state.Cursor = max(0, min(a.state.Cursor, len(a.state.Files)-1))
	pageSize := fileListPageSize(a.state)
	a.state.Offset = max(0, min(item.Offset, len(a.state.Files)-pageSize))
	if a.state.Cursor < a.state.Offset {
		a.state.Offset = a.state.Cursor
	}
	if a.state.Cursor >= a.state.Offset+pageSize {
		a.state.Offset = a.state.Cursor - pageSize + 1
	}
}
