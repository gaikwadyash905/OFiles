package ui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/config"
)

// Theme colors - Dracula theme inspired
var (
	defaultColorBg      = "#282a36"
	defaultColorFg      = "#f8f8f2"
	defaultColorComment = "#6272a4"
	defaultColorCyan    = "#8be9fd"
	defaultColorGreen   = "#50fa7b"
	defaultColorOrange  = "#ffb86c"
	defaultColorPink    = "#ff79c6"
	defaultColorPurple  = "#bd93f9"
	defaultColorRed     = "#ff5555"
	defaultColorYellow  = "#f1fa8c"
	// Primary colors
	colorBg      = defaultColorBg
	colorFg      = defaultColorFg
	colorComment = defaultColorComment
	colorCyan    = defaultColorCyan
	colorGreen   = defaultColorGreen
	colorOrange  = defaultColorOrange
	colorPink    = defaultColorPink
	colorPurple  = defaultColorPurple
	colorRed     = defaultColorRed
	colorYellow  = defaultColorYellow

	// UI colors
	defaultSubtleLight    = "#D9DCCF"
	defaultSubtleDark     = "#383838"
	defaultHighlightLight = "#874BFD"
	defaultHighlightDark  = "#7D56F4"
	defaultSelectionLight = "#EFE9FF"
	defaultSelectionDark  = "#2F2752"
	defaultSpecialLight   = "#43BF6D"
	defaultSpecialDark    = "#73F59F"
	defaultTextLight      = "#333333"
	defaultTextDark       = "#CCCCCC"
	subtle                = lipgloss.AdaptiveColor{Light: defaultSubtleLight, Dark: defaultSubtleDark}
	highlight             = lipgloss.AdaptiveColor{Light: defaultHighlightLight, Dark: defaultHighlightDark}
	selectionBg           = lipgloss.AdaptiveColor{Light: defaultSelectionLight, Dark: defaultSelectionDark}
	special               = lipgloss.AdaptiveColor{Light: defaultSpecialLight, Dark: defaultSpecialDark}
	text                  = lipgloss.AdaptiveColor{Light: defaultTextLight, Dark: defaultTextDark}

	// Git status colors
	defaultColorGitModified  = "#f1fa8c"
	defaultColorGitUntracked = "#50fa7b"
	defaultColorGitAdded     = "#50fa7b"
	defaultColorGitDeleted   = "#ff5555"
	defaultColorGitIgnored   = "#6272a4"
	defaultColorGitSymlink   = "#8be9fd"
	defaultColorGitStaged    = "#50fa7b"
	colorGitModified         = lipgloss.Color(defaultColorGitModified)
	colorGitUntracked        = lipgloss.Color(defaultColorGitUntracked)
	colorGitAdded            = lipgloss.Color(defaultColorGitAdded)
	colorGitDeleted          = lipgloss.Color(defaultColorGitDeleted)
	colorGitIgnored          = lipgloss.Color(defaultColorGitIgnored)
	colorGitSymlink          = lipgloss.Color(defaultColorGitSymlink)
	colorGitStaged           = lipgloss.Color(defaultColorGitStaged)
)

// Reusable styles
var (
	// Border and container styles
	borderStyle        = lipgloss.NewStyle().Foreground(subtle)
	activeBorder       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(highlight)
	normalBorder       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(subtle)
	cellStyle          = lipgloss.NewStyle().Padding(0, 1).Foreground(text)
	pathStyle          = lipgloss.NewStyle().Bold(true).Foreground(highlight)
	titleStyle         = lipgloss.NewStyle().Bold(true).Foreground(highlight)
	errorStyle         = cellStyle.Copy().Foreground(lipgloss.Color(colorRed))
	gitModifiedStyle   = lipgloss.NewStyle().Foreground(colorGitModified)
	gitUntrackedStyle  = lipgloss.NewStyle().Foreground(colorGitUntracked)
	gitAddedStyle      = lipgloss.NewStyle().Foreground(colorGitAdded)
	gitDeletedStyle    = lipgloss.NewStyle().Foreground(colorGitDeleted)
	gitIgnoredStyle    = lipgloss.NewStyle().Foreground(colorGitIgnored).Faint(true)
	gitSymlinkStyle    = lipgloss.NewStyle().Foreground(colorGitSymlink)
	gitStagedStyle     = lipgloss.NewStyle().Foreground(colorGitStaged).Bold(true)
	progressBarStyle   = lipgloss.NewStyle().Foreground(highlight)
	statusStyle        = lipgloss.NewStyle()
	modeIndicatorStyle = lipgloss.NewStyle()
)

func ApplyThemePack(pack config.ThemePackConfig) {
	colorBg = fallbackString(pack.Background, defaultColorBg)
	colorFg = fallbackString(pack.Foreground, defaultColorFg)
	colorComment = fallbackString(pack.Comment, defaultColorComment)
	colorCyan = fallbackString(pack.Cyan, defaultColorCyan)
	colorGreen = fallbackString(pack.Green, defaultColorGreen)
	colorOrange = fallbackString(pack.Orange, defaultColorOrange)
	colorPink = fallbackString(pack.Pink, defaultColorPink)
	colorPurple = fallbackString(pack.Purple, defaultColorPurple)
	colorRed = fallbackString(pack.Red, defaultColorRed)
	colorYellow = fallbackString(pack.Yellow, defaultColorYellow)

	subtle = lipgloss.AdaptiveColor{Light: fallbackString(pack.SubtleLight, defaultSubtleLight), Dark: fallbackString(pack.SubtleDark, defaultSubtleDark)}
	highlight = lipgloss.AdaptiveColor{Light: fallbackString(pack.HighlightLight, defaultHighlightLight), Dark: fallbackString(pack.HighlightDark, defaultHighlightDark)}
	selectionBg = lipgloss.AdaptiveColor{Light: fallbackString(pack.SelectionLight, defaultSelectionLight), Dark: fallbackString(pack.SelectionDark, defaultSelectionDark)}
	special = lipgloss.AdaptiveColor{Light: fallbackString(pack.SpecialLight, defaultSpecialLight), Dark: fallbackString(pack.SpecialDark, defaultSpecialDark)}
	text = lipgloss.AdaptiveColor{Light: fallbackString(pack.TextLight, defaultTextLight), Dark: fallbackString(pack.TextDark, defaultTextDark)}

	colorGitModified = lipgloss.Color(fallbackString(pack.GitModified, defaultColorGitModified))
	colorGitUntracked = lipgloss.Color(fallbackString(pack.GitUntracked, defaultColorGitUntracked))
	colorGitAdded = lipgloss.Color(fallbackString(pack.GitAdded, defaultColorGitAdded))
	colorGitDeleted = lipgloss.Color(fallbackString(pack.GitDeleted, defaultColorGitDeleted))
	colorGitIgnored = lipgloss.Color(fallbackString(pack.GitIgnored, defaultColorGitIgnored))
	colorGitSymlink = lipgloss.Color(fallbackString(pack.GitSymlink, defaultColorGitSymlink))
	colorGitStaged = lipgloss.Color(fallbackString(pack.GitStaged, defaultColorGitStaged))

	rebuildStyles()
}

func rebuildStyles() {
	borderStyle = lipgloss.NewStyle().Foreground(subtle)
	activeBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(highlight)
	normalBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(subtle)
	cellStyle = lipgloss.NewStyle().Padding(0, 1).Foreground(text)
	pathStyle = lipgloss.NewStyle().Bold(true).Foreground(highlight)
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(highlight)
	errorStyle = cellStyle.Copy().Foreground(lipgloss.Color(colorRed))
	gitModifiedStyle = lipgloss.NewStyle().Foreground(colorGitModified)
	gitUntrackedStyle = lipgloss.NewStyle().Foreground(colorGitUntracked)
	gitAddedStyle = lipgloss.NewStyle().Foreground(colorGitAdded)
	gitDeletedStyle = lipgloss.NewStyle().Foreground(colorGitDeleted)
	gitIgnoredStyle = lipgloss.NewStyle().Foreground(colorGitIgnored).Faint(true)
	gitSymlinkStyle = lipgloss.NewStyle().Foreground(colorGitSymlink)
	gitStagedStyle = lipgloss.NewStyle().Foreground(colorGitStaged).Bold(true)
	progressBarStyle = lipgloss.NewStyle().Foreground(highlight)
	statusStyle = lipgloss.NewStyle()
	modeIndicatorStyle = lipgloss.NewStyle()
}

func fallbackString(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// Layout base values and adjustable runtime variables
var (
	basePathRowHeight = 3
	PathRowHeight     = basePathRowHeight
	FooterHeight      = 1
	MinColumnWidth    = 10
	MinTerminalWidth  = 30
	MinTerminalHeight = 10
)

const (
	ParentWidthPct  = 20 // percentage of total width
	PreviewWidthPct = 30 // percentage of total width
)

// ApplyUIScale adjusts layout metrics based on a small integer scale value.
// scale is typically between -2..+3; function clamps reasonable bounds.
func ApplyUIScale(scale int) {
	if scale < -3 {
		scale = -3
	}
	if scale > 5 {
		scale = 5
	}
	PathRowHeight = basePathRowHeight + scale
	if PathRowHeight < 1 {
		PathRowHeight = 1
	}
	MinColumnWidth = 10 + scale*2
	if MinColumnWidth < 6 {
		MinColumnWidth = 6
	}
	// propagate any style rebuilds if necessary
	rebuildStyles()
	// adjust icon raster size to keep visual parity
	// icon raster size change is handled in icons.go via SetIconRasterSize
	// scale step -> icon size delta of ~16px per step
	desired := 64 + scale*16
	if desired < 16 {
		desired = 16
	}
	SetIconRasterSize(desired)
}

// Returns a new border style with the given width and height
func NewBorderStyle(width, height int, isActive bool) lipgloss.Style {
	if isActive {
		return activeBorder.Copy().Width(width).Height(height)
	}
	return normalBorder.Copy().Width(width).Height(height)
}

// Returns appropriate style for git status
func GitStatusStyle(status string) lipgloss.Style {
	switch status {
	case "M":
		return gitModifiedStyle
	case "U", "A":
		return gitUntrackedStyle
	case "D":
		return gitDeletedStyle
	default:
		return cellStyle
	}
}
