package ui

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

type clipboardCopyMsg struct {
	Sequence uint64
	Kind     string
	Text     string
	Err      error
}

var copyClipboardText = util.CopyToClipboard

func terminalDiagnostics(state models.UIState) string {
	value := func(name string) string {
		value := strings.TrimSpace(os.Getenv(name))
		if value == "" {
			return "(unset)"
		}
		return truncate(safeTerminalText(value), 80)
	}
	multiplexer := "none"
	if os.Getenv("TMUX") != "" {
		multiplexer = "tmux"
	} else if os.Getenv("STY") != "" {
		multiplexer = "screen"
	}
	mode := "normal"
	switch state.Mode {
	case models.ModeCommand:
		mode = "command"
	case models.ModeSearch:
		mode = "search"
	}
	return strings.Join([]string{
		"OFiles terminal diagnostics",
		"OS: " + runtime.GOOS,
		"TERM: " + value("TERM"),
		"COLORTERM: " + value("COLORTERM"),
		"TERM_PROGRAM: " + value("TERM_PROGRAM"),
		"Multiplexer: " + multiplexer,
		fmt.Sprintf("Terminal size: %dx%d", state.Width, state.Height),
		"Input mode: " + mode,
		fmt.Sprintf("minimal_chrome: %t", state.MinimalChrome),
	}, "\n")
}

func (a *App) copyToClipboard(kind, text string) tea.Cmd {
	if a.clipboardCancel != nil {
		a.clipboardCancel()
	}
	a.clipboardSequence++
	sequence := a.clipboardSequence
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	a.clipboardCancel = cancel
	a.state.Message = "Copying " + kind + " to clipboard…"
	return func() tea.Msg {
		defer cancel()
		return clipboardCopyMsg{Sequence: sequence, Kind: kind, Text: text, Err: copyClipboardText(ctx, text)}
	}
}

func clipboardFeedback(message clipboardCopyMsg) string {
	if message.Err != nil {
		return fmt.Sprintf("Clipboard unavailable (%s); %s: %s", safeTerminalText(message.Err.Error()), message.Kind, safeTerminalText(message.Text))
	}
	return "Copied " + message.Kind + " to clipboard"
}
