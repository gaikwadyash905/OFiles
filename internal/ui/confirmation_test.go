package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestConfirmationDialogShowsActionAndTypedRequirement(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Width, app.state.Height = 60, 16
	app.state.ConfirmAction = "Permanently delete secret.txt?"
	app.state.ConfirmRequired = "DELETE"
	app.state.ConfirmInput = "DEL"
	rendered := app.View()
	for _, expected := range []string{"Permanently delete secret.txt?", "DELETE", "DEL", "Esc: cancel"} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("confirmation dialog omitted %q: %q", expected, rendered)
		}
	}
	if width, height := lipgloss.Width(rendered), lipgloss.Height(rendered); width > app.state.Width || height > app.state.Height {
		t.Fatalf("confirmation dialog is %dx%d, exceeds %dx%d", width, height, app.state.Width, app.state.Height)
	}
}

func TestConfirmationReturnsPendingCommand(t *testing.T) {
	app, _ := createTestApp(t)
	const sentinel = "job subscription"
	app.setConfirmation("Overwrite?", models.ConfirmTierLow, "", func() error {
		app.confirmCmd = func() tea.Msg { return sentinel }
		return nil
	})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd == nil {
		t.Fatal("confirmation lost command")
	}
	if value, ok := cmd().(string); !ok || value != sentinel {
		t.Fatalf("pending command result=%#v, want %q", value, sentinel)
	}
	if app.confirmCmd != nil {
		t.Fatal("pending command retained after confirmation")
	}
}

func TestVisualTrashReportsFailure(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.Files = []models.FileInfo{{Name: "missing-file"}}
	app.state.Cursor = 0
	app.state.VisualAnchor = 0
	app.state.Mode = models.ModeVisual
	app.handleVimVisualMode(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")}, 1, 20)
	if app.state.ConfirmDestructor == nil {
		t.Fatal("missing trash confirmation")
	}
	if err := app.state.ConfirmDestructor(); err != nil {
		t.Fatalf("queueing trash in %s failed: %v", dir, err)
	}
	if app.confirmCmd == nil {
		t.Fatal("trash work was not queued")
	}
	message, ok := app.confirmCmd().(fileMutationMsg)
	if !ok || message.Err == nil {
		t.Fatalf("trash failure was not reported asynchronously: %#v", message)
	}
}

func TestRequiredConfirmationMustBeTypedExactly(t *testing.T) {
	app, _ := createTestApp(t)
	confirmed := false
	app.setConfirmation("Permanently delete?", models.ConfirmTierHigh, "DELETE", func() error {
		confirmed = true
		return nil
	})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd != nil || confirmed {
		t.Fatal("single-key confirmation bypassed required text")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("DELETE")})
	if confirmed {
		t.Fatal("confirmation executed before Enter")
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !confirmed || cmd == nil || app.state.ConfirmAction != "" {
		t.Fatal("exact typed confirmation did not complete")
	}
}

func TestPermanentDeleteRunsAfterTypedConfirmationInWorker(t *testing.T) {
	app, dir := createTestApp(t)
	target := filepath.Join(dir, "alpha.txt")
	_, cmd := app.runCommand(":pdel alpha.txt")
	if cmd != nil || app.state.ConfirmRequired != "DELETE" {
		t.Fatal("permanent delete did not request typed confirmation")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("DELETE")})
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("typing confirmation deleted the file before Enter: %v", err)
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("confirmed permanent delete did not return background work")
	}
	var mutation fileMutationMsg
	switch result := cmd().(type) {
	case tea.BatchMsg:
		for _, command := range result {
			if message, ok := command().(fileMutationMsg); ok {
				mutation = message
			}
		}
	case fileMutationMsg:
		mutation = result
	default:
		t.Fatalf("unexpected confirmation result %T", result)
	}
	if mutation.Err != nil || mutation.Action != "Permanently deleted" {
		t.Fatalf("permanent deletion result: %+v", mutation)
	}
	app.Update(mutation)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("confirmed file remains: %v", err)
	}
}

func TestDoubleDTrashWaitsForConfirmationAndCanBeUndone(t *testing.T) {
	setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	target := filepath.Join(dir, "alpha.txt")
	app.state.Files = []models.FileInfo{{Name: "alpha.txt"}}
	app.state.Cursor = 0
	pressD := func() {
		t.Helper()
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	}
	pressD()
	pressD()
	if app.state.ConfirmAction == "" {
		t.Fatal("dd did not ask for trash confirmation")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("dd moved the file before confirmation: %v", err)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if _, err := os.Stat(target); err != nil || app.state.ConfirmAction != "" {
		t.Fatalf("canceling dd changed the file or left confirmation active: err=%v action=%q", err, app.state.ConfirmAction)
	}

	pressD()
	pressD()
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("confirmed dd did not start background trash work")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("confirmed dd ran filesystem work before its worker: %v", err)
	}
	mutation, ok := cmd().(fileMutationMsg)
	if !ok || mutation.Err != nil {
		t.Fatalf("confirmed dd result = %#v", mutation)
	}
	app.Update(mutation)
	if _, err := os.Stat(target); !os.IsNotExist(err) || len(app.undoHistory) != 1 {
		t.Fatalf("confirmed dd did not trash an undoable file: stat=%v undo=%d mutation=%+v", err, len(app.undoHistory), mutation)
	}
	model, undoCmd := app.runCommand(":undo")
	app = model.(*App)
	if undoCmd == nil {
		t.Fatal("undo after dd returned no worker")
	}
	undo, ok := undoCmd().(fileMutationMsg)
	if !ok || undo.Err != nil {
		t.Fatalf("undo after dd = %#v", undo)
	}
	app.Update(undo)
	if data, err := os.ReadFile(target); err != nil || string(data) != "alpha content" {
		t.Fatalf("undo after dd restored %q, %v", data, err)
	}
}
