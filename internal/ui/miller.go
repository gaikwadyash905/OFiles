package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func renderMillerLayout(state models.UIState, hints KeyHints) string {
	if hints.Enter == "" {
		hints = DefaultKeyHints()
	}
	width := state.Width
	height := state.Height
	if width < 30 {
		width = 30
	}
	if height < 10 {
		height = 10
	}

	minOuterWidth := 10
	parentOuterWidth := width * 20 / 100
	previewOuterWidth := width * 30 / 100
	if parentOuterWidth < minOuterWidth {
		parentOuterWidth = minOuterWidth
	}
	if previewOuterWidth < minOuterWidth {
		previewOuterWidth = minOuterWidth
	}
	currentOuterWidth := width - parentOuterWidth - previewOuterWidth
	if currentOuterWidth < minOuterWidth {
		currentOuterWidth = minOuterWidth
		previewOuterWidth = width - parentOuterWidth - currentOuterWidth
		if previewOuterWidth < minOuterWidth {
			previewOuterWidth = minOuterWidth
			parentOuterWidth = width - currentOuterWidth - previewOuterWidth
			if parentOuterWidth < minOuterWidth {
				parentOuterWidth = minOuterWidth
			}
		}
	}

	parentWidth := parentOuterWidth - 2
	previewWidth := previewOuterWidth - 2
	currentWidth := currentOuterWidth - 2
	if parentWidth < 1 {
		parentWidth = 1
	}
	if previewWidth < 1 {
		previewWidth = 1
	}
	if currentWidth < 1 {
		currentWidth = 1
	}

	pathRowOuterHeight := PathRowHeight
	pathRowHeight := pathRowOuterHeight - 2
	if pathRowHeight < 1 {
		pathRowHeight = 1
		pathRowOuterHeight = pathRowHeight + 2
	}
	footerHeight := 1
	boxOuterHeight := height - pathRowOuterHeight - footerHeight
	if boxOuterHeight < 3 {
		boxOuterHeight = 3
	}
	boxHeight := boxOuterHeight - 2
	if boxHeight < 1 {
		boxHeight = 1
	}

	activeBorderStyle := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(highlight).Width(currentWidth).Height(boxHeight)
	normalBorderStyle := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(subtle).Width(parentWidth).Height(boxHeight)
	previewBorderStyle := normalBorderStyle.Copy().Width(previewWidth)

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
			style := cellStyle
			if f.Name == parentName {
				style = style.Copy().Foreground(highlight).Bold(true)
			}
			name := f.Name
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
	start := state.Offset
	end := start + boxHeight
	if end > len(state.Files) {
		end = len(state.Files)
	}

	for i := start; i < end; i++ {
		f := state.Files[i]
		style := cellStyle
		isSelected := i == state.Cursor
		if isSelected {
			style = style.Copy().Foreground(highlight).Bold(true).Background(selectionBg)
		}

		nameStr := f.Name
		if state.Staged[filepath.Join(state.Cwd, f.Name)] {
			nameStr = "*" + nameStr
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
		divider := "│"
		if !isSelected {
			indexStr = lipgloss.NewStyle().Foreground(subtle).Render(indexStr)
			divider = lipgloss.NewStyle().Foreground(subtle).Render(divider)
			if tagStr != " " {
				switch tagStr {
				case "M":
					tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#f1fa8c")).Render(tagStr)
				case "U", "A":
					tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#50fa7b")).Render(tagStr)
				case "D":
					tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff5555")).Render(tagStr)
				}
			}
		}
		prefix := indexStr + " " + tagStr + " " + divider + " "

		availableForName := currentContentWidth - lipgloss.Width(prefix)
		if availableForName < 0 {
			availableForName = 0
		}

		truncatedName := truncate(nameStr, availableForName)
		displayStr := prefix + truncatedName

		padLen := currentContentWidth - lipgloss.Width(displayStr)
		if padLen < 0 {
			padLen = 0
		}

		displayStr += strings.Repeat(" ", padLen)
		currentB.WriteString(style.Render(displayStr) + "\n")
	}
	currentBox := activeBorderStyle.Render(padLines(currentB.String(), boxHeight))

	var previewB strings.Builder
	if state.PreviewImageError != "" {
		errStyle := cellStyle.Copy().Foreground(lipgloss.Color("#FF5555"))
		previewB.WriteString(errStyle.Render(truncate(state.PreviewImageError, previewContentWidth)) + "\n")
	}
	if state.PreviewDiffText != "" {
		previewB.WriteString(truncate(state.PreviewDiffText, previewContentWidth))
	} else if len(state.Files) > 0 && state.Cursor < len(state.Files) {
		f := state.Files[state.Cursor]
		if f.IsDir && state.ChildFiles != nil {
			for i, ch := range state.ChildFiles {
				if i >= boxHeight {
					break
				}
				name := ch.Name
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
			previewContentHeight := boxHeight
			imageHeight := 0
			if state.ShowPreview && !f.IsDir {
				ext := strings.ToLower(filepath.Ext(f.Name))
				switch ext {
				case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".svg":
					imageHeight = previewContentHeight
					if previewContentHeight > 5 {
						imageHeight = previewContentHeight - 4
					}
				}
			}
			if imageHeight > 0 {
				previewB.WriteString(strings.Repeat("\n", imageHeight))
			}
			info, _ := os.Stat(filepath.Join(state.Cwd, f.Name))
			if info != nil {
				sizeStr := formatSize(info.Size())
				previewB.WriteString(cellStyle.Render(truncate("File: "+f.Name, previewContentWidth)) + "\n")
				previewB.WriteString(cellStyle.Render(truncate("Size: "+sizeStr, previewContentWidth)) + "\n")
				previewB.WriteString(cellStyle.Render(truncate("Mode: "+info.Mode().String(), previewContentWidth)) + "\n")
			}
		}
	}
	previewBox := previewBorderStyle.Render(padLines(previewB.String(), boxHeight))

	columns := lipgloss.JoinHorizontal(lipgloss.Top, parentBox, currentBox, previewBox)
	pathStyle := lipgloss.NewStyle().Bold(true).Foreground(highlight)
	pathBorder := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(subtle).Height(pathRowHeight)
	currentPath := state.Cwd
	pathRowWidth := width - 2
	if pathRowWidth < 1 {
		pathRowWidth = 1
	}
	pathRow := pathBorder.Width(pathRowWidth).Render(pathStyle.Render(truncate(" Path: "+currentPath, pathRowWidth)))

	branch := state.GitBranch
	if branch == "" {
		branch = "-"
	}
	status := fmt.Sprintf(" %s | %s ", statusContextLabel(state), statusHintForState(state, hints))
	if state.IsGitRepo {
		status = fmt.Sprintf(" %s | branch:%s | staged:%d | %s ", statusContextLabel(state), branch, len(state.Staged), statusHintForState(state, hints))
	}

	// Show job progress in status bar
	activeJobs := 0
	var activeJobStr string
	for _, j := range state.Jobs {
		if j.Status == models.JobStatusRunning {
			activeJobs++
			// Show progress for the first active job
			if activeJobStr == "" {
				progress := ""
				if j.TotalBytes > 0 {
					pct := (j.BytesProcessed * 100) / j.TotalBytes
					progress = fmt.Sprintf(" %d%%", pct)
				}
				throughput := formatThroughput(j.SpeedBytesPerSec)
				eta := formatETA(j.ETASeconds)
				file := truncate(filepath.Base(j.CurrentFile), 28)
				if file == "" {
					file = "waiting"
				}
				activeJobStr = fmt.Sprintf("[%s %d/%d%s %s ETA %s %s] ", j.Action, j.Completed, j.Total, progress, throughput, eta, file)
			}
		}
	}
	if activeJobs > 0 && !state.MinimalChrome {
		status += activeJobStr + fmt.Sprintf("(Ctrl+j)")
	}

	modeStr := "Mode: NORMAL"
	if state.ConfirmAction != "" {
		modeStr = confirmationHelp(state.ConfirmTier, state.ConfirmRequired)
		if state.ConfirmInput != "" {
			modeStr += " [" + state.ConfirmInput + "]"
		}
	} else if state.Mode == models.ModeCommand {
		modeStr = "CMD: " + state.Command
	} else if state.Mode == models.ModeNewItem {
		modeStr = "NEW: " + state.NewItemInput
	} else if state.Mode == models.ModeSearch {
		modeStr = "SEARCH: " + state.Search
	} else if state.Mode == models.ModeGitConflict {
		modeStr = fmt.Sprintf("GIT: conflicts %d/%d", state.GitConflictCursor+1, max(1, len(state.GitConflicts)))
	} else if state.Mode == models.ModeFavourites {
		modeStr = "FAV: favourites"
	} else if state.Mode == models.ModeMounts {
		modeStr = "MOUNTS: drives"
	} else if msg := visibleStatusMessage(state); msg != "" {
		modeStr = msg
	}

	footer := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(width/2).Render(status),
		lipgloss.NewStyle().Width(width/2).Align(lipgloss.Right).Render(modeStr),
	)
	var base string
	if state.MinimalChrome {
		base = columns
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

	if state.Mode == models.ModePastePrompt {
		popup := renderPastePrompt(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeFavourites {
		popup := renderFavouritesPopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeMounts {
		popup := renderMountsPopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	if state.Mode == models.ModeFZF {
		popup := renderFzfPopup(state)
		return lipgloss.Place(state.Width, state.Height, lipgloss.Center, lipgloss.Center, popup, lipgloss.WithWhitespaceChars(" "), lipgloss.WithWhitespaceForeground(subtle))
	}

	return base
}

func padLines(content string, target int) string {
	if target <= 0 {
		return content
	}
	lineCount := 0
	if content != "" {
		lineCount = strings.Count(content, "\n")
		if !strings.HasSuffix(content, "\n") {
			lineCount++
		}
	}
	if lineCount >= target {
		return content
	}
	return content + strings.Repeat("\n", target-lineCount)
}
