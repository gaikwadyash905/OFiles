package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/config"
)

func TestApplyThemePackMapsPaletteIntoVisibleStyles(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	ApplyThemePack(config.ThemePackConfig{
		Background: "#111111",
		Foreground: "#eeeeee",
		Comment:    "#777777",
		Purple:     "#aa00ff",
		Cyan:       "#00ccff",
		Green:      "#00dd00",
		Yellow:     "#dddd00",
		Red:        "#dd0000",
	})

	if configuredBackground != "#111111" {
		t.Fatalf("configured background = %q", configuredBackground)
	}
	if got := text.Dark; got != "#eeeeee" {
		t.Errorf("dark text color = %q, want foreground palette color", got)
	}
	if got := highlight.Dark; got != "#aa00ff" {
		t.Errorf("active highlight = %q, want purple palette color", got)
	}
	if got := subtle.Dark; got != "#777777" {
		t.Errorf("subtle color = %q, want comment palette color", got)
	}
	if got := string(colorGitSymlink); got != "#00ccff" {
		t.Errorf("symlink color = %q, want cyan palette color", got)
	}
	if got := string(colorGitModified); got != "#dddd00" {
		t.Errorf("modified color = %q, want yellow palette color", got)
	}
	if got := string(colorGitDeleted); got != "#dd0000" {
		t.Errorf("deleted color = %q, want red palette color", got)
	}
	if got := statusStyle.GetForeground(); got != lipgloss.Color("#777777") {
		t.Errorf("status bar color = %v, want comment palette color", got)
	}
	if got := errorStyle.GetForeground(); got != lipgloss.Color("#dd0000") {
		t.Errorf("error color = %v, want red palette color", got)
	}
	if got, want := failedJobStatusColor(), (lipgloss.AdaptiveColor{Light: "#dd0000", Dark: "#dd0000"}); got != want {
		t.Errorf("failed job status color = %#v, want %#v", got, want)
	}
}

func TestPromptBadgeForegroundContrastsWithBothPaletteVariants(t *testing.T) {
	got := contrastingAdaptiveForeground(lipgloss.AdaptiveColor{Light: "#ffffff", Dark: "#111111"})
	if got.Light != "#000000" {
		t.Errorf("light prompt foreground = %q, want black on white", got.Light)
	}
	if got.Dark != "#ffffff" {
		t.Errorf("dark prompt foreground = %q, want white on dark", got.Dark)
	}
	if got := contrastingForeground("#777777"); got != "#000000" {
		t.Errorf("mid-tone prompt foreground = %q, want the higher-contrast black", got)
	}
}

func TestGitStatusColumnsUseTheirConfiguredPaletteColors(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	ApplyThemePack(config.ThemePackConfig{
		GitModified:  "#111111",
		GitUntracked: "#222222",
		GitAdded:     "#333333",
		GitDeleted:   "#444444",
		GitStaged:    "#555555",
	})
	for _, test := range []struct {
		name   string
		code   byte
		staged bool
		want   lipgloss.TerminalColor
	}{
		{name: "staged column", code: 'M', staged: true, want: lipgloss.Color("#555555")},
		{name: "worktree modification", code: 'M', want: lipgloss.Color("#111111")},
		{name: "worktree addition", code: 'A', want: lipgloss.Color("#333333")},
		{name: "worktree deletion", code: 'D', want: lipgloss.Color("#444444")},
		{name: "untracked", code: '?', want: lipgloss.Color("#222222")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := gitStatusColumnStyle(test.code, test.staged).GetForeground(); got != test.want {
				t.Fatalf("Git status color = %v, want %v", got, test.want)
			}
		})
	}
}

func TestFileListGitTagsUseTheirConfiguredPaletteColors(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	ApplyThemePack(config.ThemePackConfig{
		GitModified:  "#111111",
		GitUntracked: "#222222",
		GitAdded:     "#333333",
		GitDeleted:   "#444444",
		GitIgnored:   "#555555",
		GitSymlink:   "#666666",
	})
	tests := []struct {
		tag  string
		want lipgloss.TerminalColor
	}{
		{"M", lipgloss.Color("#111111")},
		{"U", lipgloss.Color("#222222")},
		{"A", lipgloss.Color("#333333")},
		{"D", lipgloss.Color("#444444")},
		{"I", lipgloss.Color("#555555")},
		{"L", lipgloss.Color("#666666")},
	}
	for _, test := range tests {
		if got := gitStatusTagStyle(test.tag).GetForeground(); got != test.want {
			t.Errorf("tag %q foreground = %v, want %v", test.tag, got, test.want)
		}
	}
}

func TestVisualRangeUsesConfiguredSelectionColors(t *testing.T) {
	defer ApplyThemePack(config.ThemePackConfig{})
	ApplyThemePack(config.ThemePackConfig{
		TextLight:      "#111111",
		TextDark:       "#222222",
		SelectionLight: "#333333",
		SelectionDark:  "#444444",
	})
	style := visualRangeStyle()
	if got, want := style.GetForeground(), text; got != want {
		t.Errorf("visual selection text color = %v, want %#v", got, want)
	}
	if got, want := style.GetBackground(), selectionBg; got != want {
		t.Errorf("visual selection background = %v, want %#v", got, want)
	}
}

func TestApplyBorderStyleChangesPanelAndPopupBorders(t *testing.T) {
	defer ApplyBorderStyle("rounded")
	ApplyBorderStyle("ascii")
	rendered := activeBorder.Render("panel")
	if !strings.Contains(rendered, "+") {
		t.Fatalf("ASCII panel border = %q, want ASCII corners", rendered)
	}
}
