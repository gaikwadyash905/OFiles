package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/file_explorer/internal/models"
)

// Shared colors and styles for the UI.
var (
	subtle    = lipgloss.AdaptiveColor{Light: "#D9DCCF", Dark: "#383838"}
	highlight = lipgloss.AdaptiveColor{Light: "#874BFD", Dark: "#7D56F4"}
	special   = lipgloss.AdaptiveColor{Light: "#43BF6D", Dark: "#73F59F"}
	text      = lipgloss.AdaptiveColor{Light: "#333333", Dark: "#CCCCCC"}

	borderStyle = lipgloss.NewStyle().Foreground(subtle)
	cellStyle   = lipgloss.NewStyle().Padding(0, 1).Foreground(text)
)

func renderFzfPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	height := 10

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

	return popupStyle.Render(b.String())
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
		}

		pct := 0.0
		if job.Total > 0 {
			pct = float64(job.Completed) / float64(job.Total)
		}
		barWidth := 20
		filled := int(pct * float64(barWidth))
		if filled > barWidth {
			filled = barWidth
		}

		bar := lipgloss.NewStyle().Foreground(highlight).Render(strings.Repeat("█", filled))
		empty := lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("░", barWidth-filled))

		jobLine := fmt.Sprintf(
			"[%s] %s %d/%d files: %s%s %d%%",
			lipgloss.NewStyle().Foreground(statusColor).Render(statusText),
			job.Action,
			job.Completed,
			job.Total,
			bar,
			empty,
			int(pct*100),
		)
		b.WriteString(jobLine + "\n")
		if job.Error != "" {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5555")).Render("  Err: "+job.Error) + "\n")
		}
	}

	return boxStyle.Render(b.String())
}

func renderFavouritesPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	height := 10

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(" Favourites (Enter to jump, m to unmark, Esc/F to close)\n\n")

	if len(state.Favourites) == 0 {
		b.WriteString("   (No favourites yet)\n")
		return popupStyle.Render(b.String())
	}

	start := 0
	if state.FavCursor >= 6 {
		start = state.FavCursor - 5
	}
	end := start + 6
	if end > len(state.Favourites) {
		end = len(state.Favourites)
	}

	for i := start; i < end; i++ {
		res := state.Favourites[i]
		if i == state.FavCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + res))
		} else {
			b.WriteString(cellStyle.Render("   " + res))
		}
		b.WriteString("\n")
	}

	return popupStyle.Render(b.String())
}

func renderMountsPopup(state models.UIState) string {
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	height := 12

	popupStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(" Mounted drives (Enter to jump, Esc/D to close)\n\n")

	if len(state.Mounts) == 0 {
		b.WriteString("   (No mounts found)\n")
		return popupStyle.Render(b.String())
	}

	start := 0
	if state.MountCursor >= 8 {
		start = state.MountCursor - 7
	}
	end := start + 8
	if end > len(state.Mounts) {
		end = len(state.Mounts)
	}

	for i := start; i < end; i++ {
		res := state.Mounts[i]
		if i == state.MountCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + res))
		} else {
			b.WriteString(cellStyle.Render("   " + res))
		}
		b.WriteString("\n")
	}

	return popupStyle.Render(b.String())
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
