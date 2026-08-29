package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func renderFzfPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	height := 10

	titleStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("fuzzy_finder")

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(fmt.Sprintf(" > %s\n\n", state.FzfQuery))

	start := 0
	if state.FzfCursor >= 6 {
		start = state.FzfCursor - 5
	}
	end := start + 6
	if end > len(state.FzfResults) {
		end = len(state.FzfResults)
	}

	for i := start; i < end; i++ {
		res := state.FzfResults[i]
		if i == state.FzfCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + res))
		} else {
			b.WriteString(cellStyle.Render("   " + res))
		}
		b.WriteString("\n")
	}

	popup := popupStyle.Render(b.String())
	return lipgloss.JoinVertical(lipgloss.Top, title, popup)
}

func renderJobQueuePopup(state models.UIState) string {
	width := 60
	height := 15
	if state.Width < width {
		width = state.Width - 4
	}
	if state.Height < height {
		height = state.Height - 4
	}

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Padding(1, 2).
		Width(width).
		Height(height)

	var b strings.Builder
	title := lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Job Queue (Ctrl+J to hide)")
	b.WriteString(title + "\n\n")

	if len(state.Jobs) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(subtle).Render("No active jobs."))
		return boxStyle.Render(b.String())
	}

	for i := len(state.Jobs) - 1; i >= 0; i-- {
		job := state.Jobs[i]
		statusColor := subtle
		statusText := "Running"
		if job.Status == models.JobStatusCompleted {
			statusColor = special
			statusText = "Completed"
		} else if job.Status == models.JobStatusFailed {
			statusColor = lipgloss.AdaptiveColor{Light: "#FF5555", Dark: "#FF5555"}
			statusText = "Failed"
		}

		pct := 0.0
		if job.TotalBytes > 0 && job.BytesProcessed > 0 {
			pct = float64(job.BytesProcessed) / float64(job.TotalBytes)
		} else if job.Total > 0 {
			pct = float64(job.Completed) / float64(job.Total)
		}
		barWidth := 20
		filled := int(pct * float64(barWidth))
		if filled > barWidth {
			filled = barWidth
		}

		bar := lipgloss.NewStyle().Foreground(highlight).Render(strings.Repeat("█", filled))
		empty := lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("░", barWidth-filled))
		throughput := formatThroughput(job.SpeedBytesPerSec)
		eta := formatETA(job.ETASeconds)
		currentFile := truncate(filepath.Base(job.CurrentFile), 32)
		if currentFile == "" {
			currentFile = "idle"
		}

		jobLine := fmt.Sprintf(
			"[%s] %s %d/%d files: %s%s %d%% %s ETA %s %s",
			lipgloss.NewStyle().Foreground(statusColor).Render(statusText),
			job.Action,
			job.Completed,
			job.Total,
			bar,
			empty,
			int(pct*100),
			throughput,
			eta,
			currentFile,
		)
		b.WriteString(jobLine + "\n")
		if job.Error != "" {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5555")).Render("  Err: "+job.Error) + "\n")
		}
		if len(job.Warnings) > 0 {
			b.WriteString(lipgloss.NewStyle().Foreground(subtle).Render("  Note: "+job.Warnings[len(job.Warnings)-1]) + "\n")
		}
	}

	return boxStyle.Render(b.String())
}

func renderShellOutputPopup(state models.UIState) string {
	width := state.Width - 6
	if width < 40 {
		width = 40
	}
	height := state.Height - 6
	if height < 12 {
		height = 12
	}

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Padding(1, 2).
		Width(width).
		Height(height)

	var b strings.Builder
	title := lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Command Output")
	b.WriteString(title + "\n")
	if state.ShellCommand != "" {
		b.WriteString(lipgloss.NewStyle().Foreground(subtle).Render("$ "+state.ShellCommand) + "\n\n")
	} else {
		b.WriteString("\n")
	}

	contentHeight := height - 6
	if contentHeight < 1 {
		contentHeight = 1
	}
	lines := strings.Split(strings.ReplaceAll(state.ShellOutput, "\r\n", "\n"), "\n")
	if len(lines) > contentHeight {
		lines = lines[len(lines)-contentHeight:]
	}
	for _, line := range lines {
		b.WriteString(truncate(line, width-4) + "\n")
	}
	if state.ShellOutput == "" {
		b.WriteString(lipgloss.NewStyle().Foreground(subtle).Render("(no output)"))
		b.WriteString("\n")
	}

	b.WriteString("\nPress ENTER or type command to continue")
	return boxStyle.Render(b.String())
}

func renderFavouritesPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	list := state.Favourites
	if state.FavouritesSearch || state.FavouritesQuery != "" {
		list = state.FavouritesFiltered
	}
	baseLines := 3
	if state.FavouritesSearch {
		baseLines = 4
	}
	height := baseLines + len(list) + 2
	if height < 8 {
		height = 8
	}
	if state.Height > 0 && height > state.Height-4 {
		height = state.Height - 4
	}

	titleStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("favourites")

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(" Enter to jump, m to unmark, / search, Esc/F to close\n")
	if state.FavouritesSearch {
		b.WriteString(fmt.Sprintf(" /%s\n\n", state.FavouritesQuery))
	} else {
		b.WriteString("\n")
	}

	if len(list) == 0 {
		b.WriteString("   (No favourites yet)\n")
		popup := popupStyle.Render(b.String())
		return lipgloss.JoinVertical(lipgloss.Top, title, popup)
	}

	maxVisible := height - baseLines - 1
	start := 0
	if maxVisible > 0 && len(list) > maxVisible {
		if state.FavCursor >= maxVisible {
			start = state.FavCursor - maxVisible + 1
		}
	}
	end := start + len(list)
	if maxVisible > 0 && len(list) > maxVisible {
		end = start + maxVisible
	}
	if end > len(list) {
		end = len(list)
	}

	for i := start; i < end; i++ {
		res := list[i]
		if i == state.FavCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + res))
		} else {
			b.WriteString(cellStyle.Render("   " + res))
		}
		b.WriteString("\n")
	}

	popup := popupStyle.Render(b.String())
	return lipgloss.JoinVertical(lipgloss.Top, title, popup)
}

func renderMountsPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	list := state.Mounts
	if state.MountsSearch || state.MountsQuery != "" {
		list = state.MountsFiltered
	}
	baseLines := 3
	if state.MountsSearch {
		baseLines = 4
	}
	height := baseLines + len(list) + 2
	if height < 8 {
		height = 8
	}
	if state.Height > 0 && height > state.Height-4 {
		height = state.Height - 4
	}

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(" Mounted drives (Enter to jump, / search, Esc/D to close)\n")
	if state.MountsSearch {
		b.WriteString(fmt.Sprintf(" /%s\n\n", state.MountsQuery))
	} else {
		b.WriteString("\n")
	}

	if len(list) == 0 {
		b.WriteString("   (No mounts found)\n")
		return popupStyle.Render(b.String())
	}

	maxVisible := height - baseLines - 1
	start := 0
	if maxVisible > 0 && len(list) > maxVisible {
		if state.MountCursor >= maxVisible {
			start = state.MountCursor - maxVisible + 1
		}
	}
	end := start + len(list)
	if maxVisible > 0 && len(list) > maxVisible {
		end = start + maxVisible
	}
	if end > len(list) {
		end = len(list)
	}

	for i := start; i < end; i++ {
		res := list[i]
		if i == state.MountCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + res))
		} else {
			b.WriteString(cellStyle.Render("   " + res))
		}
		b.WriteString("\n")
	}

	return popupStyle.Render(b.String())
}

func renderGitConflictPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 52 {
		width = 52
	}
	height := 12
	if state.Height > 0 && state.Height-6 < height {
		height = state.Height - 6
	}
	if height < 10 {
		height = 10
	}

	titleStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("git conflicts")

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height).
		Padding(1, 2)

	var b strings.Builder
	b.WriteString(" Enter to jump, Esc to close\n\n")
	if len(state.GitConflicts) == 0 {
		b.WriteString("   No conflicts detected\n")
		return lipgloss.JoinVertical(lipgloss.Top, title, popupStyle.Render(b.String()))
	}
	start := 0
	if state.GitConflictCursor >= 6 {
		start = state.GitConflictCursor - 5
	}
	end := start + 6
	if end > len(state.GitConflicts) {
		end = len(state.GitConflicts)
	}
	for i := start; i < end; i++ {
		entry := state.GitConflicts[i]
		if i == state.GitConflictCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + entry))
		} else {
			b.WriteString(cellStyle.Render("   " + entry))
		}
		b.WriteString("\n")
	}
	return lipgloss.JoinVertical(lipgloss.Top, title, popupStyle.Render(b.String()))
}

func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%c", float64(size)/float64(div), "KMGTPE"[exp])
}

func formatThroughput(bytesPerSec float64) string {
	if bytesPerSec <= 0 {
		return "0 B/s"
	}
	return formatSize(int64(bytesPerSec)) + "/s"
}

func formatETA(seconds int64) string {
	if seconds <= 0 {
		return "0s"
	}
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	mins := seconds / 60
	secs := seconds % 60
	if mins < 60 {
		return fmt.Sprintf("%dm%02ds", mins, secs)
	}
	hours := mins / 60
	mins = mins % 60
	return fmt.Sprintf("%dh%02dm", hours, mins)
}

func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	// Use rune slice to handle multi-byte characters correctly.
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen == 1 {
		return "…"
	}
	return string(r[:maxLen-1]) + "…"
}


func renderKeyHelpOverlay(state models.UIState, hints KeyHints, leaderAction string) string {
	base := renderMillerLayout(state, hints)

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Keyboard Help") + "\n\n")
	b.WriteString(fmt.Sprintf("Move: %s / %s  |  History: %s back, %s forward\n", hints.Up, hints.Down, hints.Back, hints.Forward))
	b.WriteString(fmt.Sprintf("Open: %s command, %s search, %s preview, %s jobs\n", hints.CommandMode, hints.SearchMode, hints.Preview, hints.JobQueue))
	b.WriteString(fmt.Sprintf("Files: %s stage, %s paste, %s new, %s repeat\n", hints.Stage, hints.Paste, hints.NewItem, hints.Repeat))
	b.WriteString(fmt.Sprintf("Git: %s open, %s conflicts, :gs status, :gbr branches\n", hints.OpenExternal, hints.GitConflicts))
	b.WriteString(fmt.Sprintf("Views: %s favourites, %s mounts, %s help\n", hints.ToggleFavs, hints.Mounts, hints.Help))
	b.WriteString(fmt.Sprintf("Leader: %s m set mark, %s ' jump mark\n", hints.Leader, hints.Leader))
	b.WriteString("Counts: type a number before an action to repeat it\n")
	if leaderAction != "" {
		b.WriteString("\nLeader state: " + leaderAction + "\n")
	}
	b.WriteString("\nPress ? again or Esc to close")

	return lipgloss.JoinVertical(lipgloss.Left, base, b.String())
}

func renderCommandPaletteOverlay(state models.UIState, hints KeyHints) string {
	width := state.Width / 2
	if width < 50 {
		width = 50
	}
	height := 15

	titleStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("🎯 Command Palette (ctrl+p)")

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height).
		Padding(1, 2)

	var b strings.Builder
	b.WriteString(fmt.Sprintf(" > %s\n\n", state.PaletteQuery))

	if len(state.PaletteResults) == 0 {
		b.WriteString(cellStyle.Render("No commands match"))
	} else {
		start := 0
		if state.PaletteCursor >= 8 {
			start = state.PaletteCursor - 7
		}
		end := start + 8
		if end > len(state.PaletteResults) {
			end = len(state.PaletteResults)
		}

		for i := start; i < end; i++ {
			name := state.PaletteResults[i]
			cmd, ok := GetCommandMetadata(name)
			if !ok {
				cmd = CommandMetadata{Name: name, Description: ""}
			}
			usage := ""
			if state.CommandUsageHistory != nil && state.CommandUsageHistory[name] > 0 {
				usage = fmt.Sprintf(" [used %d times]", state.CommandUsageHistory[name])
			}

			line := fmt.Sprintf("%-20s %s%s", cmd.Name, cmd.Description, usage)
			if i == state.PaletteCursor {
				b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render("❯ " + line))
			} else {
				b.WriteString(cellStyle.Render("  " + line))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString(fmt.Sprintf("\n%s/%s ↑/↓  %s enter  %s esc", hints.Up, hints.Down, hints.Enter, hints.Esc))

	return lipgloss.JoinVertical(lipgloss.Center, title, popupStyle.Render(b.String()))
}

func renderMacroRecordingPrompt(state models.UIState) string {
	width := state.Width / 3
	if width < 40 {
		width = 40
	}

	titleStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("🔴 Record Macro")

	promptStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Padding(1, 2)

	var b strings.Builder
	b.WriteString(state.Message + "\n")
	b.WriteString(fmt.Sprintf("> %s_\n", state.MacroRecordingInput))
	b.WriteString("\nEnter name, then type commands\n")
	b.WriteString("Press enter to start, esc to cancel")

	return lipgloss.JoinVertical(lipgloss.Center, title, promptStyle.Render(b.String()))
}

func renderMacroPlayOverlay(state models.UIState, hints KeyHints) string {
	width := state.Width / 2
	if width < 50 {
		width = 50
	}
	height := 15

	titleStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("▶ Play Macro")

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height).
		Padding(1, 2)

	var b strings.Builder
	b.WriteString(fmt.Sprintf(" > %s\n\n", state.MacroPlayQuery))

	if len(state.MacroPlayResults) == 0 {
		b.WriteString(cellStyle.Render("No macros match"))
	} else {
		start := 0
		if state.MacroPlayCursor >= 8 {
			start = state.MacroPlayCursor - 7
		}
		end := start + 8
		if end > len(state.MacroPlayResults) {
			end = len(state.MacroPlayResults)
		}

		for i := start; i < end; i++ {
			name := state.MacroPlayResults[i]
			
			if i == state.MacroPlayCursor {
				b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render("❯ " + name))
			} else {
				b.WriteString(cellStyle.Render("  " + name))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString(fmt.Sprintf("\n%s/%s ↑/↓  %s enter  %s esc", hints.Up, hints.Down, hints.Enter, hints.Esc))

	return lipgloss.JoinVertical(lipgloss.Center, title, popupStyle.Render(b.String()))
}
