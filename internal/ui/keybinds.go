package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/gaikwadyash905/OFiles/internal/config"
)

type KeyMap struct {
	Up           key.Binding
	Down         key.Binding
	Left         key.Binding
	Right        key.Binding
	Enter        key.Binding
	CommandMode  key.Binding
	SearchMode   key.Binding
	Quit         key.Binding
	Esc          key.Binding
	Tab          key.Binding
	Backspace    key.Binding
	Preview      key.Binding
	ToggleSizes  key.Binding
	PreviewDown  key.Binding
	PreviewUp    key.Binding
	Stage        key.Binding
	Paste        key.Binding
	NewItem      key.Binding
	JobQueue     key.Binding
	ToggleFavs   key.Binding
	MarkFav      key.Binding
	Mounts       key.Binding
	ClearStaged  key.Binding
	OpenExternal key.Binding
	GitConflicts key.Binding
	Help         key.Binding
	Repeat       key.Binding
	Undo         key.Binding
	Back         key.Binding
	Forward      key.Binding
	Leader       key.Binding
	Palette      key.Binding
	Find         key.Binding
	FinderUp     key.Binding
	FinderDown   key.Binding
	MacroRecord  key.Binding
	MacroPlay    key.Binding
	ZoomIn       key.Binding
	ZoomOut      key.Binding
	ResetZoom    key.Binding
	Refresh      key.Binding
	ReloadConfig key.Binding
}

type KeyHints struct {
	Up           string
	Down         string
	Left         string
	Right        string
	Enter        string
	CommandMode  string
	SearchMode   string
	Quit         string
	Esc          string
	Tab          string
	Backspace    string
	Preview      string
	ToggleSizes  string
	PreviewDown  string
	PreviewUp    string
	Stage        string
	Paste        string
	NewItem      string
	JobQueue     string
	ToggleFavs   string
	MarkFav      string
	Mounts       string
	ClearStaged  string
	OpenExternal string
	GitConflicts string
	Help         string
	Repeat       string
	Undo         string
	Back         string
	Forward      string
	Leader       string
	Palette      string
	Find         string
	FinderUp     string
	FinderDown   string
	MacroRecord  string
	MacroPlay    string
	ZoomIn       string
	ZoomOut      string
	ResetZoom    string
	Refresh      string
	ReloadConfig string
}

func DefaultKeyMap() KeyMap {
	return LoadKeyMap(config.KeymapConfig{})
}

func DefaultKeyHints() KeyHints {
	return LoadKeyHints(config.KeymapConfig{})
}

func LoadKeyMap(cfg config.KeymapConfig) KeyMap {
	return KeyMap{
		Up:           bindingOrDefault(cfg.Up, []string{"k", "up"}, "k/↑", "up"),
		Down:         bindingOrDefault(cfg.Down, []string{"j", "down"}, "j/↓", "down"),
		Left:         bindingOrDefault(cfg.Left, []string{"h", "left"}, "h/←", "go back"),
		Right:        bindingOrDefault(cfg.Right, []string{"l", "right"}, "l/→", "enter dir"),
		Enter:        bindingOrDefault(cfg.Enter, []string{"enter"}, "enter", "select"),
		CommandMode:  bindingOrDefault(cfg.CommandMode, []string{":"}, ":", "command mode"),
		SearchMode:   bindingOrDefault(cfg.SearchMode, []string{"/"}, "/", "search"),
		Quit:         bindingOrDefault(cfg.Quit, []string{"q", "ctrl+c"}, "q", "quit"),
		Esc:          bindingOrDefault(cfg.Esc, []string{"esc"}, "esc", "cancel"),
		Tab:          bindingOrDefault(cfg.Tab, []string{"tab"}, "tab", "autocomplete"),
		Backspace:    bindingOrDefault(cfg.Backspace, []string{"backspace"}, "backspace", "delete"),
		Preview:      bindingOrDefault(cfg.Preview, []string{"P"}, "P", "preview"),
		ToggleSizes:  bindingOrDefault(cfg.ToggleSizes, []string{"f6"}, "f6", "toggle file sizes"),
		PreviewDown:  bindingOrDefault(cfg.PreviewDown, []string{"ctrl+e"}, "ctrl+e", "scroll preview down"),
		PreviewUp:    bindingOrDefault(cfg.PreviewUp, []string{"ctrl+y"}, "ctrl+y", "scroll preview up"),
		Stage:        bindingOrDefault(cfg.Stage, []string{" ", "space"}, "space", "stage"),
		Paste:        bindingOrDefault(cfg.Paste, []string{"p"}, "p", "paste staged"),
		NewItem:      bindingOrDefault(cfg.NewItem, []string{"a", "N"}, "a/N", "new file/folder"),
		JobQueue:     bindingOrDefault(cfg.JobQueue, []string{"ctrl+j"}, "ctrl+j", "job queue"),
		ToggleFavs:   bindingOrDefault(cfg.ToggleFavs, []string{"F"}, "F", "favourites"),
		MarkFav:      bindingOrDefault(cfg.MarkFav, []string{"m"}, "m", "mark fav"),
		Mounts:       bindingOrDefault(cfg.Mounts, []string{}, "", "drives"),
		ClearStaged:  bindingOrDefault(cfg.ClearStaged, []string{"D"}, "D", "clear staged"),
		OpenExternal: bindingOrDefault(cfg.OpenExternal, []string{"o"}, "o", "open external"),
		GitConflicts: bindingOrDefault(cfg.GitConflicts, []string{"C"}, "C", "conflicts"),
		Help:         bindingOrDefault(cfg.Help, []string{"?"}, "?", "key help"),
		Repeat:       bindingOrDefault(cfg.Repeat, []string{"."}, ".", "repeat last"),
		Undo:         bindingOrDefault(cfg.Undo, []string{"u"}, "u", "undo operation"),
		Back:         bindingOrDefault(cfg.Back, []string{"ctrl+o", "alt+left"}, "ctrl+o", "back"),
		Forward:      bindingOrDefault(cfg.Forward, []string{"ctrl+i", "alt+right"}, "ctrl+i", "forward"),
		Leader:       bindingOrDefault(cfg.Leader, []string{","}, ",", "leader"),
		Palette:      bindingOrDefault(cfg.Palette, []string{"ctrl+p"}, "ctrl+p", "command palette"),
		Find:         bindingOrDefault(cfg.Find, []string{"f", "ctrl+t"}, "f/ctrl+t", "find paths"),
		FinderUp:     bindingOrDefault(cfg.FinderUp, []string{"ctrl+p"}, "ctrl+p", "previous finder result"),
		FinderDown:   bindingOrDefault(cfg.FinderDown, []string{"ctrl+n"}, "ctrl+n", "next finder result"),
		MacroRecord:  bindingOrDefault(cfg.MacroRecord, []string{"@"}, "@", "record macro"),
		MacroPlay:    bindingOrDefault(cfg.MacroPlay, []string{"!"}, "!", "play macro"),
		ZoomIn:       bindingOrDefault(cfg.ZoomIn, []string{"ctrl+=", "+"}, "ctrl+=", "zoom in"),
		ZoomOut:      bindingOrDefault(cfg.ZoomOut, []string{"ctrl+-", "-"}, "ctrl+-", "zoom out"),
		ResetZoom:    bindingOrDefault(cfg.ResetZoom, []string{"ctrl+0", "0"}, "ctrl+0", "reset zoom"),
		Refresh:      bindingOrDefault(cfg.Refresh, []string{"ctrl+r"}, "ctrl+r", "refresh current folder"),
		ReloadConfig: bindingOrDefault(cfg.ReloadConfig, []string{"f5"}, "f5", "reload config"),
	}
}

func LoadKeyHints(cfg config.KeymapConfig) KeyHints {
	return KeyHints{
		Up:           hintOrDefault(cfg.Up, []string{"k", "up"}, "k/↑"),
		Down:         hintOrDefault(cfg.Down, []string{"j", "down"}, "j/↓"),
		Left:         hintOrDefault(cfg.Left, []string{"h", "left"}, "h/←"),
		Right:        hintOrDefault(cfg.Right, []string{"l", "right"}, "l/→"),
		Enter:        hintOrDefault(cfg.Enter, []string{"enter"}, "enter"),
		CommandMode:  hintOrDefault(cfg.CommandMode, []string{":"}, ":"),
		SearchMode:   hintOrDefault(cfg.SearchMode, []string{"/"}, "/"),
		Quit:         hintOrDefault(cfg.Quit, []string{"q", "ctrl+c"}, "q"),
		Esc:          hintOrDefault(cfg.Esc, []string{"esc"}, "esc"),
		Tab:          hintOrDefault(cfg.Tab, []string{"tab"}, "tab"),
		Backspace:    hintOrDefault(cfg.Backspace, []string{"backspace"}, "backspace"),
		Preview:      hintOrDefault(cfg.Preview, []string{"P"}, "P"),
		ToggleSizes:  hintOrDefault(cfg.ToggleSizes, []string{"f6"}, "f6"),
		PreviewDown:  hintOrDefault(cfg.PreviewDown, []string{"ctrl+e"}, "ctrl+e"),
		PreviewUp:    hintOrDefault(cfg.PreviewUp, []string{"ctrl+y"}, "ctrl+y"),
		Stage:        hintOrDefault(cfg.Stage, []string{" ", "space"}, "space"),
		Paste:        hintOrDefault(cfg.Paste, []string{"p"}, "p"),
		NewItem:      hintOrDefault(cfg.NewItem, []string{"a", "N"}, "a/N"),
		JobQueue:     hintOrDefault(cfg.JobQueue, []string{"ctrl+j"}, "ctrl+j"),
		ToggleFavs:   hintOrDefault(cfg.ToggleFavs, []string{"F"}, "F"),
		MarkFav:      hintOrDefault(cfg.MarkFav, []string{"m"}, "m"),
		Mounts:       hintOrDefault(cfg.Mounts, []string{}, ""),
		ClearStaged:  hintOrDefault(cfg.ClearStaged, []string{"D"}, "D"),
		OpenExternal: hintOrDefault(cfg.OpenExternal, []string{"o"}, "o"),
		GitConflicts: hintOrDefault(cfg.GitConflicts, []string{"C"}, "C"),
		Help:         hintOrDefault(cfg.Help, []string{"?"}, "?"),
		Repeat:       hintOrDefault(cfg.Repeat, []string{"."}, "."),
		Undo:         hintOrDefault(cfg.Undo, []string{"u"}, "u"),
		Back:         hintOrDefault(cfg.Back, []string{"ctrl+o", "alt+left"}, "ctrl+o"),
		Forward:      hintOrDefault(cfg.Forward, []string{"ctrl+i", "alt+right"}, "ctrl+i"),
		Leader:       hintOrDefault(cfg.Leader, []string{","}, ","),
		Palette:      hintOrDefault(cfg.Palette, []string{"ctrl+p"}, "ctrl+p"),
		Find:         hintOrDefault(cfg.Find, []string{"f", "ctrl+t"}, "f/ctrl+t"),
		FinderUp:     hintOrDefault(cfg.FinderUp, []string{"ctrl+p"}, "ctrl+p"),
		FinderDown:   hintOrDefault(cfg.FinderDown, []string{"ctrl+n"}, "ctrl+n"),
		MacroRecord:  hintOrDefault(cfg.MacroRecord, []string{"@"}, "@"),
		MacroPlay:    hintOrDefault(cfg.MacroPlay, []string{"!"}, "!"),
		ZoomIn:       hintOrDefault(cfg.ZoomIn, []string{"ctrl+=", "+"}, "ctrl+="),
		ZoomOut:      hintOrDefault(cfg.ZoomOut, []string{"ctrl+-", "-"}, "ctrl+-"),
		ResetZoom:    hintOrDefault(cfg.ResetZoom, []string{"ctrl+0", "0"}, "ctrl+0"),
		Refresh:      hintOrDefault(cfg.Refresh, []string{"ctrl+r"}, "ctrl+r"),
		ReloadConfig: hintOrDefault(cfg.ReloadConfig, []string{"f5"}, "f5"),
	}
}

func bindingOrDefault(custom []string, defaults []string, helpKey string, helpDesc string) key.Binding {
	if custom != nil && len(custom) == 0 {
		return key.NewBinding(key.WithDisabled(), key.WithHelp(helpKey, helpDesc))
	}
	keys := custom
	if keys == nil {
		keys = defaults
	}
	return key.NewBinding(
		key.WithKeys(keys...),
		key.WithHelp(helpKey, helpDesc),
	)
}

func hintOrDefault(custom []string, defaults []string, fallback string) string {
	keys := custom
	if keys == nil {
		keys = defaults
	}
	if custom != nil && len(custom) == 0 {
		return "—"
	}
	if len(keys) == 0 {
		return fallback
	}
	displayKeys := make([]string, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	for _, keyName := range keys {
		if keyName == " " {
			keyName = "space"
		}
		if keyName == "" || seen[keyName] {
			continue
		}
		seen[keyName] = true
		displayKeys = append(displayKeys, keyName)
	}
	if len(displayKeys) == 0 {
		return fallback
	}
	if len(displayKeys) == 1 {
		return displayKeys[0]
	}
	return strings.Join(displayKeys, "/")
}
