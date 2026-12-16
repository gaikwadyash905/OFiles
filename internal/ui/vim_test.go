package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func createTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("alpha content"), 0o644); err != nil {
		t.Fatalf("failed creating alpha.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "beta.txt"), []byte("beta content long long long"), 0o644); err != nil {
		t.Fatalf("failed creating beta.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gamma.txt"), []byte("gamma"), 0o644); err != nil {
		t.Fatalf("failed creating gamma.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatalf("failed creating .hidden.txt: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatalf("failed creating subdir: %v", err)
	}

	files, err := fs.ListDir(dir)
	if err != nil {
		t.Fatalf("ListDir failed: %v", err)
	}

	app := &App{
		state: models.UIState{
			Cwd:      dir,
			AllFiles: files,
			Files:    files,
			Cursor:   0,
			Mode:     models.ModeNormal,
			Staged:   make(map[string]bool),
			Width:    100,
			Height:   30,
		},
		keys:  DefaultKeyMap(),
		hints: DefaultKeyHints(),
	}
	app.applySearch()
	return app, dir
}

func sendKey(app *App, k string) *App {
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	if keyMsg, ok := parseSpecialKeyMsg(k); ok {
		model, _ = app.Update(keyMsg)
	}
	return model.(*App)
}

func parseSpecialKeyMsg(k string) (tea.KeyMsg, bool) {
	switch k {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}, true
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}, true
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}, true
	case "ctrl+d":
		return tea.KeyMsg{Type: tea.KeyCtrlD}, true
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}, true
	case "ctrl+f":
		return tea.KeyMsg{Type: tea.KeyCtrlF}, true
	case "ctrl+b":
		return tea.KeyMsg{Type: tea.KeyCtrlB}, true
	}
	return tea.KeyMsg{}, false
}

func TestVimMotions(t *testing.T) {
	app, _ := createTestApp(t)
	if len(app.state.Files) < 3 {
		t.Fatalf("expected at least 3 files, got %d", len(app.state.Files))
	}

	// Move down with j
	app = sendKey(app, "j")
	if app.state.Cursor != 1 {
		t.Errorf("expected cursor 1 after j, got %d", app.state.Cursor)
	}

	// G should jump to bottom
	app = sendKey(app, "G")
	if app.state.Cursor != len(app.state.Files)-1 {
		t.Errorf("expected cursor at bottom (%d), got %d", len(app.state.Files)-1, app.state.Cursor)
	}

	// gg sequence should jump to top
	app = sendKey(app, "g")
	if app.state.PendingKey != "g" {
		t.Errorf("expected pending key 'g', got %q", app.state.PendingKey)
	}
	app = sendKey(app, "g")
	if app.state.Cursor != 0 {
		t.Errorf("expected cursor 0 after gg, got %d", app.state.Cursor)
	}
}

func TestVimVisualMode(t *testing.T) {
	app, dir := createTestApp(t)

	// Enter visual mode with v
	app = sendKey(app, "v")
	if app.state.Mode != models.ModeVisual {
		t.Fatalf("expected ModeVisual, got %v", app.state.Mode)
	}
	if app.state.VisualAnchor != 0 {
		t.Errorf("expected VisualAnchor 0, got %d", app.state.VisualAnchor)
	}

	// Move down with j to select range [0, 1]
	app = sendKey(app, "j")
	if app.state.Cursor != 1 {
		t.Errorf("expected Cursor 1, got %d", app.state.Cursor)
	}
	if got := visualSelectionCount(app.state); got != 2 {
		t.Fatalf("visual selection status count = %d, want 2", got)
	}
	if got := renderMillerLayout(app.state, DefaultKeyHints()); !strings.Contains(got, "VISUAL: 2 selected") {
		t.Fatalf("visual selection count is missing from status: %q", got)
	}

	// Stage range with space
	app = sendKey(app, " ")
	if app.state.Mode != models.ModeNormal {
		t.Errorf("expected ModeNormal after staging visual range, got %v", app.state.Mode)
	}

	// Check that items 0 and 1 are staged
	path0 := filepath.Join(dir, app.state.Files[0].Name)
	path1 := filepath.Join(dir, app.state.Files[1].Name)
	if !app.state.Staged[path0] || !app.state.Staged[path1] {
		t.Errorf("expected items in visual range to be staged")
	}
}

func TestYankMoveStagesSelectionForMove(t *testing.T) {
	app, dir := createTestApp(t)
	selectedIndex := -1
	for index, file := range app.state.Files {
		if file.Name == "alpha.txt" {
			selectedIndex = index
			break
		}
	}
	if selectedIndex < 0 {
		t.Fatal("alpha.txt not found")
	}
	app.state.Cursor = selectedIndex
	app = sendKey(app, "y")
	app = sendKey(app, "m")
	source := filepath.Join(dir, "alpha.txt")
	if !app.state.Staged[source] || app.lastPasteAction != "move" {
		t.Fatalf("ym did not stage for move: staged=%v action=%q", app.state.Staged[source], app.lastPasteAction)
	}
	if view := renderMillerLayout(app.state, DefaultKeyHints()); !strings.Contains(view, "MOVE: 1 staged") || !strings.Contains(view, ">alpha.txt") {
		t.Fatalf("move staging is not visible in the list and status: %q", view)
	}

	destination := filepath.Join(dir, "destination")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	app.state.Cwd = destination
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	app = model.(*App)
	jobCmd := completePastePlan(t, app, cmd)
	waitForPasteJob(t, jobCmd)
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("move paste left the source in place: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(destination, "alpha.txt")); err != nil || string(got) != "alpha content" {
		t.Fatalf("move paste destination: got %q, %v", got, err)
	}
}

func TestVisualRangeMoveStagesForMove(t *testing.T) {
	app, dir := createTestApp(t)
	app = sendKey(app, "v")
	app = sendKey(app, "j")
	app = sendKey(app, "m")
	if app.state.Mode != models.ModeNormal || app.lastPasteAction != "move" {
		t.Fatalf("visual move state: mode=%v action=%q", app.state.Mode, app.lastPasteAction)
	}
	if view := renderMillerLayout(app.state, DefaultKeyHints()); !strings.Contains(view, "MOVE: 2 staged") {
		t.Fatalf("visual move action is not visible in status: %q", view)
	}
	for _, index := range []int{0, 1} {
		path := filepath.Join(dir, app.state.Files[index].Name)
		if !app.state.Staged[path] {
			t.Errorf("visual move did not stage %s", path)
		}
	}
}

func TestVisualModeDoesNotStartInEmptyDirectory(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Files = nil
	app.state.AllFiles = nil
	app = sendKey(app, "v")
	if app.state.Mode != models.ModeNormal || app.state.Message != "No items to select" {
		t.Fatalf("visual mode in an empty directory: mode=%v message=%q", app.state.Mode, app.state.Message)
	}
}

func TestVimInlineRename(t *testing.T) {
	app, dir := createTestApp(t)

	// Position on alpha.txt
	for i, f := range app.state.Files {
		if f.Name == "alpha.txt" {
			app.state.Cursor = i
			break
		}
	}

	// Press r to rename
	app = sendKey(app, "r")
	if app.state.Mode != models.ModeRename {
		t.Fatalf("expected ModeRename, got %v", app.state.Mode)
	}
	if app.state.RenameInput != "alpha.txt" {
		t.Errorf("expected prefilled rename input 'alpha.txt', got %q", app.state.RenameInput)
	}

	// Modify input to alpha_renamed.txt
	app.state.RenameInput = "alpha_renamed.txt"
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if app.state.Mode != models.ModeNormal {
		t.Errorf("expected ModeNormal after rename confirm, got %v", app.state.Mode)
	}
	if cmd == nil {
		t.Fatal("rename did not start in the background")
	}
	app.Update(cmd())

	// Verify file was renamed on disk
	if _, err := os.Stat(filepath.Join(dir, "alpha_renamed.txt")); os.IsNotExist(err) {
		t.Errorf("expected alpha_renamed.txt to exist on disk")
	}
}

func TestVimPendingSequences(t *testing.T) {
	app, dir := createTestApp(t)

	// zh should toggle hidden files
	hasHiddenBefore := false
	for _, f := range app.state.Files {
		if f.Name == ".hidden.txt" {
			hasHiddenBefore = true
		}
	}
	if hasHiddenBefore {
		t.Errorf(".hidden.txt should be hidden by default")
	}

	app = sendKey(app, "z")
	app = sendKey(app, "h")

	if !app.state.ShowHidden {
		t.Errorf("expected ShowHidden true after zh")
	}
	hasHiddenAfter := false
	for _, f := range app.state.Files {
		if f.Name == ".hidden.txt" {
			hasHiddenAfter = true
		}
	}
	if !hasHiddenAfter {
		t.Errorf("expected .hidden.txt to be visible after zh")
	}

	// yy should yank (stage) current item
	app = sendKey(app, "y")
	app = sendKey(app, "y")

	f0 := app.state.Files[0].Name
	if !app.state.Staged[filepath.Join(dir, f0)] {
		t.Errorf("expected item %s to be staged after yy", f0)
	}

	// sn should set sort mode to name
	app = sendKey(app, "s")
	app = sendKey(app, "n")
	if app.state.SortMode != "name" {
		t.Errorf("expected SortMode name, got %q", app.state.SortMode)
	}
	app = sendKey(app, "s")
	app = sendKey(app, "z")
	if !app.state.ShowSizes {
		t.Fatal("sz should show the inline file-size column")
	}
	app = sendKey(app, "s")
	app = sendKey(app, "z")
	if app.state.ShowSizes {
		t.Fatal("repeating sz should hide the inline file-size column")
	}
}

func TestVimCommandAliases(t *testing.T) {
	app, _ := createTestApp(t)

	// Enter command mode
	app = sendKey(app, ":")
	if app.state.Mode != models.ModeCommand {
		t.Fatalf("expected ModeCommand, got %v", app.state.Mode)
	}

	// Test :vs (toggle preview)
	model, _ := app.runCommand(":vs")
	app = model.(*App)
	if !app.state.ShowPreview {
		t.Errorf("expected ShowPreview true after :vs")
	}

	// Test :set hidden
	model, _ = app.runCommand(":set hidden")
	app = model.(*App)
	if !app.state.ShowHidden {
		t.Errorf("expected ShowHidden true after :set hidden")
	}
	app.state.ShowPreviewText = true
	model, cmd := app.runCommand(":set nopreviewtext")
	app = model.(*App)
	if app.state.ShowPreviewText || cmd == nil {
		t.Fatal("nopreviewtext did not disable text previews and refresh the preview")
	}
	model, cmd = app.runCommand(":set previewtext")
	app = model.(*App)
	if !app.state.ShowPreviewText || cmd == nil {
		t.Fatal("previewtext did not enable text previews and refresh the preview")
	}
}

func TestYNConfirmation(t *testing.T) {
	app, _ := createTestApp(t)
	deleted := false
	app.setConfirmation("Delete test item?", models.ConfirmTierHigh, "DELETE", func() error {
		deleted = true
		return nil
	})

	if app.state.ConfirmAction == "" {
		t.Fatalf("expected ConfirmAction to be set")
	}

	// High-risk confirmation requires the exact phrase, not a single key.
	app = sendKey(app, "y")
	if deleted || app.state.ConfirmAction == "" {
		t.Fatalf("single-key confirmation bypassed required phrase")
	}
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	app = model.(*App)
	for _, key := range []string{"D", "E", "L", "E", "T", "E"} {
		app = sendKey(app, key)
	}
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(*App)
	if !deleted || app.state.ConfirmAction != "" {
		t.Errorf("exact phrase did not confirm action")
	}
}

func TestImagePreviewText(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "test.png")
	// Minimal 1x1 PNG file
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(imgPath, pngBytes, 0o644); err != nil {
		t.Fatalf("failed creating test png: %v", err)
	}

	previewText, err := renderImagePreviewText(context.Background(), imgPath, 40, 20)
	if err != nil {
		t.Fatalf("renderImagePreviewText failed: %v", err)
	}
	if previewText == "" {
		t.Errorf("expected non-empty preview text")
	}
}
