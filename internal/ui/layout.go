package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/search"
)

func constrainPopup(rendered string, state models.UIState) string {
	// Every view passes through here, so user data, filesystem names, and
	// subprocess output share one final terminal-control safety boundary.
	rendered = safeTerminalOutput(rendered)
	if state.Width > 0 {
		rendered = lipgloss.NewStyle().MaxWidth(state.Width).Render(rendered)
	}
	if state.Height > 0 {
		rendered = lipgloss.NewStyle().MaxHeight(state.Height).Render(rendered)
	}
	return rendered
}

func confirmationDetailLines(state models.UIState) []string {
	width := state.Width
	if width < 1 {
		width = 80
	}
	popupWidth := min(72, width-4)
	if popupWidth < 1 {
		popupWidth = width
	}
	contentWidth := max(1, popupWidth-6)
	lines := []string{}
	for _, detail := range state.ConfirmDetails {
		lines = append(lines, strings.Split(ansi.Hardwrap(safeTerminalText(detail), contentWidth, true), "\n")...)
	}
	return lines
}

func confirmationDetailRows(state models.UIState) int {
	height := state.Height
	if height <= 0 {
		height = 24
	}
	return max(1, min(10, height-10))
}

func renderConfirmationPopup(state models.UIState) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	width, height := state.Width, state.Height
	if width < 1 {
		width = 80
	}
	if height < 1 {
		height = 24
	}
	popupWidth := min(72, width-4)
	if popupWidth < 1 {
		popupWidth = width
	}
	contentWidth := max(1, popupWidth-6)
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Confirm operation"),
		lipgloss.NewStyle().Width(contentWidth).Bold(true).Render(safeTerminalText(state.ConfirmAction)),
	}
	if len(state.ConfirmDetails) > 0 {
		details := confirmationDetailLines(state)
		rows := confirmationDetailRows(state)
		start := max(0, min(state.ConfirmOffset, max(0, len(details)-rows)))
		end := min(len(details), start+rows)
		lines = append(lines, details[start:end]...)
		lines = append(lines, fmt.Sprintf("%d-%d/%d lines · ↑/↓ scroll · Home/End", start+1, end, len(details)))
	}

	if state.ConfirmRequired != "" {
		lines = append(lines, "Type exactly: "+safeTerminalText(state.ConfirmRequired))
		lines = append(lines, "> "+safeTerminalText(state.ConfirmInput))
	} else {
		lines = append(lines, "Enter: confirm")
	}
	lines = append(lines, "Esc: cancel")
	popup := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(lipgloss.Color(colorRed)).
		Width(contentWidth).
		Padding(1, 2).
		Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, popup)
}

func renderFzfPopup(state models.UIState, hints KeyHints) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	if state.Width > 8 && width > state.Width-4 {
		width = state.Width - 4
	}
	height := 10
	if state.Height > 0 && height+5 > state.Height {
		height = max(2, state.Height-5)
	}
	visibleRows := 6
	if state.Height > 0 && state.Height < 17 {
		visibleRows = max(1, height-4)
	}

	titleStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	titleText := "fuzzy_finder · current folder"
	if state.FzfRecursive {
		titleText = "find · current tree"
		if state.FzfProject {
			titleText = "find · project"
		}
		if state.FzfIncludeIgnored {
			titleText += " · all paths"
		}
	}
	title := titleStyle.Render(titleText)

	popupStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(fmt.Sprintf(" > %s\n", safeTerminalText(state.FzfQuery)))
	if visibleRows == 6 {
		b.WriteString("\n")
	}
	if state.FzfLoading {
		if state.FzfRecursive {
			b.WriteString("   Scanning files…\n")
		} else {
			b.WriteString("   Indexing current folder…\n")
		}
	} else if len(state.FzfResults) == 0 {
		b.WriteString("   No matches\n")
	}

	start := 0
	if state.FzfCursor >= visibleRows {
		start = state.FzfCursor - visibleRows + 1
	}
	end := start + visibleRows
	if end > len(state.FzfResults) {
		end = len(state.FzfResults)
	}

	for i := start; i < end; i++ {
		res := safeTerminalText(state.FzfResults[i])
		maxRunes := max(1, width-7)
		if len([]rune(res)) > maxRunes {
			runes := []rune(res)
			res = "…"
			if maxRunes > 1 {
				res += string(runes[len(runes)-(maxRunes-1):])
			}
		}
		res = renderFuzzyMatchText(res, state.FzfQuery, i == state.FzfCursor)
		prefixStyle := cellStyle.Copy().Padding(0)
		prefix := "   "
		if i == state.FzfCursor {
			prefixStyle = prefixStyle.Foreground(highlight).Bold(true)
			prefix = " > "
		}
		b.WriteString(" " + prefixStyle.Render(prefix) + res + " ")
		b.WriteString("\n")
	}
	if !state.FzfLoading && len(state.FzfResults) > 0 {
		label := searchMatchCount(state.FzfMatchCount)
		if state.FzfMatchCount > len(state.FzfResults) {
			label += fmt.Sprintf(" · top %d shown", len(state.FzfResults))
		}
		if state.FzfTruncated {
			label += " · scan limit reached"
		}
		b.WriteString("\n   " + label)
	}
	navigationHint := fmt.Sprintf("%s/%s move · enter select · esc close", hints.FinderUp, hints.FinderDown)
	b.WriteString("\n   " + ansi.Truncate(safeTerminalText(navigationHint), max(1, width-4), "…"))

	popup := popupStyle.Render(b.String())
	return lipgloss.JoinVertical(lipgloss.Top, title, popup)
}

func renderFuzzyMatchText(value, query string, selected bool) string {
	runes := []rune(value)
	positions := search.FuzzyMatchPositions(value, query)
	matched := make([]bool, len(runes))
	for _, position := range positions {
		if position >= 0 && position < len(matched) {
			matched[position] = true
		}
	}
	baseStyle := cellStyle.Copy().Padding(0)
	matchStyle := baseStyle.Copy().Foreground(highlight).Bold(true)
	if selected {
		baseStyle = baseStyle.Foreground(highlight).Bold(true)
		matchStyle = baseStyle.Copy().Foreground(lipgloss.Color(colorGreen)).Underline(true)
	}

	var rendered strings.Builder
	for start := 0; start < len(runes); {
		end := start + 1
		for end < len(runes) && matched[end] == matched[start] {
			end++
		}
		segment := string(runes[start:end])
		if matched[start] {
			rendered.WriteString(matchStyle.Render(segment))
		} else {
			rendered.WriteString(baseStyle.Render(segment))
		}
		start = end
	}
	return rendered.String()
}

func renderJobQueuePopup(state models.UIState) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	width := 60
	height := 15
	if state.Width < width {
		width = state.Width - 4
	}
	if state.Height < height {
		height = state.Height - 4
	}

	boxStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Padding(1, 2).
		Width(width).
		Height(height)

	var b strings.Builder
	title := lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Job Queue · j/k select · x stop · r retry · c clear finished · Esc close")
	b.WriteString(title + "\n\n")

	if len(state.Jobs) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(subtle).Render("No active jobs."))
		return boxStyle.Render(b.String())
	}

	visible := max(1, height-6)
	start := max(0, state.JobCursor-visible+1)
	for row := start; row < len(state.Jobs) && row < start+visible; row++ {
		i := len(state.Jobs) - 1 - row
		job := state.Jobs[i]
		statusColor := subtle
		statusText := "Running"
		if job.Status == models.JobStatusCompleted {
			statusColor = special
			statusText = "Completed"
		} else if job.Status == models.JobStatusFailed {
			statusColor = failedJobStatusColor()
			statusText = "Failed"
		} else if job.Status == models.JobStatusCanceling {
			statusText = "Stopping"
		} else if job.Status == models.JobStatusCanceled {
			statusText = "Canceled"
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
		currentFile := truncate(safeTerminalText(filepath.Base(job.CurrentFile)), 32)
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
		if row == state.JobCursor {
			jobLine = "> " + jobLine
		} else {
			jobLine = "  " + jobLine
		}
		b.WriteString(jobLine + "\n")
		if job.Retryable > 0 {
			b.WriteString(lipgloss.NewStyle().Foreground(highlight).Render(fmt.Sprintf("  %d unfinished · press r to retry", job.Retryable)) + "\n")
		}
		if job.Error != "" {
			b.WriteString(errorStyle.Render("  Err: "+safeTerminalText(job.Error)) + "\n")
		}
		if len(job.Warnings) > 0 {
			b.WriteString(lipgloss.NewStyle().Foreground(subtle).Render("  Note: "+safeTerminalText(job.Warnings[len(job.Warnings)-1])) + "\n")
		}
	}

	return boxStyle.Render(b.String())
}

func failedJobStatusColor() lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Light: colorRed, Dark: colorRed}
}

func renderShellOutputPopup(state models.UIState, hints KeyHints) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	if hints.Enter == "" {
		hints = DefaultKeyHints()
	}
	g := shellOutputGeometry(state)
	rows := shellOutputRows(state)
	start := max(0, min(state.ShellOutputOffset, max(0, len(rows)-g.Rows)))
	end := min(len(rows), start+g.Rows)
	lines := make([]string, 0, g.Height)
	if g.Title {
		title := fmt.Sprintf("Command Output  %d-%d/%d", start+1, end, len(rows))
		if state.ShellCommand == ":reload-config" {
			title = fmt.Sprintf("Configuration error  %d-%d/%d", start+1, end, len(rows))
		}
		lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(highlight).Render(truncate(title, g.ContentWidth)))
	}
	if g.Command {
		lines = append(lines, lipgloss.NewStyle().Foreground(subtle).Render(truncate("$ "+safeTerminalText(state.ShellCommand), g.ContentWidth)))
	}
	for _, row := range rows[start:end] {
		lines = append(lines, row+"\x1b[0m")
	}
	for i := end - start; i < g.Rows; i++ {
		lines = append(lines, "")
	}
	if g.Footer {
		footer := hints.Enter + "/" + hints.Esc + " close • " + hints.Up + "/" + hints.Down + " scroll • pgup/pgdn page • home/end"
		lines = append(lines, lipgloss.NewStyle().Foreground(subtle).Render(truncate(footer, g.ContentWidth)))
	}
	frame := 0
	boxStyle := lipgloss.NewStyle()
	if g.Border {
		frame = 2
		boxStyle = boxStyle.Border(configuredBorder).BorderForeground(highlight)
	}
	return boxStyle.Padding(0, g.Padding).Width(g.Width - frame).Height(g.Height - frame).Render(strings.Join(lines, "\n"))
}

func renderFavouritesPopup(state models.UIState, configuredHints ...KeyHints) (rendered string) {
	hints := DefaultKeyHints()
	if len(configuredHints) > 0 {
		hints = configuredHints[0]
	}
	defer func() { rendered = constrainPopup(rendered, state) }()
	width := state.Width / 2
	if width < 40 {
		width = 40
	}
	list := state.Favourites
	if state.FavouritesSearch || state.FavouritesQuery != "" {
		list = state.FavouritesFiltered
	}
	baseLines := 4
	if state.FavouritesSearch {
		baseLines = 5
	}
	if state.LoadingDirectory {
		baseLines++
	}
	height := baseLines + len(list) + 2
	if height < 8 {
		height = 8
	}
	if state.Height > 0 && height > state.Height-4 {
		height = state.Height - 4
	}

	titleStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("favourites")

	popupStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(" " + hints.Enter + " jump · " + hints.Esc + " close\n")
	if state.FavouritesSearch {
		b.WriteString(" " + hints.FinderUp + "/" + hints.FinderDown + " select · ctrl+u clear\n")
	} else {
		b.WriteString(" " + hints.MarkFav + " remove · " + hints.SearchMode + " search · " + hints.Leader + "1-9 jump\n")
	}
	if state.LoadingDirectory {
		b.WriteString(" Loading directory…\n")
	}
	if state.FavouritesSearch {
		b.WriteString(fmt.Sprintf(" /%s\n\n", safeTerminalText(state.FavouritesQuery)))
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
		res := renderFuzzyMatchText(safeTerminalText(list[i]), state.FavouritesQuery, i == state.FavCursor)
		prefixStyle := cellStyle.Copy().Padding(0)
		prefix := "   "
		if i == state.FavCursor {
			prefixStyle = prefixStyle.Foreground(highlight).Bold(true)
			prefix = " > "
		}
		slot := indexOfString(state.Favourites, list[i]) + 1
		slotLabel := ""
		if slot > 0 && slot <= 9 {
			slotLabel = fmt.Sprintf("%d  ", slot)
		}
		b.WriteString(" " + prefixStyle.Render(prefix) + slotLabel + res + " ")
		b.WriteString("\n")
	}

	popup := popupStyle.Render(b.String())
	return lipgloss.JoinVertical(lipgloss.Top, title, popup)
}

func renderMountsPopup(state models.UIState, configuredHints ...KeyHints) (rendered string) {
	hints := DefaultKeyHints()
	if len(configuredHints) > 0 {
		hints = configuredHints[0]
	}
	defer func() { rendered = constrainPopup(rendered, state) }()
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
	if state.LoadingDirectory {
		baseLines++
	}
	height := baseLines + len(list) + 2
	if height < 8 {
		height = 8
	}
	if state.Height > 0 && height > state.Height-4 {
		height = state.Height - 4
	}

	popupStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Height(height)

	var b strings.Builder
	b.WriteString(" Mounted drives · " + hints.Enter + " jump · " + hints.Esc + " close\n")
	if state.LoadingDirectory {
		b.WriteString(" Loading directory…\n")
	}
	if state.MountsSearch {
		b.WriteString(fmt.Sprintf(" /%s\n\n", safeTerminalText(state.MountsQuery)))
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
		res := renderFuzzyMatchText(safeTerminalText(list[i]), state.MountsQuery, i == state.MountCursor)
		prefixStyle := cellStyle.Copy().Padding(0)
		prefix := "   "
		if i == state.MountCursor {
			prefixStyle = prefixStyle.Foreground(highlight).Bold(true)
			prefix = " > "
		}
		b.WriteString(" " + prefixStyle.Render(prefix) + res + " ")
		b.WriteString("\n")
	}

	return popupStyle.Render(b.String())
}

func renderGitConflictPopup(state models.UIState) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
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
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("git conflicts")

	popupStyle := lipgloss.NewStyle().
		Border(configuredBorder).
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
		entry := safeTerminalText(state.GitConflicts[i])
		if i == state.GitConflictCursor {
			b.WriteString(cellStyle.Copy().Foreground(highlight).Bold(true).Render(" > " + entry))
		} else {
			b.WriteString(cellStyle.Render("   " + entry))
		}
		b.WriteString("\n")
	}
	return lipgloss.JoinVertical(lipgloss.Top, title, popupStyle.Render(b.String()))
}

func renderGitChangesPopup(state models.UIState) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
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
	title := lipgloss.NewStyle().Border(configuredBorder).BorderForeground(highlight).Width(width).Align(lipgloss.Center).Render("git changes")
	popupStyle := lipgloss.NewStyle().Border(configuredBorder).BorderForeground(highlight).Width(width).Height(height).Padding(1, 2)
	var b strings.Builder
	b.WriteString(" Enter to jump, Esc to close\n\n")
	if len(state.GitChanges) == 0 {
		b.WriteString("   Working tree clean\n")
		return lipgloss.JoinVertical(lipgloss.Top, title, popupStyle.Render(b.String()))
	}
	start := 0
	if state.GitChangeCursor >= 6 {
		start = state.GitChangeCursor - 5
	}
	end := min(start+6, len(state.GitChanges))
	for i := start; i < end; i++ {
		change := state.GitChanges[i]
		entry := safeTerminalText(change.Path)
		prefix := "   "
		nameStyle := cellStyle.Copy().Padding(0)
		if i == state.GitChangeCursor {
			prefix = " > "
			nameStyle = nameStyle.Foreground(highlight).Bold(true)
		}
		b.WriteString(cellStyle.Copy().Padding(0).Foreground(highlight).Render(prefix))
		b.WriteString(renderGitChangeStatus(change.Status))
		b.WriteString(nameStyle.Render(" "+entry) + "\n")
	}
	return lipgloss.JoinVertical(lipgloss.Top, title, popupStyle.Render(b.String()))
}

func renderGitChangeStatus(status string) string {
	if len(status) != 2 {
		status = "??"
	}
	return " " + gitStatusColumnStyle(status[0], true).Render(string(status[0])) +
		gitStatusColumnStyle(status[1], false).Render(string(status[1])) + " "
}

func gitStatusColumnStyle(code byte, stagedColumn bool) lipgloss.Style {
	if code == ' ' {
		return cellStyle.Copy().Padding(0).Foreground(subtle)
	}
	if stagedColumn && code != '?' && code != '!' {
		return gitStagedStyle
	}
	switch code {
	case '?':
		return gitUntrackedStyle.Copy().Bold(true)
	case '!':
		return gitIgnoredStyle
	case 'U':
		return errorStyle.Copy().Bold(true)
	case 'A':
		return gitAddedStyle.Copy().Bold(true)
	case 'D':
		return gitDeletedStyle.Copy().Bold(true)
	case 'M', 'R', 'C', 'T':
		return gitModifiedStyle
	default:
		return cellStyle.Copy().Padding(0).Foreground(text)
	}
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
	return ansi.Truncate(s, maxLen, "…")
}

func renderKeyHelpOverlay(state models.UIState, hints KeyHints, leaderAction string) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	if state.Height > 0 && state.Height <= 20 {
		return renderCompactKeyHelp(state, hints, leaderAction)
	}

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Keyboard Help") + "\n\n")
	b.WriteString(fmt.Sprintf("Move: %s / %s  |  History: %s back, %s forward\n", hints.Up, hints.Down, hints.Back, hints.Forward))
	b.WriteString(fmt.Sprintf("Open: %s command, %s search, %s preview, %s jobs, %s refresh, %s reload config\n", hints.CommandMode, hints.SearchMode, hints.Preview, hints.JobQueue, hints.Refresh, hints.ReloadConfig))
	b.WriteString(fmt.Sprintf("Search: %s lowercase ignores case; uppercase matches case\n", hints.SearchMode))
	b.WriteString(fmt.Sprintf("Preview: %s scroll down, %s scroll up (counts supported)\n", hints.PreviewDown, hints.PreviewUp))
	b.WriteString(fmt.Sprintf("Find: %s current tree, g f project, %s command palette\n", hints.Find, hints.Palette))
	b.WriteString(fmt.Sprintf("Fuzzy results: %s up, %s down\n", hints.FinderUp, hints.FinderDown))
	b.WriteString(fmt.Sprintf("Files: %s stage, %s paste, %s new, %s repeat, %s undo\n", hints.Stage, hints.Paste, hints.NewItem, hints.Repeat, hints.Undo))
	b.WriteString("Yank: y y stage/copy, y m stage/move, y p absolute path, y n filename to clipboard\n")
	b.WriteString(fmt.Sprintf("Select: v range, z h hidden, s n/s/m/e sort, s r reverse, %s sizes\n", hints.ToggleSizes))
	b.WriteString("Delete: d d trash, d D permanent delete prompt\n")
	b.WriteString("Commands: :profile rice, :theme palette, :ln symlink, :undo\n")
	b.WriteString("Trash: :trash browse, :restore item\n")
	b.WriteString("Batch rename: :rename-regex\n")
	b.WriteString(fmt.Sprintf("Git: %s open, %s conflicts, :gs status, :gfiles changes, :gbr branches\n", hints.OpenExternal, hints.GitConflicts))
	b.WriteString(fmt.Sprintf("Views: %s favourites, :drives mounts, %s help\n", hints.ToggleFavs, hints.Help))
	b.WriteString(fmt.Sprintf("Leader: %s m set mark, %s ' jump mark\n", hints.Leader, hints.Leader))
	b.WriteString("Counts: type a number before an action to repeat it\n")
	if leaderAction != "" {
		b.WriteString("\nLeader state: " + leaderAction + "\n")
	}
	b.WriteString("\nPress ? again or Esc to close")

	return lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(min(72, max(1, state.Width-4))).
		Padding(1, 2).
		Render(b.String())
}

func renderCompactKeyHelp(state models.UIState, hints KeyHints, leaderAction string) string {
	width := max(1, state.Width-6)
	textWidth := max(1, width-4)
	lines := []string{
		fmt.Sprintf("Move %s/%s · Back %s · Forward %s", compactHelpKey(hints.Up), compactHelpKey(hints.Down), compactHelpKey(hints.Back), compactHelpKey(hints.Forward)),
		fmt.Sprintf("Jobs %s · Open %s · Command %s", compactHelpKey(hints.JobQueue), compactHelpKey(hints.Enter), compactHelpKey(hints.CommandMode)),
		fmt.Sprintf("Search %s · lower:any case · Upper:exact", compactHelpKey(hints.SearchMode)),
		fmt.Sprintf("Find %s · FZF %s/%s", compactHelpKey(hints.Find), compactHelpKey(hints.FinderUp), compactHelpKey(hints.FinderDown)),
		fmt.Sprintf("Stage %s · Paste %s · New %s · Repeat %s · Undo %s", compactHelpKey(hints.Stage), compactHelpKey(hints.Paste), compactHelpKey(hints.NewItem), compactHelpKey(hints.Repeat), compactHelpKey(hints.Undo)),
		"Yank y y copy · y m move · y p/n path/name",
		fmt.Sprintf("Sort s n/s/m/e · Reverse s r · Sizes %s", compactHelpKey(hints.ToggleSizes)),
		"Delete d d trash · d D permanent",
		fmt.Sprintf("Git %s open · %s conflicts · :gfiles · :gbr", compactHelpKey(hints.OpenExternal), compactHelpKey(hints.GitConflicts)),
		"Commands :profile :theme :undo :trash :restore",
		fmt.Sprintf("%s favourites · Palette %s · %s help", compactHelpKey(hints.ToggleFavs), compactHelpKey(hints.Palette), compactHelpKey(hints.Help)),
		fmt.Sprintf("Config %s · Preview scroll %s/%s", compactHelpKey(hints.ReloadConfig), compactHelpKey(hints.PreviewDown), compactHelpKey(hints.PreviewUp)),
	}
	if leaderAction != "" {
		lines = append(lines, "Leader: "+leaderAction)
	}
	maxLines := max(0, state.Height-4) // title, footer, border
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	for i := range lines {
		lines[i] = ansi.Truncate(safeTerminalText(lines[i]), textWidth, "…")
	}
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(highlight).Render("Keyboard Help") + "\n")
	b.WriteString(strings.Join(lines, "\n"))
	if len(lines) > 0 {
		b.WriteByte('\n')
	}
	b.WriteString("Press ? / Esc to close")
	return lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Padding(0, 1).
		Render(b.String())
}

func compactHelpKey(hint string) string {
	if hint == "/" {
		return hint
	}
	if first, _, found := strings.Cut(hint, "/"); found {
		return first
	}
	return hint
}

func renderCommandPaletteOverlay(state models.UIState, hints KeyHints) string {
	return renderCommandPaletteWithMetadata(state, hints, GetCommandMetadata)
}

func commandShortcut(name string, hints KeyHints) string {
	switch name {
	case "preview":
		return hints.Preview
	case "refresh":
		return hints.Refresh
	case "reload-config":
		return hints.ReloadConfig
	case "undo":
		return hints.Undo
	case "find":
		return hints.Find
	case "edit":
		return hints.OpenExternal
	case "jump":
		return hints.ToggleFavs
	case "help":
		return hints.Help
	case "q":
		return hints.Quit
	}
	return ""
}

func renderCommandPaletteWithMetadata(state models.UIState, hints KeyHints, lookup func(string) (CommandMetadata, bool)) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	terminalWidth, terminalHeight := state.Width, state.Height
	if terminalWidth < 1 {
		terminalWidth = 80
	}
	if terminalHeight < 1 {
		terminalHeight = 24
	}
	width := max(1, min(88, terminalWidth)-2)
	contentWidth := max(1, width-2)
	height := min(22, terminalHeight)
	rows := max(1, (height-6)/2)
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(highlight).Render(truncate("Command Palette ("+hints.Palette+")", contentWidth)),
		truncate("> "+safeTerminalText(state.PaletteQuery), contentWidth),
	}
	start := max(0, state.PaletteCursor-rows+1)
	end := min(len(state.PaletteResults), start+rows)
	if len(state.PaletteResults) == 0 {
		lines = append(lines, "No commands match")
	}
	for i := start; i < end; i++ {
		name := state.PaletteResults[i]
		command, ok := lookup(name)
		if !ok {
			command = CommandMetadata{Name: name}
		}
		label := ":" + safeTerminalText(command.Name)
		if command.Args != "" {
			label += " " + safeTerminalText(command.Args)
		}
		if shortcut := commandShortcut(name, hints); shortcut != "" {
			label += "  [" + shortcut + "]"
		}
		prefix := "  "
		selected := i == state.PaletteCursor
		if selected {
			prefix = "> "
		}
		lines = append(lines, renderFuzzyMatchText(truncate(prefix+label, contentWidth), state.PaletteQuery, selected))
		description := command.Description
		if command.IsDestructive {
			description = "⚠ " + description
		}
		if command.Advanced {
			description += " (compatibility)"
		}
		if height >= 8 {
			lines = append(lines, renderFuzzyMatchText(truncate("  "+safeTerminalText(description), contentWidth), state.PaletteQuery, selected))
		}
	}
	footer := "↑/↓ select · " + hints.Enter + " run · " + hints.Esc + " close"
	if terminalWidth < 60 {
		footer = hints.Enter + " run · " + hints.Esc + " close"
	}
	lines = append(lines, truncate(footer, contentWidth))
	return lipgloss.NewStyle().Border(configuredBorder).BorderForeground(highlight).Width(width).Render(strings.Join(lines, "\n"))
}

func renderMacroRecordingPrompt(state models.UIState) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	width := state.Width / 3
	if width < 40 {
		width = 40
	}

	titleStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("🔴 Record Macro")

	promptStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Padding(1, 2)

	var b strings.Builder
	b.WriteString(safeTerminalText(state.Message) + "\n")
	b.WriteString(fmt.Sprintf("> %s_\n", safeTerminalText(state.MacroRecordingInput)))
	b.WriteString("\nEnter name, then type commands\n")
	b.WriteString("Press enter to start, esc to cancel")

	return lipgloss.JoinVertical(lipgloss.Center, title, promptStyle.Render(b.String()))
}

func renderMacroPlayOverlay(state models.UIState, hints KeyHints) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	width := state.Width / 2
	if width < 50 {
		width = 50
	}
	height := 15

	titleStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Align(lipgloss.Center)
	title := titleStyle.Render("▶ Play Macro")

	popupStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Height(height).
		Padding(1, 2)

	var b strings.Builder
	b.WriteString(fmt.Sprintf(" > %s\n\n", safeTerminalText(state.MacroPlayQuery)))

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
			name := renderFuzzyMatchText(safeTerminalText(state.MacroPlayResults[i]), state.MacroPlayQuery, i == state.MacroPlayCursor)
			prefixStyle := cellStyle.Copy().Padding(0)
			prefix := "  "
			if i == state.MacroPlayCursor {
				prefixStyle = prefixStyle.Foreground(highlight).Bold(true)
				prefix = "❯ "
			}
			b.WriteString(" " + prefixStyle.Render(prefix) + name + " ")
			b.WriteString("\n")
		}
	}

	b.WriteString(fmt.Sprintf("\n%s/%s ↑/↓  %s enter  %s esc", hints.Up, hints.Down, hints.Enter, hints.Esc))

	return lipgloss.JoinVertical(lipgloss.Center, title, popupStyle.Render(b.String()))
}
