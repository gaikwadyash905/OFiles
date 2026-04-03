package ui

import "github.com/charmbracelet/bubbles/key"

type KeyMap struct {
	Up          key.Binding
	Down        key.Binding
	Left        key.Binding
	Right       key.Binding
	Enter       key.Binding
	CommandMode key.Binding
	SearchMode  key.Binding
	Quit        key.Binding
	Esc         key.Binding
	Tab         key.Binding
	Backspace   key.Binding
	Preview     key.Binding
	Stage       key.Binding
	Paste       key.Binding
	JobQueue    key.Binding
	ToggleFavs  key.Binding
	MarkFav     key.Binding
	Mounts      key.Binding
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up: key.NewBinding(
			key.WithKeys("k", "up"),
			key.WithHelp("k/↑", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("j", "down"),
			key.WithHelp("j/↓", "down"),
		),
		Left: key.NewBinding(
			key.WithKeys("h", "left"),
			key.WithHelp("h/←", "go back"),
		),
		Right: key.NewBinding(
			key.WithKeys("l", "right"),
			key.WithHelp("l/→", "enter dir"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "select"),
		),
		CommandMode: key.NewBinding(
			key.WithKeys(":"),
			key.WithHelp(":", "command mode"),
		),
		SearchMode: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "search"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
		Esc: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		Tab: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "autocomplete"),
		),
		Backspace: key.NewBinding(
			key.WithKeys("backspace"),
			key.WithHelp("backspace", "delete"),
		),
		Preview: key.NewBinding(
			key.WithKeys("v"),
			key.WithHelp("v", "preview"),
		),
		Stage: key.NewBinding(
			key.WithKeys(" ", "space"),
			key.WithHelp("space", "stage"),
		),
		Paste: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "paste staged"),
		),
		JobQueue: key.NewBinding(
			key.WithKeys("ctrl+j"),
			key.WithHelp("ctrl+j", "job queue"),
		),
		ToggleFavs: key.NewBinding(
			key.WithKeys("F"),
			key.WithHelp("F", "favourites"),
		),
		MarkFav: key.NewBinding(
			key.WithKeys("m"),
			key.WithHelp("m", "mark fav"),
		),
		Mounts: key.NewBinding(
			key.WithKeys("D"),
			key.WithHelp("D", "drives"),
		),
	}
}
