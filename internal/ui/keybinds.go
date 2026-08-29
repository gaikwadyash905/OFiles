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
	Back         key.Binding
	Forward      key.Binding
	Leader       key.Binding
	Palette      key.Binding
	MacroRecord  key.Binding
	MacroPlay    key.Binding
	ZoomIn       key.Binding
	ZoomOut      key.Binding
	ResetZoom    key.Binding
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
	Back         string
	Forward      string
	Leader       string
	Palette      string
	MacroRecord  string
	MacroPlay    string
	ZoomIn       string
	ZoomOut      string
	ResetZoom    string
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
		Preview:      bindingOrDefault(cfg.Preview, []string{"v"}, "v", "preview"),
		Stage:        bindingOrDefault(cfg.Stage, []string{" ", "space"}, "space", "stage"),
		Paste:        bindingOrDefault(cfg.Paste, []string{"p"}, "p", "paste staged"),
		NewItem:      bindingOrDefault(cfg.NewItem, []string{"N"}, "N", "new file/folder"),
		JobQueue:     bindingOrDefault(cfg.JobQueue, []string{"ctrl+j"}, "ctrl+j", "job queue"),
		ToggleFavs:   bindingOrDefault(cfg.ToggleFavs, []string{"F"}, "F", "favourites"),
		MarkFav:      bindingOrDefault(cfg.MarkFav, []string{"m"}, "m", "mark fav"),
		Mounts:       bindingOrDefault(cfg.Mounts, []string{}, "", "drives"),
		ClearStaged:  bindingOrDefault(cfg.ClearStaged, []string{"D"}, "D", "clear staged"),
		OpenExternal: bindingOrDefault(cfg.OpenExternal, []string{"o"}, "o", "open external"),
		GitConflicts: bindingOrDefault(cfg.GitConflicts, []string{"C"}, "C", "conflicts"),
		Help:         bindingOrDefault(cfg.Help, []string{"?"}, "?", "key help"),
		Repeat:       bindingOrDefault(cfg.Repeat, []string{"."}, ".", "repeat last"),
		Back:         bindingOrDefault(cfg.Back, []string{"ctrl+o", "alt+left"}, "ctrl+o", "back"),
		Forward:      bindingOrDefault(cfg.Forward, []string{"ctrl+i", "alt+right"}, "ctrl+i", "forward"),
		Leader:       bindingOrDefault(cfg.Leader, []string{","}, ",", "leader"),
		Palette:      bindingOrDefault(cfg.Palette, []string{"ctrl+p"}, "ctrl+p", "command palette"),
		MacroRecord:  bindingOrDefault(cfg.MacroRecord, []string{"@"}, "@", "record macro"),
		MacroPlay:    bindingOrDefault(cfg.MacroPlay, []string{"!"}, "!", "play macro"),
		ZoomIn:       bindingOrDefault(cfg.ZoomIn, []string{"ctrl+=", "+"}, "ctrl+=", "zoom in"),
		ZoomOut:      bindingOrDefault(cfg.ZoomOut, []string{"ctrl+-", "-"}, "ctrl+-", "zoom out"),
		ResetZoom:    bindingOrDefault(cfg.ResetZoom, []string{"ctrl+0", "0"}, "ctrl+0", "reset zoom"),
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
		Preview:      hintOrDefault(cfg.Preview, []string{"v"}, "v"),
		Stage:        hintOrDefault(cfg.Stage, []string{" ", "space"}, "space"),
		Paste:        hintOrDefault(cfg.Paste, []string{"p"}, "p"),
		NewItem:      hintOrDefault(cfg.NewItem, []string{"N"}, "N"),
		JobQueue:     hintOrDefault(cfg.JobQueue, []string{"ctrl+j"}, "ctrl+j"),
		ToggleFavs:   hintOrDefault(cfg.ToggleFavs, []string{"F"}, "F"),
		MarkFav:      hintOrDefault(cfg.MarkFav, []string{"m"}, "m"),
		Mounts:       hintOrDefault(cfg.Mounts, []string{}, ""),
		ClearStaged:  hintOrDefault(cfg.ClearStaged, []string{"D"}, "D"),
		OpenExternal: hintOrDefault(cfg.OpenExternal, []string{"o"}, "o"),
		GitConflicts: hintOrDefault(cfg.GitConflicts, []string{"C"}, "C"),
		Help:         hintOrDefault(cfg.Help, []string{"?"}, "?"),
		Repeat:       hintOrDefault(cfg.Repeat, []string{"."}, "."),
		Back:         hintOrDefault(cfg.Back, []string{"ctrl+o", "alt+left"}, "ctrl+o"),
		Forward:      hintOrDefault(cfg.Forward, []string{"ctrl+i", "alt+right"}, "ctrl+i"),
		Leader:       hintOrDefault(cfg.Leader, []string{","}, ","),
		Palette:      hintOrDefault(cfg.Palette, []string{"ctrl+p"}, "ctrl+p"),
		MacroRecord:  hintOrDefault(cfg.MacroRecord, []string{"@"}, "@"),
		MacroPlay:    hintOrDefault(cfg.MacroPlay, []string{"!"}, "!"),
		ZoomIn:       hintOrDefault(cfg.ZoomIn, []string{"ctrl+=", "+"}, "ctrl+="),
		ZoomOut:      hintOrDefault(cfg.ZoomOut, []string{"ctrl+-", "-"}, "ctrl+-"),
		ResetZoom:    hintOrDefault(cfg.ResetZoom, []string{"ctrl+0", "0"}, "ctrl+0"),
	}
}

func bindingOrDefault(custom []string, defaults []string, helpKey string, helpDesc string) key.Binding {
	keys := custom
	if len(keys) == 0 {
		keys = defaults
	}
	return key.NewBinding(
		key.WithKeys(keys...),
		key.WithHelp(helpKey, helpDesc),
	)
}

func hintOrDefault(custom []string, defaults []string, fallback string) string {
	keys := custom
	if len(keys) == 0 {
		keys = defaults
	}
	if len(keys) == 0 {
		return fallback
	}
	if len(keys) == 1 {
		return keys[0]
	}
	return strings.Join(keys, "/")
}
