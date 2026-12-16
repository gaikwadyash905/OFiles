package ui

import (
	"math"
	"strconv"
	"strings"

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
	colorBg              = defaultColorBg
	colorFg              = defaultColorFg
	colorComment         = defaultColorComment
	colorCyan            = defaultColorCyan
	colorGreen           = defaultColorGreen
	colorOrange          = defaultColorOrange
	colorPink            = defaultColorPink
	colorPurple          = defaultColorPurple
	colorRed             = defaultColorRed
	colorYellow          = defaultColorYellow
	configuredBackground string
	configuredBorder     = lipgloss.RoundedBorder()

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
	defaultColorGitUntracked = "#8be9fd"
	defaultColorGitAdded     = "#50fa7b"
	defaultColorGitDeleted   = "#ff5555"
	defaultColorGitIgnored   = "#6272a4"
	defaultColorGitSymlink   = "#8be9fd"
	defaultColorGitStaged    = "#bd93f9"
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
	activeBorder       = lipgloss.NewStyle().Border(configuredBorder).BorderForeground(highlight)
	normalBorder       = lipgloss.NewStyle().Border(configuredBorder).BorderForeground(subtle)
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
	configuredBackground = pack.Background
	colorFg = fallbackString(pack.Foreground, defaultColorFg)
	colorComment = fallbackString(pack.Comment, defaultColorComment)
	colorCyan = fallbackString(pack.Cyan, defaultColorCyan)
	colorGreen = fallbackString(pack.Green, defaultColorGreen)
	colorOrange = fallbackString(pack.Orange, defaultColorOrange)
	colorPink = fallbackString(pack.Pink, defaultColorPink)
	colorPurple = fallbackString(pack.Purple, defaultColorPurple)
	colorRed = fallbackString(pack.Red, defaultColorRed)
	colorYellow = fallbackString(pack.Yellow, defaultColorYellow)

	subtle = lipgloss.AdaptiveColor{Light: fallbackString(pack.SubtleLight, fallbackString(pack.Comment, defaultSubtleLight)), Dark: fallbackString(pack.SubtleDark, fallbackString(pack.Comment, defaultSubtleDark))}
	highlight = lipgloss.AdaptiveColor{Light: fallbackString(pack.HighlightLight, fallbackString(pack.Purple, fallbackString(pack.Pink, defaultHighlightLight))), Dark: fallbackString(pack.HighlightDark, fallbackString(pack.Purple, fallbackString(pack.Pink, defaultHighlightDark)))}
	selectionBg = lipgloss.AdaptiveColor{Light: fallbackString(pack.SelectionLight, defaultSelectionLight), Dark: fallbackString(pack.SelectionDark, defaultSelectionDark)}
	special = lipgloss.AdaptiveColor{Light: fallbackString(pack.SpecialLight, fallbackString(pack.Cyan, defaultSpecialLight)), Dark: fallbackString(pack.SpecialDark, fallbackString(pack.Cyan, defaultSpecialDark))}
	text = lipgloss.AdaptiveColor{
		Light: fallbackString(pack.TextLight, fallbackString(pack.Foreground, defaultTextLight)),
		Dark:  fallbackString(pack.TextDark, fallbackString(pack.Foreground, defaultTextDark)),
	}

	colorGitModified = lipgloss.Color(fallbackString(pack.GitModified, fallbackString(pack.Yellow, defaultColorGitModified)))
	colorGitUntracked = lipgloss.Color(fallbackString(pack.GitUntracked, fallbackString(pack.Green, defaultColorGitUntracked)))
	colorGitAdded = lipgloss.Color(fallbackString(pack.GitAdded, fallbackString(pack.Green, defaultColorGitAdded)))
	colorGitDeleted = lipgloss.Color(fallbackString(pack.GitDeleted, fallbackString(pack.Red, defaultColorGitDeleted)))
	colorGitIgnored = lipgloss.Color(fallbackString(pack.GitIgnored, fallbackString(pack.Comment, defaultColorGitIgnored)))
	colorGitSymlink = lipgloss.Color(fallbackString(pack.GitSymlink, fallbackString(pack.Cyan, defaultColorGitSymlink)))
	colorGitStaged = lipgloss.Color(fallbackString(pack.GitStaged, fallbackString(pack.Purple, defaultColorGitStaged)))

	rebuildStyles()
}

// promptBadgeForeground selects a legible label color independently for the
// light and dark accent colors. This keeps COMMAND and SEARCH visible even
// when a user theme pairs its highlight with the same color as the app canvas.
func promptBadgeForeground() lipgloss.AdaptiveColor {
	return contrastingAdaptiveForeground(highlight)
}

func contrastingAdaptiveForeground(background lipgloss.AdaptiveColor) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{
		Light: contrastingForeground(background.Light),
		Dark:  contrastingForeground(background.Dark),
	}
}

func contrastingForeground(background string) string {
	background = strings.TrimPrefix(background, "#")
	if len(background) != 6 {
		return colorFg
	}
	channels := [3]float64{}
	for index := range channels {
		channel, err := strconv.ParseUint(background[index*2:index*2+2], 16, 8)
		if err != nil {
			return colorFg
		}
		value := float64(channel) / 255
		if value <= 0.04045 {
			channels[index] = value / 12.92
		} else {
			channels[index] = math.Pow((value+0.055)/1.055, 2.4)
		}
	}
	luminance := 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2]
	if luminance > 0.179 {
		return "#000000"
	}
	return "#ffffff"
}

func ApplyBorderStyle(name string) {
	switch name {
	case "normal":
		configuredBorder = lipgloss.NormalBorder()
	case "thick":
		configuredBorder = lipgloss.ThickBorder()
	case "double":
		configuredBorder = lipgloss.DoubleBorder()
	case "ascii":
		configuredBorder = lipgloss.ASCIIBorder()
	default:
		configuredBorder = lipgloss.RoundedBorder()
	}
	rebuildStyles()
}

func rebuildStyles() {
	borderStyle = lipgloss.NewStyle().Foreground(subtle)
	activeBorder = lipgloss.NewStyle().Border(configuredBorder).BorderForeground(highlight)
	normalBorder = lipgloss.NewStyle().Border(configuredBorder).BorderForeground(subtle)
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
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(colorComment))
	modeIndicatorStyle = lipgloss.NewStyle().Foreground(highlight).Bold(true)
}

func applyConfiguredBackground(rendered string, width, height int) string {
	if configuredBackground == "" || width <= 0 || height <= 0 {
		return rendered
	}
	return lipgloss.NewStyle().Width(width).Height(height).Background(lipgloss.Color(configuredBackground)).Render(rendered)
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
