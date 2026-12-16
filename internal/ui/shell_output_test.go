package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestCommandOutputCanNavigateAllRowsAndResize(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Width, app.state.Height = 80, 16
	app.state.Mode = models.ModeShellOutput
	app.state.ShellCommand = "long-command"
	var rows []string
	for i := 0; i < 40; i++ {
		rows = append(rows, fmt.Sprintf("output-row-%02d", i))
	}
	app.state.ShellOutput = strings.Join(rows, "\n")
	app.keys.Down = key.NewBinding(key.WithKeys("alt+j"))
	app.keys.Up = key.NewBinding(key.WithKeys("alt+k"))
	if view := app.View(); !strings.Contains(view, rows[0]) || strings.Contains(view, rows[39]) {
		t.Fatalf("output did not open at its beginning: %q", view)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}, Alt: true})
	if app.state.ShellOutputOffset != 1 || strings.Contains(app.View(), rows[0]) {
		t.Fatalf("configured down key did not scroll output: offset=%d", app.state.ShellOutputOffset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}, Alt: true})
	if app.state.ShellOutputOffset != 0 {
		t.Fatal("configured up key did not scroll output")
	}
	page := shellOutputGeometry(app.state).Rows
	app.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if app.state.ShellOutputOffset != page {
		t.Fatalf("page down offset=%d, want %d", app.state.ShellOutputOffset, page)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if app.state.ShellOutputOffset != 0 {
		t.Fatal("page up did not return to first page")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnd})
	if app.state.ShellOutputOffset != len(rows)-page || !strings.Contains(app.View(), rows[39]) {
		t.Fatalf("end did not expose the final row: offset=%d view=%q", app.state.ShellOutputOffset, app.View())
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}, Alt: true})
	if app.state.ShellOutputOffset != len(rows)-page {
		t.Fatal("output offset escaped its bounds")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyHome})
	if app.state.ShellOutputOffset != 0 || !strings.Contains(app.View(), rows[0]) {
		t.Fatal("home did not return to first row")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnd})
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 80})
	if app.state.ShellOutputOffset != 0 || !strings.Contains(app.View(), rows[0]) || !strings.Contains(app.View(), rows[39]) {
		t.Fatal("resize did not clamp the viewport to show all output")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.state.Mode != models.ModeNormal || app.state.ShellOutput != "" || app.state.ShellOutputOffset != 0 {
		t.Fatal("closing output did not reset its viewport")
	}
}

func TestCommandOutputWrapsWithoutLosingTextInsideSmallTerminals(t *testing.T) {
	output := "prefix-" + strings.Repeat("界", 40) + "-suffix\nsecond-line"
	for _, size := range [][2]int{{28, 9}, {60, 16}, {80, 24}, {12, 5}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			state := models.UIState{Width: size[0], Height: size[1], ShellCommand: "test", ShellOutput: "\x1b[31m" + output + "\x1b[0m"}
			rows := shellOutputRows(state)
			if got := ansi.Strip(strings.Join(rows, "")); got != strings.ReplaceAll(output, "\n", "") {
				t.Fatalf("wrapping lost output: %q", got)
			}
			for _, row := range rows {
				if got := ansi.StringWidth(row); got > shellOutputGeometry(state).ContentWidth {
					t.Fatalf("wrapped row width %d exceeds viewport: %q", got, row)
				}
			}
			for _, offset := range []int{0, len(rows), -1} {
				state.ShellOutputOffset = offset
				view := renderShellOutputPopup(state, DefaultKeyHints())
				if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
					t.Fatalf("output panel exceeds %dx%d: %dx%d", size[0], size[1], lipgloss.Width(view), lipgloss.Height(view))
				}
			}
		})
	}
}

func TestNewCommandOutputResetsPreviousScrollPosition(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Mode = models.ModeShellOutput
	app.state.ShellOutputOffset = 12
	app.Update(ShellOutputMsg{Command: "new-command", Output: "first-line\nlast-line"})
	if app.state.ShellOutputOffset != 0 || !strings.Contains(app.View(), "first-line") {
		t.Fatalf("new output inherited a stale scroll position: %+v", app.state.ShellOutputOffset)
	}
}
