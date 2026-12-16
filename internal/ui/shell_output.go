package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

type outputGeometry struct {
	Width, Height, ContentWidth, Rows, Padding int
	Border, Title, Command, Footer             bool
}

func shellOutputGeometry(state models.UIState) outputGeometry {
	width, height := state.Width, state.Height
	if width < 1 {
		width = 80
	}
	if height < 1 {
		height = 24
	}
	if width >= 60 {
		width -= 4
	}
	if height >= 16 {
		height -= 4
	}
	g := outputGeometry{Width: width, Height: height}
	frame := 0
	if width >= 8 && height >= 4 {
		g.Border = true
		frame = 2
		g.Padding = 1
		if width >= 60 {
			g.Padding = 2
		}
	}
	g.ContentWidth = max(1, width-frame-2*g.Padding)
	contentHeight := height - frame
	g.Title, g.Footer = contentHeight >= 3, contentHeight >= 3
	g.Command = contentHeight >= 5 && state.ShellCommand != ""
	g.Rows = contentHeight
	for _, visible := range []bool{g.Title, g.Command, g.Footer} {
		if visible {
			g.Rows--
		}
	}
	g.Rows = max(1, g.Rows)
	return g
}

func shellOutputRows(state models.UIState) []string {
	output := state.ShellOutput
	if output == "" {
		output = "(no output)"
	}
	output = strings.ReplaceAll(output, "\r\n", "\n")
	output = strings.ReplaceAll(output, "\t", "    ")
	output = strings.TrimSuffix(output, "\n")
	return strings.Split(ansi.Hardwrap(safeTerminalOutput(output), shellOutputGeometry(state).ContentWidth, true), "\n")
}

func (a *App) clampShellOutputOffset() {
	last := max(0, len(shellOutputRows(a.state))-shellOutputGeometry(a.state).Rows)
	a.state.ShellOutputOffset = max(0, min(a.state.ShellOutputOffset, last))
}

func (a *App) scrollShellOutput(delta int) {
	a.state.ShellOutputOffset += delta
	a.clampShellOutputOffset()
}
