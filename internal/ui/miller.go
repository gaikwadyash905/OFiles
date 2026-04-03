package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/file_explorer/internal/models"
)

func renderMillerLayout(state models.UIState) string {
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

	pathRowOuterHeight := 3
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
			name = truncate(name, parentContentWidth)
			parentB.WriteString(style.Render(name) + "\n")
		}
	}
	parentBox := normalBorderStyle.Render(parentB.String())

	var currentB strings.Builder
	start := state.Offset
	end := start + boxHeight
	if end > len(state.Files) {
		end = len(state.Files)
	}

	for i := start; i < end; i++ {
		f := state.Files[i]
		style := cellStyle
		if i == state.Cursor {
			style = style.Copy().Foreground(highlight).Bold(true).Background(lipgloss.Color("#444444"))
		}

		nameStr := f.Name
		if state.Staged[filepath.Join(state.Cwd, f.Name)] {
			nameStr = "*" + nameStr
			if i != state.Cursor {
				style = style.Copy().Foreground(special)
			}
		}

		gitStat := state.GitStatus[f.Name]
		tagStr := " "
		if gitStat != "" {
			if strings.Contains(gitStat, "M") {
				tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#f1fa8c")).Render("M")
			} else if strings.Contains(gitStat, "?") {
				tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#50fa7b")).Render("U")
			} else if strings.Contains(gitStat, "A") {
				tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#50fa7b")).Render("A")
			} else if strings.Contains(gitStat, "D") {
				tagStr = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff5555")).Render("D")
			}
		}

		if f.IsDir {
			nameStr += "/"
		}

		indexStr := lipgloss.NewStyle().Foreground(subtle).Render(fmt.Sprintf("%3d", i+1))
		divider := lipgloss.NewStyle().Foreground(subtle).Render("│")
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
	currentBox := activeBorderStyle.Render(currentB.String())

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
				name = truncate(name, previewContentWidth)
				previewB.WriteString(cellStyle.Render(name) + "\n")
			}
		} else {
			previewContentHeight := boxHeight
			imageHeight := 0
			if state.ShowPreview && !f.IsDir {
				ext := strings.ToLower(filepath.Ext(f.Name))
				switch ext {
				case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp":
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
	previewBox := previewBorderStyle.Render(previewB.String())

	columns := lipgloss.JoinHorizontal(lipgloss.Top, parentBox, currentBox, previewBox)
	pathStyle := lipgloss.NewStyle().Bold(true).Foreground(highlight)
	pathBorder := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(subtle).Height(pathRowHeight)
	currentPath := state.Cwd
	pathRowWidth := width - 2
	if pathRowWidth < 1 {
		pathRowWidth = 1
	}
	pathRow := pathBorder.Width(pathRowWidth).Render(pathStyle.Render(truncate(" Path: "+currentPath, pathRowWidth)))

	status := fmt.Sprintf(" Status: %d items | Staged: %d ", len(state.Files), len(state.Staged))

	activeJobs := 0
	for _, j := range state.Jobs {
		if j.Status == models.JobStatusRunning {
			activeJobs++
		}
	}
	if activeJobs > 0 {
		status += fmt.Sprintf("[%d active] (Ctrl+j)", activeJobs)
	}

	modeStr := "Mode: NORMAL"
	if state.Mode == models.ModeCommand {
		modeStr = "CMD: " + state.Command
	} else if state.Mode == models.ModeSearch {
		modeStr = "SEARCH: " + state.Search
	} else if state.Mode == models.ModeFavourites {
		modeStr = "FAV: favourites"
	} else if state.Mode == models.ModeMounts {
		modeStr = "MOUNTS: drives"
	} else if state.Message != "" {
		modeStr = "MSG: " + state.Message
	}

	footer := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(width/2).Render(status),
		lipgloss.NewStyle().Width(width/2).Align(lipgloss.Right).Render(modeStr),
	)

	base := lipgloss.JoinVertical(lipgloss.Left, pathRow, columns, footer)

	if state.ShowJobQueue {
		popup := renderJobQueuePopup(state)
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
