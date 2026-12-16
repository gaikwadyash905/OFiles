package ui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestCommandHistoryRestoresDraftAfterBrowsing(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.CommandHistory = []string{":rename first.txt one.txt", ":rename second.txt two.txt"}
	app.startCommandMode(":rename")

	app.Update(tea.KeyMsg{Type: tea.KeyUp})
	if got := app.state.Command; got != ":rename second.txt two.txt" {
		t.Fatalf("first history entry = %q, want most recent command", got)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyUp})
	if got := app.state.Command; got != ":rename first.txt one.txt" {
		t.Fatalf("second history entry = %q, want oldest command", got)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if got := app.state.Command; got != ":rename" {
		t.Fatalf("history navigation lost the draft: %q", got)
	}
}

func TestCommandHistoryFiltersByDraftPrefix(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.CommandHistory = []string{":cd first", ":gs", ":gco feature", ":gbr"}
	app.startCommandMode(":g")
	for _, want := range []string{":gbr", ":gco feature", ":gs"} {
		app.Update(tea.KeyMsg{Type: tea.KeyUp})
		if got := app.state.Command; got != want {
			t.Fatalf("Up selected %q, want %q", got, want)
		}
	}
	for _, want := range []string{":gco feature", ":gbr", ":g"} {
		app.Update(tea.KeyMsg{Type: tea.KeyDown})
		if got := app.state.Command; got != want {
			t.Fatalf("Down selected %q, want %q", got, want)
		}
	}
}

func TestCommandHistoryIsBounded(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.CommandHistory = make([]string, maxCommandHistory)
	for i := range app.state.CommandHistory {
		app.state.CommandHistory[i] = fmt.Sprintf(":cmd-%d", i)
	}
	app.startCommandMode(":not-a-command")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(app.state.CommandHistory) != maxCommandHistory {
		t.Fatalf("command history has %d entries, want cap %d", len(app.state.CommandHistory), maxCommandHistory)
	}
	if got := app.state.CommandHistory[0]; got != ":cmd-1" {
		t.Fatalf("oldest retained command = %q, want :cmd-1", got)
	}
	if got := app.state.CommandHistory[len(app.state.CommandHistory)-1]; got != ":not-a-command" {
		t.Fatalf("latest command = %q", got)
	}
	if app.state.Mode != models.ModeNormal {
		t.Fatalf("command execution left mode %v", app.state.Mode)
	}
}
