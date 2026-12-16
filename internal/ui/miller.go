package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

type millerGeometry struct {
	Width, Height                             int
	Narrow                                    bool
	ParentOuterWidth, CurrentOuterWidth       int
	PreviewOuterWidth                         int
	ParentWidth, CurrentWidth, PreviewWidth   int
	PathRowOuterHeight, PathRowHeight         int
	TopInputPrompt, FooterVisible             bool
	ChromeHeight, BoxOuterHeight, BoxHeight   int
	CurrentBoxHeight, PreviewBoxHeight        int
	StackPreview                              bool
	PreviewVisible                            bool
	PreviewX, PreviewY                        int
	PreviewContentWidth, PreviewContentHeight int
}

func calculateMillerGeometry(state models.UIState) millerGeometry {
	width, height := state.Width, state.Height
	if width < 1 {
		width = 80
	}
	if height < 1 {
		height = 24
	}
	narrow := width < 72
	parentOuterWidth, previewOuterWidth, currentOuterWidth := 0, 0, width
	if !narrow {
		parentOuterWidth, currentOuterWidth, previewOuterWidth = allocateMillerColumnWidths(width, state.LayoutRatios)
	}
	parentWidth := max(1, parentOuterWidth-2)
	previewWidth := max(1, previewOuterWidth-2)
	currentWidth := max(1, currentOuterWidth-2)
	if narrow {
		previewWidth = currentWidth
	}
	topInputPrompt := state.Mode == models.ModeCommand || state.Mode == models.ModeSearch
	completionFeedbackVisible := state.Mode == models.ModeCommand && isCommandCompletionMessage(state.Message)
	footerVisible := !state.MinimalChrome || (showsInputFooter(state) && (!topInputPrompt || !completionFeedbackVisible))
	if len(state.Staged) > 0 || isCriticalStatusMessage(visibleStatusMessage(state)) {
		footerVisible = true
	}
	for _, job := range state.Jobs {
		if job.Status == models.JobStatusRunning || job.Status == models.JobStatusCanceling {
			footerVisible = true
			break
		}
	}
	pathRowOuterHeight := PathRowHeight
	pathRowHeight := pathRowOuterHeight - 2
	if pathRowHeight < 1 {
		pathRowHeight = 1
		pathRowOuterHeight = pathRowHeight + 2
	}
	if !state.MinimalChrome {
		reservedRows := 3 // Keep a useful, bordered file-list viewport.
		if topInputPrompt {
			reservedRows++
		}
		if completionFeedbackVisible {
			reservedRows++
		}
		if footerVisible {
			reservedRows++
		}
		maxPathRowHeight := max(3, height-reservedRows)
		pathRowOuterHeight = min(pathRowOuterHeight, maxPathRowHeight)
		pathRowHeight = pathRowOuterHeight - 2
	}
	chromeHeight := 0
	if !state.MinimalChrome {
		chromeHeight += pathRowOuterHeight
	}
	if topInputPrompt {
		chromeHeight++
	}
	if completionFeedbackVisible {
		chromeHeight++
	}
	if footerVisible {
		chromeHeight++
	}
	boxOuterHeight := max(3, height-chromeHeight)
	boxHeight := max(1, boxOuterHeight-2)
	currentBoxHeight, previewBoxHeight := boxHeight, boxHeight
	stackPreview := narrow && state.ShowPreview && boxOuterHeight >= 6
	if stackPreview {
		listOuterHeight := boxOuterHeight / 2
		previewOuterHeight := boxOuterHeight - listOuterHeight
		currentBoxHeight = max(1, listOuterHeight-2)
		previewBoxHeight = max(1, previewOuterHeight-2)
	}
	previewContentWidth := max(0, previewWidth-2) // panel border and cell padding
	previewX := parentOuterWidth + currentOuterWidth + 1
	previewY := chromeHeight + 1
	previewVisible := state.ShowPreview && (!narrow || stackPreview)
	if narrow {
		previewX = 1
		if stackPreview {
			previewY += currentBoxHeight + 2
		}
	}
	return millerGeometry{
		Width: width, Height: height, Narrow: narrow,
		ParentOuterWidth: parentOuterWidth, CurrentOuterWidth: currentOuterWidth, PreviewOuterWidth: previewOuterWidth,
		ParentWidth: parentWidth, CurrentWidth: currentWidth, PreviewWidth: previewWidth,
		PathRowOuterHeight: pathRowOuterHeight, PathRowHeight: pathRowHeight,
		TopInputPrompt: topInputPrompt, FooterVisible: footerVisible,
		ChromeHeight: chromeHeight, BoxOuterHeight: boxOuterHeight, BoxHeight: boxHeight,
		CurrentBoxHeight: currentBoxHeight, PreviewBoxHeight: previewBoxHeight, StackPreview: stackPreview,
		PreviewVisible: previewVisible, PreviewX: previewX, PreviewY: previewY,
		PreviewContentWidth: previewContentWidth, PreviewContentHeight: previewBoxHeight,
	}
}

func renderMillerLayout(state models.UIState, hints KeyHints) (rendered string) {
	defer func() { rendered = constrainPopup(rendered, state) }()
	if hints.Enter == "" {
		hints = DefaultKeyHints()
	}
	geometry := calculateMillerGeometry(state)
	completionFeedbackVisible := state.Mode == models.ModeCommand && isCommandCompletionMessage(state.Message)
	width := geometry.Width
	narrow := geometry.Narrow
	parentWidth, currentWidth, previewWidth := geometry.ParentWidth, geometry.CurrentWidth, geometry.PreviewWidth
	pathRowHeight := geometry.PathRowHeight
	topInputPrompt, footerVisible := geometry.TopInputPrompt, geometry.FooterVisible
	boxHeight := geometry.BoxHeight
	currentBoxHeight, previewBoxHeight := geometry.CurrentBoxHeight, geometry.PreviewBoxHeight
	stackPreview := geometry.StackPreview

	activeBorderStyle := lipgloss.NewStyle().Border(configuredBorder).BorderForeground(highlight).Width(currentWidth).Height(currentBoxHeight)
	normalBorderStyle := lipgloss.NewStyle().Border(configuredBorder).BorderForeground(subtle).Width(parentWidth).Height(boxHeight)
	previewBorderStyle := normalBorderStyle.Copy().Width(previewWidth).Height(previewBoxHeight)

	contentPad := 2 // cellStyle has left/right padding of 1
	parentContentWidth := parentWidth - contentPad
	if parentContentWidth < 0 {
		parentContentWidth = 0
	}
	previewContentWidth := previewWidth - contentPad
	if previewContentWidth < 0 {
		previewContentWidth = 0
	}
	currentContentWidth := currentWidth - contentPad
	if currentContentWidth < 0 {
		currentContentWidth = 0
	}

	var parentB strings.Builder
	pLimit := boxHeight
	if state.ParentFiles != nil {
		parentName := filepath.Base(state.Cwd)
		for i, f := range state.ParentFiles {
			if i >= pLimit {
				break
			}
			style := cellStyle.Copy().Foreground(subtle)
			if f.Name == parentName {
				style = style.Copy().Foreground(highlight).Bold(true)
			}
			name := safeTerminalText(f.Name)
			if f.IsDir {
				name += "/"
			}
			if state.ShowIcons {
				if icon := IconFor(f.Name, f.IsDir); icon != "" {
					name = icon + " " + name
				}
			}
			name = truncate(name, parentContentWidth)
			parentB.WriteString(style.Render(name) + "\n")
		}
	}
	parentBox := normalBorderStyle.Render(padLines(parentB.String(), boxHeight))

	var currentB strings.Builder
	if len(state.Files) == 0 {
		message, action := "Empty folder", hints.NewItem+" create file or folder"
		if len(state.Search) > 1 {
			message, action = "No matching files", "Esc clear filter"
		} else if len(state.AllFiles) > 0 && !state.ShowHidden {
			message, action = "Only hidden files", "zh show hidden files"
		}
		for i, line := range []string{message, action} {
			if i >= currentBoxHeight {
				break
			}
			currentB.WriteString(cellStyle.Render(truncate(line, currentContentWidth)) + "\n")
		}
	}
	start := state.Offset
	end := start + currentBoxHeight
	if end > len(state.Files) {
		end = len(state.Files)
	}

	for i := start; i < end; i++ {
		f := state.Files[i]
		style := cellStyle
		isSelected := i == state.Cursor
		inVisualRange := state.Mode == models.ModeVisual && i >= min(state.VisualAnchor, state.Cursor) && i <= max(state.VisualAnchor, state.Cursor)
		if isSelected {
			style = style.Copy().Foreground(highlight).Bold(true).Background(selectionBg)
		} else if inVisualRange {
			style = visualRangeStyle()
		}

		nameStr := safeTerminalText(f.Name)
		if state.Staged[filepath.Join(state.Cwd, f.Name)] {
			marker := "*"
			if state.StagedAction == "move" {
				marker = ">"
			}
			nameStr = marker + nameStr
			if i != state.Cursor {
				style = style.Copy().Foreground(special)
			}
		}
		if state.GitIgnored != nil && state.GitIgnored[f.Name] {
			style = style.Copy().Foreground(lipgloss.Color(colorGitIgnored)).Faint(true)
		}
		if f.IsSymlink {
			style = style.Copy().Foreground(lipgloss.Color(colorGitSymlink))
		}

		gitStat := state.GitStatus[f.Name]
		tagStr := " "
		if gitStat != "" {
			if strings.Contains(gitStat, "M") {
				tagStr = "M"
			} else if strings.Contains(gitStat, "?") {
				tagStr = "U"
			} else if strings.Contains(gitStat, "A") {
				tagStr = "A"
			} else if strings.Contains(gitStat, "D") {
				tagStr = "D"
			}
		}
		if state.GitIgnored != nil && state.GitIgnored[f.Name] {
			tagStr = "I"
		}
		if f.IsSymlink {
			tagStr = "L"
		}

		if f.IsDir {
			nameStr += "/"
		}
		if state.ShowIcons {
			if icon := IconFor(f.Name, f.IsDir); icon != "" {
				if strings.HasPrefix(nameStr, "*") {
					nameStr = "*" + icon + " " + strings.TrimPrefix(nameStr, "*")
				} else {
					nameStr = icon + " " + nameStr
				}
			}
		}

		indexStr := fmt.Sprintf("%3d", i+1)
		if isSelected {
			indexStr = fmt.Sprintf(">%2d", i+1)
		} else if inVisualRange {
			indexStr = fmt.Sprintf("+%2d", i+1)
		}
		divider := "│"
		if configuredBorder.Left == "|" {
			divider = "|"
		}
		if !isSelected {
			indexStr = lipgloss.NewStyle().Foreground(subtle).Render(indexStr)
			divider = lipgloss.NewStyle().Foreground(subtle).Render(divider)
			if tagStr != " " {
				tagStr = gitStatusTagStyle(tagStr).Render(tagStr)
			}
		}
		prefix := indexStr + " " + tagStr + " " + divider + " "

		availableForName := currentContentWidth - lipgloss.Width(prefix)
		showSize := state.ShowSizes && availableForName >= 25
		sizeText := ""
		if showSize {
			availableForName -= 9 // one spacer and an eight-cell, right-aligned size column
			if !f.IsDir {
				sizeText = formatSize(f.Size)
			}
		}
		if availableForName < 0 {
			availableForName = 0
		}

		truncatedName := truncate(nameStr, availableForName)
		displayStr := prefix + truncatedName

		rowWidth := currentContentWidth
		if showSize {
			rowWidth -= 9
		}
		padLen := rowWidth - lipgloss.Width(displayStr)
		if padLen < 0 {
			padLen = 0
		}

		displayStr += strings.Repeat(" ", padLen)
		if showSize {
			displayStr += " " + fmt.Sprintf("%8s", sizeText)
		}
		currentB.WriteString(style.Render(displayStr) + "\n")
	}
	currentBox := activeBorderStyle.Render(padLines(currentB.String(), currentBoxHeight))

	var previewB strings.Builder
	if state.PreviewImageError != "" {
		previewB.WriteString(errorStyle.Render(truncate(safeTerminalText(state.PreviewImageError), previewContentWidth)) + "\n")
	}
	if len(state.Files) > 0 && state.Cursor < len(state.Files) {
		f := state.Files[state.Cursor]
		if state.ShowPreview {
			if state.PreviewDiffText != "" {
				previewB.WriteString(renderPreviewTextAt(state.PreviewDiffText, previewContentWidth, previewBoxHeight, state.PreviewOffset))
			} else if f.IsDir {
				writeDirectoryMetadata(&previewB, f, state.ChildFiles, previewContentWidth)
			} else {
				previewContentHeight := previewBoxHeight
				imageHeight := 0
				ext := strings.ToLower(filepath.Ext(f.Name))
				switch ext {
				case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".svg":
					imageHeight = previewContentHeight
					if previewContentHeight > 5 {
						imageHeight = previewContentHeight - 4
					}
				}
				if imageHeight > 0 {
					previewB.WriteString(strings.Repeat("\n", imageHeight))
				}
				writeFileMetadata(&previewB, f, previewContentWidth)
			}
		} else if f.IsDir && state.ChildFiles != nil {
			for i, ch := range state.ChildFiles {
				if i >= previewBoxHeight {
					break
				}
				name := safeTerminalText(ch.Name)
				if ch.IsDir {
					name += "/"
				}
				if state.ShowIcons {
					if icon := IconFor(ch.Name, ch.IsDir); icon != "" {
						name = icon + " " + name
					}
				}
				name = truncate(name, previewContentWidth)
				previewB.WriteString(cellStyle.Render(name) + "\n")
			}
		} else {
			writeFileMetadata(&previewB, f, previewContentWidth)
		}
	}
	previewBox := previewBorderStyle.Render(padLines(previewB.String(), previewBoxHeight))

	columns := currentBox
	if stackPreview {
		columns = lipgloss.JoinVertical(lipgloss.Left, currentBox, previewBox)
	} else if !narrow {
		columns = lipgloss.JoinHorizontal(lipgloss.Top, parentBox, currentBox, previewBox)
	}
	pathStyle := lipgloss.NewStyle().Bold(true).Foreground(highlight)
	pathBorder := lipgloss.NewStyle().Border(configuredBorder).BorderForeground(subtle).Height(pathRowHeight)
	currentPath := safeTerminalText(state.Cwd)
	pathRowWidth := width - 2
	if pathRowWidth < 1 {
		pathRowWidth = 1
	}
	pathRow := pathBorder.Width(pathRowWidth).Render(pathStyle.Render(truncate(" Path: "+currentPath, pathRowWidth)))

	branch := state.GitBranch
	if branch == "" {
		branch = "-"
	}
	position := 0
	if len(state.Files) > 0 {
		position = state.Cursor + 1
	}
	status := fmt.Sprintf(" %s %d/%d", statusContextLabel(state), position, len(state.Files))
	if state.IsGitRepo && branch != "-" {
		status += " · " + branch
	}

	// Show job progress in status bar
	activeJobs := 0
	for _, job := range state.Jobs {
		if job.Status == models.JobStatusRunning || job.Status == models.JobStatusCanceling {
			activeJobs++
		}
	}
	if activeJobs > 0 {
		// Put progress ahead of optional hints so it survives narrow layouts.
		for _, job := range state.Jobs {
			if job.Status == models.JobStatusRunning || job.Status == models.JobStatusCanceling {
				status = fmt.Sprintf(" %s %d/%d", job.Action, job.Completed, job.Total)
				if job.TotalBytes > 0 {
					status += fmt.Sprintf(" %d%%", job.BytesProcessed*100/job.TotalBytes)
				}
				status += " · " + hints.JobQueue + " jobs"
				break
			}
		}
	} else {
		status += " · " + statusHintForState(state, hints)
	}
	status = safeTerminalText(status)

	modeStr := "Mode: NORMAL"
	if state.ConfirmAction != "" {
		modeStr = confirmationHelp(state.ConfirmTier, state.ConfirmRequired)
		if state.ConfirmInput != "" {
			modeStr += " [" + state.ConfirmInput + "]"
		}
	} else if state.LoadingDirectory {
		modeStr = "Loading directory…"
	} else if state.CheckingOverwrites {
		modeStr = "Checking overwrite targets… Esc cancels"
	} else if state.PlanningPaste {
		modeStr = "Planning paste… Esc cancels"
	} else if state.PendingFileOpPlans > 0 {
		modeStr = fmt.Sprintf("Resolving %d file operation(s)…", state.PendingFileOpPlans)
	} else if state.Mode == models.ModeCommand {
		modeStr = "CMD: " + state.Command
	} else if state.Mode == models.ModeNewItem {
		modeStr = "NEW: " + state.NewItemInput
	} else if state.Mode == models.ModeRename {
		modeStr = "RENAME: " + state.RenameInput
	} else if state.Mode == models.ModeSearch {
		modeStr = searchMatchLabel(len(state.Files))
	} else if state.Mode == models.ModeGitConflict {
		modeStr = fmt.Sprintf("GIT: conflicts %d/%d", state.GitConflictCursor+1, max(1, len(state.GitConflicts)))
	} else if state.Mode == models.ModeGitChanges {
		modeStr = fmt.Sprintf("GIT: changes %d/%d", state.GitChangeCursor+1, max(1, len(state.GitChanges)))
	} else if state.Mode == models.ModeFavourites {
		modeStr = "FAV: favourites"
	} else if state.Mode == models.ModeMounts {
		modeStr = "MOUNTS: drives"
	} else if state.Mode == models.ModeShellOutput {
		modeStr = "SHELL: output"
	} else if state.Mode == models.ModeVisual {
		modeStr = fmt.Sprintf("VISUAL: %d selected", visualSelectionCount(state))
	} else if msg := visibleStatusMessage(state); msg != "" && isCriticalStatusMessage(msg) {
		modeStr = msg
	} else if state.Mode == models.ModeNormal && len(state.Staged) > 0 {
		action := "COPY"
		if state.StagedAction == "move" {
			action = "MOVE"
		}
		modeStr = fmt.Sprintf("%s: %d staged → %s", action, len(state.Staged), state.Cwd)
	} else if msg := visibleStatusMessage(state); msg != "" {
		modeStr = msg
	}

	statusWidth := width / 2
	status = truncate(status, statusWidth)
	modeStr = truncate(safeTerminalText(modeStr), statusWidth)
	footer := lipgloss.JoinHorizontal(lipgloss.Top,
		statusStyle.Width(statusWidth).Render(status),
		modeIndicatorStyle.Width(statusWidth).Align(lipgloss.Right).Render(modeStr),
	)
	// Keep command and search feedback above the file panels. A bottom-row
	// prompt can be clipped by terminals and multiplexers with a reserved last
	// row; the status footer remains available for run/cancel hints.
	var inputPrompt string
	if topInputPrompt {
		label, input := " COMMAND ", state.Command
		if state.Mode == models.ModeSearch {
			label, input = fmt.Sprintf(" SEARCH (%d) ", len(state.Files)), state.Search
		}
		badge := lipgloss.NewStyle().Bold(true).Foreground(promptBadgeForeground()).Background(highlight).Padding(0, 1).Render(label)
		entry := lipgloss.NewStyle().Foreground(text).Render(" " + safeTerminalText(input))
		inputPrompt = lipgloss.NewStyle().Width(width).MaxWidth(width).Render(lipgloss.JoinHorizontal(lipgloss.Top, badge, entry))
		if completionFeedbackVisible {
			feedback := lipgloss.NewStyle().Width(width).MaxWidth(width).Foreground(subtle).Render("  " + safeTerminalText(state.Message))
			inputPrompt = lipgloss.JoinVertical(lipgloss.Left, inputPrompt, feedback)
		}
	}
	var base string
	if state.MinimalChrome {
		if topInputPrompt {
			if footerVisible {
				base = lipgloss.JoinVertical(lipgloss.Left, inputPrompt, columns, footer)
			} else {
				base = lipgloss.JoinVertical(lipgloss.Left, inputPrompt, columns)
			}
		} else if footerVisible {
			base = lipgloss.JoinVertical(lipgloss.Left, columns, footer)
		} else {
			base = columns
		}
	} else if topInputPrompt {
		base = lipgloss.JoinVertical(lipgloss.Left, pathRow, inputPrompt, columns, footer)
	} else {
		base = lipgloss.JoinVertical(lipgloss.Left, pathRow, columns, footer)
	}

	if state.ShowJobQueue {
		popup := renderJobQueuePopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeGitConflict {
		popup := renderGitConflictPopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}
	if state.Mode == models.ModeGitChanges {
		popup := renderGitChangesPopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeFavourites {
		popup := renderFavouritesPopup(state, hints)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeMounts {
		popup := renderMountsPopup(state, hints)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeFZF {
		popup := renderFzfPopup(state, hints)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeShellOutput {
		popup := renderShellOutputPopup(state, hints)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeRename {
		popup := renderRenamePopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	return base
}

func gitStatusTagStyle(tag string) lipgloss.Style {
	switch tag {
	case "M":
		return gitModifiedStyle
	case "U":
		return gitUntrackedStyle.Copy().Bold(true)
	case "A":
		return gitAddedStyle.Copy().Bold(true)
	case "D":
		return gitDeletedStyle.Copy().Bold(true)
	case "I":
		return gitIgnoredStyle
	case "L":
		return gitSymlinkStyle
	default:
		return cellStyle
	}
}

func visualRangeStyle() lipgloss.Style {
	return cellStyle.Copy().Foreground(text).Background(selectionBg).Bold(true)
}

func searchMatchLabel(count int) string {
	return "SEARCH: " + searchMatchCount(count)
}

func searchMatchCount(count int) string {
	noun := "matches"
	if count == 1 {
		noun = "match"
	}
	return fmt.Sprintf("%d %s", count, noun)
}

func showsInputFooter(state models.UIState) bool {
	switch state.Mode {
	case models.ModeCommand, models.ModeSearch, models.ModeNewItem, models.ModeRename:
		return true
	default:
		return false
	}
}

func allocateMillerColumnWidths(width int, ratios models.LayoutRatios) (parent, current, preview int) {
	if ratios.Parent <= 0 || ratios.Current <= 0 || ratios.Preview <= 0 {
		ratios = models.LayoutRatios{Parent: 2, Current: 5, Preview: 3}
	}
	total := ratios.Parent + ratios.Current + ratios.Preview
	parent = width * ratios.Parent / total
	current = width * ratios.Current / total
	preview = width - parent - current

	const minOuterWidth = 10
	if width >= minOuterWidth*3 {
		parent = max(minOuterWidth, min(parent, width-minOuterWidth*2))
		preview = max(minOuterWidth, min(preview, width-parent-minOuterWidth))
		current = width - parent - preview
	}
	return parent, current, preview
}

func previewViewportHeight(state models.UIState) int {
	return calculateMillerGeometry(state).PreviewBoxHeight
}

func writeFileMetadata(b *strings.Builder, file models.FileInfo, width int) {
	write := func(label, value string) {
		b.WriteString(cellStyle.Render(truncate(label+value, width)) + "\n")
	}
	write("File: ", safeTerminalText(file.Name))
	write("Size: ", formatSize(file.Size))
	if file.Mode != "" {
		write("Mode: ", file.Mode)
	}
	if file.IsSymlink && file.LinkTarget != "" {
		write("Target: ", safeTerminalText(file.LinkTarget))
	}
	if !file.ModTime.IsZero() {
		write("Modified: ", file.ModTime.Local().Format("2006-01-02 15:04:05"))
	}
}

func writeDirectoryMetadata(b *strings.Builder, directory models.FileInfo, children []models.FileInfo, width int) {
	write := func(label, value string) {
		b.WriteString(cellStyle.Render(truncate(label+value, width)) + "\n")
	}
	write("Directory: ", safeTerminalText(directory.Name))
	if children != nil {
		write("Items: ", fmt.Sprint(len(children)))
	}
	if directory.Mode != "" {
		write("Mode: ", directory.Mode)
	}
	if directory.IsSymlink && directory.LinkTarget != "" {
		write("Target: ", safeTerminalText(directory.LinkTarget))
	}
	if !directory.ModTime.IsZero() {
		write("Modified: ", directory.ModTime.Local().Format("2006-01-02 15:04:05"))
	}
}

func fileListPageSize(state models.UIState) int {
	return calculateMillerGeometry(state).CurrentBoxHeight
}

func renderRenamePopup(state models.UIState) string {
	width := 48
	if state.Width < width {
		width = state.Width - 4
	}
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(highlight).
		Align(lipgloss.Center)

	title := titleStyle.Render("✏️  Rename File")

	oldName := ""
	if len(state.Files) > 0 && state.Cursor < len(state.Files) {
		oldName = state.Files[state.Cursor].Name
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString("  From: " + truncate(safeTerminalText(oldName), width-10) + "\n")
	b.WriteString("  To:   " + truncate(safeTerminalText(state.RenameInput), width-10) + "_\n\n")
	b.WriteString("  Enter: confirm • Esc: cancel\n")

	popupStyle := lipgloss.NewStyle().
		Border(configuredBorder).
		BorderForeground(highlight).
		Width(width).
		Padding(1, 2)

	return popupStyle.Render(title + "\n" + b.String())
}

func renderPreviewText(text string, width int, height int) string {
	return renderPreviewTextAt(text, width, height, 0)
}

func renderPreviewTextAt(text string, width int, height int, offset int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if offset < 0 {
		offset = 0
	}
	if offset > len(lines) {
		offset = len(lines)
	}
	lines = lines[offset:]
	if len(lines) > height {
		lines = lines[:height]
	}
	var b strings.Builder
	for i, line := range lines {
		b.WriteString(safeTerminalOutputTruncated(line, width))
		if i < len(lines)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func padLines(content string, target int) string {
	if target <= 0 {
		return content
	}
	if content == "" {
		return strings.Repeat("\n", max(0, target-1))
	}
	lineCount := lipgloss.Height(content)
	if lineCount >= target {
		return content
	}
	return content + strings.Repeat("\n", target-lineCount)
}
