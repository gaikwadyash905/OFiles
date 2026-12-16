package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestFileMetadataShowsModificationTimeWhenAvailable(t *testing.T) {
	modified := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	var rendered strings.Builder
	writeFileMetadata(&rendered, models.FileInfo{Name: "report.txt", Size: 12, Mode: "-rw-r--r--", ModTime: modified}, 60)
	if got := rendered.String(); !strings.Contains(got, "Modified:") || !strings.Contains(got, "2025-01-02") {
		t.Fatalf("metadata omitted modification time: %q", got)
	}

	rendered.Reset()
	writeFileMetadata(&rendered, models.FileInfo{Name: "synthetic", Size: 0}, 60)
	if strings.Contains(rendered.String(), "Modified:") {
		t.Fatalf("zero modification time should be omitted: %q", rendered.String())
	}
}

func TestFileMetadataShowsSymlinkTargetSafely(t *testing.T) {
	var rendered strings.Builder
	writeFileMetadata(&rendered, models.FileInfo{
		Name: "shortcut", IsSymlink: true, LinkTarget: "../some\nfile",
	}, 60)
	if got := rendered.String(); !strings.Contains(got, `Target: ../some\x0afile`) {
		t.Fatalf("symlink target was missing or unsafe: %q", got)
	}
}

func TestDirectoryPreviewShowsEntryCountAndSymlinkTarget(t *testing.T) {
	state := models.UIState{
		Cwd:         "/tmp",
		Files:       []models.FileInfo{{Name: "linked-dir", IsDir: true, IsSymlink: true, LinkTarget: "../real-dir", Mode: "Lrwxrwxrwx"}},
		ChildFiles:  []models.FileInfo{{Name: "one"}, {Name: "two"}},
		ShowPreview: true,
		Width:       120, Height: 30,
	}
	rendered := renderMillerLayout(state, DefaultKeyHints())
	for _, want := range []string{"Directory: linked-dir", "Items: 2", "Target: ../real-dir"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("directory preview omitted %q: %q", want, rendered)
		}
	}
}

func TestTruncateUsesTerminalCellWidth(t *testing.T) {
	for _, input := range []string{"界界界", "🙂🙂🙂", "a界b界c"} {
		got := truncate(input, 4)
		if width := ansi.StringWidth(got); width > 4 {
			t.Errorf("truncate(%q) = %q with width %d; want at most 4 cells", input, got, width)
		}
		if !strings.HasSuffix(got, "…") {
			t.Errorf("truncate(%q) = %q; want truncation marker", input, got)
		}
	}
	if got := truncate("界界", 4); got != "界界" {
		t.Fatalf("exact-width CJK string truncated to %q", got)
	}
}

func TestFileSizeColumnRespectsAvailableWidth(t *testing.T) {
	state := models.UIState{
		Cwd: "/tmp", Files: []models.FileInfo{{Name: "report.txt", Size: 1024}},
		AllFiles:  []models.FileInfo{{Name: "report.txt", Size: 1024}},
		ShowSizes: true, Width: 120, Height: 30,
	}
	wide := renderMillerLayout(state, DefaultKeyHints())
	if !strings.Contains(wide, "1.0K") {
		t.Fatalf("wide file list omitted size column: %q", wide)
	}

	state.Width = 30
	narrow := renderMillerLayout(state, DefaultKeyHints())
	if strings.Contains(narrow, "1.0K") {
		t.Fatalf("narrow file list should hide size column: %q", narrow)
	}

	for _, width := range []int{72, 80, 120} {
		state.Width = width
		state.Files[0].Name = "界-very-long-file-name-that-needs-truncation.txt"
		state.ShowIcons = true
		rendered := renderMillerLayout(state, DefaultKeyHints())
		for lineNumber, line := range strings.Split(rendered, "\n") {
			if lineWidth := ansi.StringWidth(line); lineWidth > width {
				t.Errorf("width %d line %d occupies %d cells: %q", width, lineNumber+1, lineWidth, line)
			}
		}
	}
}

func TestVisualSelectionCountAppearsInStatus(t *testing.T) {
	state := models.UIState{
		Cwd: "/tmp", Files: []models.FileInfo{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}},
		Mode: models.ModeVisual, VisualAnchor: 1, Cursor: 3, Width: 80, Height: 24,
	}
	if got := visualSelectionCount(state); got != 3 {
		t.Fatalf("forward visual selection count = %d, want 3", got)
	}
	state.VisualAnchor, state.Cursor = 3, 1
	if got := visualSelectionCount(state); got != 3 {
		t.Fatalf("reverse visual selection count = %d, want 3", got)
	}
	if got := renderMillerLayout(state, DefaultKeyHints()); !strings.Contains(got, "VISUAL: 3 selected") {
		t.Fatalf("visual selection count is missing from status: %q", got)
	}
}

func TestDataBackedPopupsEscapeTerminalControls(t *testing.T) {
	attack := "\x1b]52;c;clipboard\x07"
	wantVisible := `\x1b]52;c;clipboard\x07`
	state := models.UIState{
		Width:        120,
		Height:       36,
		Jobs:         []*models.Job{{Action: "copy", CurrentFile: attack, Error: attack, Warnings: []string{attack}}},
		Favourites:   []string{attack},
		Mounts:       []string{attack},
		GitConflicts: []string{attack},
	}
	for name, rendered := range map[string]string{
		"jobs":       renderJobQueuePopup(state),
		"favourites": renderFavouritesPopup(state),
		"mounts":     renderMountsPopup(state),
		"conflicts":  renderGitConflictPopup(state),
	} {
		if strings.Contains(rendered, attack) {
			t.Errorf("%s popup retained a terminal control sequence", name)
		}
		if !strings.Contains(rendered, wantVisible) {
			t.Errorf("%s popup hid the escaped control characters: %q", name, rendered)
		}
	}
}

func TestRenderMillerLayoutVirtualizesHugeDirectories(t *testing.T) {
	files := make([]models.FileInfo, 50000)
	for i := range files {
		files[i] = models.FileInfo{Name: fmt.Sprintf("file%05d.txt", i)}
	}

	state := models.UIState{
		Cwd:      "/tmp",
		AllFiles: files,
		Files:    files,
		Cursor:   0,
		Width:    120,
		Height:   40,
	}

	rendered := renderMillerLayout(state, DefaultKeyHints())
	if strings.Contains(rendered, "file49999.txt") {
		t.Fatalf("render should only include the visible viewport, but it contained the last file")
	}
	if !strings.Contains(rendered, "file00000.txt") {
		t.Fatalf("render should include the first visible file")
	}
}

func TestMillerLayoutFitsTerminalBreakpoints(t *testing.T) {
	for _, size := range [][2]int{{20, 6}, {28, 9}, {50, 16}, {71, 20}, {72, 24}, {80, 24}, {120, 40}} {
		state := models.UIState{
			Cwd:      "/tmp/work",
			Files:    []models.FileInfo{{Name: "selected-file.txt"}, {Name: "another-file.txt"}},
			AllFiles: []models.FileInfo{{Name: "selected-file.txt"}, {Name: "another-file.txt"}},
			Width:    size[0], Height: size[1], ShowPreview: true,
		}
		rendered := renderMillerLayout(state, DefaultKeyHints())
		if width, height := lipgloss.Width(rendered), lipgloss.Height(rendered); width > size[0] || height > size[1] {
			t.Errorf("terminal %dx%d rendered as %dx%d", size[0], size[1], width, height)
		}
	}
}

func TestFileNavigationKeepsSelectionVisibleOnShortTerminals(t *testing.T) {
	app, _ := createTestApp(t)
	files := make([]models.FileInfo, 20)
	for i := range files {
		files[i] = models.FileInfo{Name: fmt.Sprintf("file-%02d.txt", i)}
	}
	app.state.Files = files
	app.state.AllFiles = files
	app.state.Cursor = 5
	app.state.Offset = 0
	app.state.Height = 24
	app.Update(tea.WindowSizeMsg{Width: 28, Height: 6})
	if app.state.Offset != app.state.Cursor {
		t.Fatalf("resize left cursor outside the viewport: cursor=%d offset=%d", app.state.Cursor, app.state.Offset)
	}
	if rendered := renderMillerLayout(app.state, DefaultKeyHints()); !strings.Contains(rendered, "file-05.txt") {
		t.Fatalf("selected file disappeared after resize: %q", rendered)
	}

	app.state.Cursor = 0
	app.state.Offset = 0
	for i := 0; i < 5; i++ {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	}
	if app.state.Cursor != 5 || app.state.Offset != 5 {
		t.Fatalf("short-screen navigation lost selection: cursor=%d offset=%d", app.state.Cursor, app.state.Offset)
	}
	if rendered := renderMillerLayout(app.state, DefaultKeyHints()); !strings.Contains(rendered, "file-05.txt") {
		t.Fatalf("selected file is not visible after navigation: %q", rendered)
	}
}

func TestEmptyStatesExplainNextAction(t *testing.T) {
	for _, tc := range []struct {
		search          string
		all             []models.FileInfo
		message, action string
	}{
		{message: "Empty folder", action: "create file or folder"},
		{search: "/absent", message: "No matching files", action: "Esc clear filter"},
		{all: []models.FileInfo{{Name: ".hidden"}}, message: "Only hidden files", action: "zh show hidden files"},
	} {
		state := models.UIState{Cwd: "/tmp", Width: 120, Height: 30, Search: tc.search, AllFiles: tc.all}
		got := renderMillerLayout(state, DefaultKeyHints())
		if !strings.Contains(got, tc.message) || !strings.Contains(got, tc.action) {
			t.Fatalf("missing empty-state guidance %q / %q", tc.message, tc.action)
		}
	}
}

func TestMillerLayoutRendersFilesystemControlsVisibly(t *testing.T) {
	state := models.UIState{
		Cwd:   "/tmp",
		Files: []models.FileInfo{{Name: "evil\n\x1b]52;x\u202ereport.exe"}},
		Width: 120, Height: 30,
	}
	rendered := renderMillerLayout(state, DefaultKeyHints())
	if !strings.Contains(rendered, `evil\x0a\x1b]52;x\u202ereport.exe`) {
		t.Fatalf("expected filename controls to appear escaped; rendered %q", rendered)
	}
}

func TestFinderPopupEscapesFilesystemControls(t *testing.T) {
	state := models.UIState{Width: 100, FzfResults: []string{"nested\n\x1b]52;x"}}
	hints := DefaultKeyHints()
	hints.FinderUp, hints.FinderDown = "alt+k", "alt+j"
	rendered := renderFzfPopup(state, hints)
	if !strings.Contains(rendered, `nested\x0a\x1b]52;x`) {
		t.Fatalf("expected finder result controls to appear escaped; rendered %q", rendered)
	}
	if !strings.Contains(rendered, "alt+k/alt+j move") {
		t.Fatalf("finder popup omitted configured navigation hints: %q", rendered)
	}
}

func TestCurrentFolderFinderShowsTotalMatchesWhenResultsAreCapped(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {60, 16}} {
		state := models.UIState{
			Width: size[0], Height: size[1], FzfQuery: "needle", FzfMatchCount: 250,
			FzfResults: make([]string, 200),
		}
		for i := range state.FzfResults {
			state.FzfResults[i] = fmt.Sprintf("needle-%03d.txt", i)
		}
		rendered := renderFzfPopup(state, DefaultKeyHints())
		if !strings.Contains(rendered, "250 matches · top 200 shown") {
			t.Fatalf("finder at %dx%d did not explain its capped result list: %q", size[0], size[1], rendered)
		}
		if !strings.Contains(rendered, "ctrl+p/ctrl+n move") {
			t.Fatalf("finder at %dx%d omitted navigation hints: %q", size[0], size[1], rendered)
		}
		if width, height := lipgloss.Width(rendered), lipgloss.Height(rendered); width > size[0] || height > size[1] {
			t.Fatalf("finder popup at %dx%d rendered as %dx%d", size[0], size[1], width, height)
		}
	}
	state := models.UIState{Width: 100, Height: 30, FzfMatchCount: 1, FzfResults: []string{"needle.txt"}}
	rendered := renderFzfPopup(state, DefaultKeyHints())
	if !strings.Contains(rendered, "1 match") || strings.Contains(rendered, "1 matches") {
		t.Fatalf("finder singular match label = %q", rendered)
	}
}

func TestMillerLayoutDistinguishesInvalidUTF8Filenames(t *testing.T) {
	filename := string([]byte{'a', 0xff, '.', 't', 'x', 't'})
	state := models.UIState{Cwd: "/tmp", Files: []models.FileInfo{{Name: filename}}, Width: 100, Height: 24}
	rendered := renderMillerLayout(state, DefaultKeyHints())
	if !strings.Contains(rendered, `a\xff.txt`) {
		t.Fatalf("invalid UTF-8 filename was not shown distinctly: %q", rendered)
	}
}

func TestPopupsStayInsideNarrowTerminal(t *testing.T) {
	state := models.UIState{Width: 28, Height: 9}
	main := renderMillerLayout(state, DefaultKeyHints())
	if width, height := lipgloss.Width(main), lipgloss.Height(main); width > state.Width || height > state.Height {
		t.Fatalf("main layout exceeds terminal: %dx%d", width, height)
	}
	popups := map[string]string{
		"finder":     renderFzfPopup(state, DefaultKeyHints()),
		"jobs":       renderJobQueuePopup(state),
		"shell":      renderShellOutputPopup(state, DefaultKeyHints()),
		"favourites": renderFavouritesPopup(state),
		"mounts":     renderMountsPopup(state),
		"git changes": renderGitChangesPopup(models.UIState{
			Width: 28, Height: 9, GitChanges: []models.GitChange{{Path: "src/main.go", Status: " M"}},
		}),
		"git conflicts":   renderGitConflictPopup(state),
		"command palette": renderCommandPaletteOverlay(state, DefaultKeyHints()),
		"macro recording": renderMacroRecordingPrompt(state),
		"macro play":      renderMacroPlayOverlay(state, DefaultKeyHints()),
		"key help":        renderKeyHelpOverlay(state, DefaultKeyHints(), ""),
	}
	for name, rendered := range popups {
		if width := lipgloss.Width(rendered); width > state.Width {
			t.Errorf("%s popup width %d exceeds terminal width %d", name, width, state.Width)
		}
		if height := lipgloss.Height(rendered); height > state.Height {
			t.Errorf("%s popup height %d exceeds terminal height %d", name, height, state.Height)
		}
	}

	finderState := state
	finderState.FzfResults = make([]string, 100)
	for i := range finderState.FzfResults {
		finderState.FzfResults[i] = fmt.Sprintf("path/%d.txt", i)
	}
	finderState.FzfCursor = 99
	if rendered := renderFzfPopup(finderState, DefaultKeyHints()); !strings.Contains(rendered, "path/99.txt") {
		t.Fatal("short finder popup clipped the selected result")
	}
	state.Mode = models.ModeFZF
	if rendered := renderMillerLayout(state, DefaultKeyHints()); lipgloss.Width(rendered) > state.Width || lipgloss.Height(rendered) > state.Height {
		t.Fatalf("placed finder exceeds terminal: %dx%d", lipgloss.Width(rendered), lipgloss.Height(rendered))
	}
	for _, mode := range []models.Mode{models.ModeCommandPalette, models.ModeMacroRecord, models.ModeMacroPlay} {
		app := &App{state: state, hints: DefaultKeyHints()}
		app.state.Mode = mode
		rendered := app.View()
		if lipgloss.Width(rendered) > state.Width || lipgloss.Height(rendered) > state.Height {
			t.Errorf("mode %v exceeds terminal: %dx%d", mode, lipgloss.Width(rendered), lipgloss.Height(rendered))
		}
	}
	help := renderKeyHelpOverlay(models.UIState{Width: 80, Height: 24}, DefaultKeyHints(), "")
	for _, expected := range []string{"Keyboard Help", "Leader:", "v range", "z h hidden", "s n/s/m/e sort", "d d trash", "d D permanent delete prompt", ":profile rice", ":theme palette", ":ln symlink", ":undo", ":rename-regex", ":restore", ":gfiles changes", "lowercase ignores case", "uppercase matches case", "ctrl+e scroll down", "ctrl+y scroll up", "Fuzzy results: ctrl+p up, ctrl+n down"} {
		if !strings.Contains(help, expected) {
			t.Errorf("key help modal omitted %q: %q", expected, help)
		}
	}
	compactHelp := renderKeyHelpOverlay(models.UIState{Width: 60, Height: 16}, DefaultKeyHints(), "")
	if !strings.Contains(compactHelp, "FZF ctrl+p/ctrl+n") {
		t.Errorf("compact keyboard help omitted fuzzy navigation keys: %q", compactHelp)
	}
}

func TestGitChangesPopupRendersStatusAndRepositoryRelativePath(t *testing.T) {
	state := models.UIState{
		Width:  80,
		Height: 24,
		GitChanges: []models.GitChange{
			{Path: "src/main.go", Status: " M"},
			{Path: "assets/new.svg", Status: "??"},
		},
	}
	view := renderGitChangesPopup(state)
	for _, expected := range []string{" M ", "??", "src/main.go", "assets/new.svg"} {
		if !strings.Contains(view, expected) {
			t.Errorf("Git changes popup omitted %q: %q", expected, view)
		}
	}
}

func TestPadLinesProducesRequestedVisualHeight(t *testing.T) {
	for _, content := range []string{"", "one\ntwo", "one\ntwo\n"} {
		got := lipgloss.Height(padLines(content, 4))
		if got != 4 {
			t.Errorf("padLines(%q, 4) height = %d, want 4", content, got)
		}
	}
}

func TestMillerColumnWidthsFollowConfiguredRatios(t *testing.T) {
	parent, current, preview := allocateMillerColumnWidths(120, models.LayoutRatios{Parent: 1, Current: 5, Preview: 4})
	if parent != 12 || current != 60 || preview != 48 {
		t.Fatalf("configured Miller widths = %d/%d/%d, want 12/60/48", parent, current, preview)
	}
	parent, current, preview = allocateMillerColumnWidths(120, models.LayoutRatios{})
	if parent != 24 || current != 60 || preview != 36 {
		t.Fatalf("default Miller widths = %d/%d/%d, want 24/60/36", parent, current, preview)
	}
}

func TestMillerGeometryMatchesKittyPreviewPlacement(t *testing.T) {
	tests := []struct {
		name    string
		state   models.UIState
		visible bool
	}{
		{name: "wide default chrome", state: models.UIState{Width: 80, Height: 24, ShowPreview: true}, visible: true},
		{name: "wide minimal chrome", state: models.UIState{Width: 80, Height: 24, ShowPreview: true, MinimalChrome: true}, visible: true},
		{name: "narrow stacked", state: models.UIState{Width: 60, Height: 16, ShowPreview: true}, visible: true},
		{name: "narrow too short", state: models.UIState{Width: 60, Height: 8, ShowPreview: true}, visible: false},
		{name: "Lua custom ratios", state: models.UIState{Width: 80, Height: 24, ShowPreview: true, LayoutRatios: models.LayoutRatios{Parent: 1, Current: 7, Preview: 2}}, visible: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := calculateMillerGeometry(tc.state)
			if g.PreviewVisible != tc.visible {
				t.Fatalf("preview visible = %v, want %v", g.PreviewVisible, tc.visible)
			}
			if !tc.visible {
				return
			}
			if g.PreviewX < 1 || g.PreviewY < 1 || g.PreviewContentWidth < 1 || g.PreviewContentHeight < 1 {
				t.Fatalf("invalid Kitty placement: %+v", g)
			}
			if tc.state.MinimalChrome && g.PreviewY != 1 {
				t.Fatalf("minimal chrome Kitty y = %d, want 1", g.PreviewY)
			}
			if g.Narrow && g.PreviewY != g.ChromeHeight+g.CurrentBoxHeight+3 {
				t.Fatalf("stacked Kitty y = %d, want %d", g.PreviewY, g.ChromeHeight+g.CurrentBoxHeight+3)
			}
			if tc.name == "Lua custom ratios" && (g.PreviewX != 65 || g.PreviewContentWidth != 12) {
				t.Fatalf("custom-ratio Kitty geometry x=%d width=%d, want 65/12", g.PreviewX, g.PreviewContentWidth)
			}
		})
	}
}

func TestNarrowLayoutStacksPreviewAndFitsTerminal(t *testing.T) {
	state := models.UIState{
		Cwd:             "/tmp/work",
		Files:           []models.FileInfo{{Name: "alpha.txt"}},
		AllFiles:        []models.FileInfo{{Name: "alpha.txt"}},
		Cursor:          0,
		Width:           60,
		Height:          16,
		ShowPreview:     true,
		PreviewDiffText: "preview line one\npreview line two\npreview line three\npreview line four",
		Staged:          map[string]bool{},
	}
	rendered := renderMillerLayout(state, DefaultKeyHints())
	if !strings.Contains(rendered, "alpha.txt") || !strings.Contains(rendered, "preview line one") {
		t.Fatalf("narrow stacked layout omitted the selection or preview: %q", rendered)
	}
	if width, height := lipgloss.Width(rendered), lipgloss.Height(rendered); width > state.Width || height > state.Height {
		t.Fatalf("narrow stacked layout is %dx%d, exceeds %dx%d", width, height, state.Width, state.Height)
	}
}

func TestNarrowLayoutShowsSessionThemeFeedback(t *testing.T) {
	state := models.UIState{
		Cwd: "/tmp/work", Files: []models.FileInfo{{Name: "alpha.txt"}},
		AllFiles: []models.FileInfo{{Name: "alpha.txt"}}, Cursor: 0,
		Width: 60, Height: 16, ShowPreview: true,
		Message: `Applied theme "nord" for this session`,
		Staged:  map[string]bool{},
	}
	rendered := renderMillerLayout(state, DefaultKeyHints())
	if !strings.Contains(rendered, `Applied theme "nord"`) {
		t.Fatalf("narrow layout omitted session theme feedback: %q", rendered)
	}
}

func TestNarrowPreviewViewportMatchesStackedPane(t *testing.T) {
	state := models.UIState{Width: 60, Height: 16, ShowPreview: true}
	if got := previewViewportHeight(state); got != 4 {
		t.Fatalf("60x16 preview viewport = %d, want 4", got)
	}
	app, _ := createTestApp(t)
	app.state.Width, app.state.Height = state.Width, state.Height
	app.state.ShowPreview = true
	app.state.PreviewDiffText = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten"
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	if app.state.PreviewOffset != 1 {
		t.Fatalf("narrow ctrl+e offset = %d, want 1", app.state.PreviewOffset)
	}
}

func TestViewportsTrackPromptAndMinimalChrome(t *testing.T) {
	base := models.UIState{Width: 80, Height: 24, ShowPreview: true}
	normal := calculateMillerGeometry(base)
	if got := fileListPageSize(base); got != normal.CurrentBoxHeight {
		t.Fatalf("normal page size = %d, want rendered current pane height %d", got, normal.CurrentBoxHeight)
	}
	base.Mode = models.ModeCommand
	command := calculateMillerGeometry(base)
	if got := fileListPageSize(base); got != command.CurrentBoxHeight || got >= normal.CurrentBoxHeight {
		t.Fatalf("command page size = %d, want prompt-aware height %d below normal %d", got, command.CurrentBoxHeight, normal.CurrentBoxHeight)
	}
	if got := previewViewportHeight(base); got != command.PreviewBoxHeight {
		t.Fatalf("command preview viewport = %d, want rendered height %d", got, command.PreviewBoxHeight)
	}
	base.MinimalChrome = true
	base.Mode = models.ModeNormal
	minimal := calculateMillerGeometry(base)
	if got := fileListPageSize(base); got != minimal.CurrentBoxHeight || got <= normal.CurrentBoxHeight {
		t.Fatalf("minimal page size = %d, want chrome-free height %d above normal %d", got, minimal.CurrentBoxHeight, normal.CurrentBoxHeight)
	}

	base.Mode = models.ModeCommand
	base.Message = "Commands: ga, gbr, gcb"
	feedback := calculateMillerGeometry(base)
	if feedback.FooterVisible || feedback.CurrentBoxHeight >= minimal.CurrentBoxHeight {
		t.Fatalf("minimal command completion geometry = %+v, want an inline hint row and reduced list viewport", feedback)
	}
	if rendered := renderMillerLayout(base, DefaultKeyHints()); !strings.Contains(rendered, "Commands: ga, gbr, gcb") {
		t.Fatalf("minimal command completion feedback is not rendered: %q", rendered)
	}
}

func TestCompactKeyHelpFitsNarrowTerminalAndRetainsCommonActions(t *testing.T) {
	state := models.UIState{Width: 60, Height: 16}
	help := renderKeyHelpOverlay(state, DefaultKeyHints(), "")
	if width, height := lipgloss.Width(help), lipgloss.Height(help); width > state.Width || height > state.Height {
		t.Fatalf("compact help exceeds terminal: %dx%d for %dx%d", width, height, state.Width, state.Height)
	}
	for _, expected := range []string{"Keyboard Help", "Forward ctrl+i", "Jobs ctrl+j", "Open enter", "Command :", "Search /", "lower:any case", "Upper:exact", "Find", "Palette", "Config f5", "Paste", "Yank y y copy", "y m move", "Delete", ":profile", ":theme", ":undo", ":trash", ":restore", ":gfiles", ":gbr", "Preview scroll", "? help", "Press ? / Esc to close"} {
		if !strings.Contains(help, expected) {
			t.Errorf("compact help omitted %q: %q", expected, help)
		}
	}
	if strings.Count(help, "favourites") != 1 {
		t.Errorf("compact help should list favourites once: %q", help)
	}
}

func TestFuzzyPickerRowsStayInsideTerminalAfterHighlighting(t *testing.T) {
	state := models.UIState{
		Width:              80,
		Height:             24,
		FavouritesSearch:   true,
		FavouritesQuery:    "readme",
		FavouritesFiltered: []string{"Docs/README.md", "docs/readme.md"},
		MountsSearch:       true,
		MountsQuery:        "storage",
		MountsFiltered:     []string{"/mnt/storage"},
		MacroPlayQuery:     "bldapp",
		MacroPlayResults:   []string{"build-app"},
	}
	for name, rendered := range map[string]string{
		"favourites": renderFavouritesPopup(state),
		"mounts":     renderMountsPopup(state),
		"macro play": renderMacroPlayOverlay(state, DefaultKeyHints()),
	} {
		if width := lipgloss.Width(rendered); width > state.Width {
			t.Errorf("%s picker width %d exceeds terminal width %d", name, width, state.Width)
		}
		if height := lipgloss.Height(rendered); height > state.Height {
			t.Errorf("%s picker height %d exceeds terminal height %d", name, height, state.Height)
		}
	}
}
