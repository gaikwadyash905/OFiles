package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestYankPathAndFilenameCopyToClipboard(t *testing.T) {
	original := copyClipboardText
	t.Cleanup(func() { copyClipboardText = original })
	var copied []string
	copyClipboardText = func(_ context.Context, text string) error {
		copied = append(copied, text)
		return nil
	}

	app, dir := createTestApp(t)
	for i, file := range app.state.Files {
		if file.Name == "alpha.txt" {
			app.state.Cursor = i
			break
		}
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	_, copyPath := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if copyPath == nil {
		t.Fatal("y p did not start clipboard copy")
	}
	_, msg := app.Update(copyPath())
	if msg != nil || app.state.Message != "Copied path to clipboard" {
		t.Fatalf("path copy feedback = %q, cmd=%v", app.state.Message, msg != nil)
	}

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	_, copyName := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if copyName == nil {
		t.Fatal("y n did not start clipboard copy")
	}
	app.Update(copyName())
	if want := []string{filepath.Join(dir, "alpha.txt"), "alpha.txt"}; len(copied) != len(want) || copied[0] != want[0] || copied[1] != want[1] {
		t.Fatalf("copied values = %q, want %q", copied, want)
	}
}

func TestClipboardFailureKeepsSelectedPathVisible(t *testing.T) {
	message := clipboardFeedback(clipboardCopyMsg{
		Kind: "path", Text: "some/file.txt", Err: errors.New("no helper"),
	})
	if !strings.Contains(message, "Clipboard unavailable") || !strings.Contains(message, "no helper") || !strings.Contains(message, "some/file.txt") {
		t.Fatalf("clipboard failure feedback = %q", message)
	}
}

func TestCopyDiagnosticsCommandCopiesPathFreeTerminalContext(t *testing.T) {
	original := copyClipboardText
	t.Cleanup(func() { copyClipboardText = original })
	var copied string
	copyClipboardText = func(_ context.Context, text string) error {
		copied = text
		return nil
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("TERM_PROGRAM", "TestTerminal")
	t.Setenv("TMUX", "/private/session/socket,1,2")
	t.Setenv("STY", "")

	app, dir := createTestApp(t)
	app.state.Width, app.state.Height = 120, 40
	app.state.Mode = models.ModeSearch
	app.state.MinimalChrome = true
	_, cmd := app.runCommand("copy-diagnostics")
	if cmd == nil {
		t.Fatal("copy-diagnostics did not start a clipboard command")
	}
	app.Update(cmd())
	for _, want := range []string{
		"TERM: xterm-256color", "COLORTERM: truecolor", "TERM_PROGRAM: TestTerminal",
		"Multiplexer: tmux", "Terminal size: 120x40", "Input mode: search", "minimal_chrome: true",
	} {
		if !strings.Contains(copied, want) {
			t.Errorf("diagnostics omitted %q: %q", want, copied)
		}
	}
	if strings.Contains(copied, dir) || strings.Contains(copied, "socket") {
		t.Fatalf("diagnostics exposed a path or multiplexer socket: %q", copied)
	}
	if app.state.Message != "Copied terminal diagnostics to clipboard" {
		t.Fatalf("copy feedback = %q", app.state.Message)
	}
}

func TestCopyDiagnosticsShowsFullReportWhenClipboardIsUnavailable(t *testing.T) {
	original := copyClipboardText
	t.Cleanup(func() { copyClipboardText = original })
	copyClipboardText = func(context.Context, string) error { return errors.New("no clipboard helper") }
	t.Setenv("TERM", "screen-256color")
	t.Setenv("TMUX", "")
	t.Setenv("STY", "screen-session")

	app, _ := createTestApp(t)
	app.state.Width, app.state.Height = 80, 24
	app.state.Mode = models.ModeCommand
	_, cmd := app.runCommand("copy-diagnostics")
	app.Update(cmd())
	if app.state.Mode != models.ModeShellOutput {
		t.Fatalf("clipboard failure mode = %v, want full-screen report", app.state.Mode)
	}
	for _, want := range []string{"Clipboard unavailable", "TERM: screen-256color", "Multiplexer: screen", "Input mode: command", "Terminal size: 80x24"} {
		if !strings.Contains(app.View(), want) {
			t.Errorf("fallback report omitted %q: %q", want, app.View())
		}
	}
}
