package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestSafeTerminalTextEscapesFilesystemControls(t *testing.T) {
	got := safeTerminalText("line\nbreak\x1b]52;c;payload\u009b31m")
	want := `line\x0abreak\x1b]52;c;payload\x9b31m`
	if got != want {
		t.Fatalf("safeTerminalText() = %q, want %q", got, want)
	}
	if strings.ContainsAny(got, "\x00\x1b\x9b\n") {
		t.Fatalf("sanitized text still contains terminal controls: %q", got)
	}
}

func TestSafeTerminalTextEscapesBidiAndUnicodeLineSeparators(t *testing.T) {
	input := "report\u202egnp.exe\u2066\u2028next\u2029line"
	got := safeTerminalText(input)
	want := `report\u202egnp.exe\u2066\u2028next\u2029line`
	if got != want {
		t.Fatalf("safeTerminalText() = %q, want %q", got, want)
	}
	for _, control := range []rune{'\u202e', '\u2066', '\u2028', '\u2029'} {
		if strings.ContainsRune(got, control) {
			t.Errorf("sanitized filename retained U+%04X: %q", control, got)
		}
	}
	if got := safeTerminalText("developer emoji: 👩‍💻"); got != "developer emoji: 👩‍💻" {
		t.Fatalf("sanitizer changed a valid emoji joiner sequence: %q", got)
	}
}

func TestPreviewRenderingEscapesControlsAndPreservesColor(t *testing.T) {
	input := "\x1b[31mred text\x1b[0m\x1b]52;c;clipboard\x07"
	got := renderPreviewText(input, 40, 1)
	if !strings.Contains(got, "\x1b[31m") || !strings.HasSuffix(got, "\x1b[0m") {
		t.Fatalf("rendered preview lost color or failed to reset it: %q", got)
	}
	if strings.Contains(got, "\x1b]52") || !strings.Contains(got, `\x1b]52;c;clipboard\x07`) {
		t.Fatalf("rendered preview contains an unsafe terminal sequence: %q", got)
	}
	truncated := safeTerminalOutputTruncated("\x1b[31mred words\x1b[0m", 5)
	if !strings.HasSuffix(truncated, "\x1b[0m") {
		t.Fatalf("truncated colored output did not reset styling: %q", truncated)
	}

	state := models.UIState{Width: 80, Height: 24, ShellOutput: "safe\x1b]52;c;clipboard\x07"}
	rendered := renderShellOutputPopup(state, DefaultKeyHints())
	if strings.Contains(rendered, "\x1b]52") || !strings.Contains(rendered, `\x1b]52;c;clipboard\x07`) {
		t.Fatalf("shell output contains an unsafe terminal sequence: %q", rendered)
	}
	preview := safeTerminalOutput("safe\u202egnp.exe\u2028line")
	if preview != `safe\u202egnp.exe\u2028line` {
		t.Fatalf("preview retained Unicode formatting controls: %q", preview)
	}
	concealed := safeTerminalOutput("\x1b[8mhidden\x1b[0m")
	if strings.Contains(concealed, "\x1b[8m") || !strings.Contains(concealed, `\x1b[8m`) {
		t.Fatalf("conceal SGR was not escaped: %q", concealed)
	}
	trueColor := safeTerminalOutput("\x1b[38;2;120;180;240mcolored\x1b[0m")
	if !strings.Contains(trueColor, "\x1b[38;2;120;180;240m") {
		t.Fatalf("safe truecolor SGR was discarded: %q", trueColor)
	}
}

func TestRenderPreviewTextAtScrollOffset(t *testing.T) {
	got := renderPreviewTextAt("one\ntwo\nthree\nfour", 20, 2, 1)
	if got != "two\nthree" {
		t.Fatalf("scrolled preview = %q", got)
	}
	if got := renderPreviewTextAt("one\ntwo", 20, 2, 20); got != "" {
		t.Fatalf("out-of-range offset should render no lines, got %q", got)
	}
}

func TestPreviewScrollKeysClampAndRespectCount(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.ShowPreview = true
	app.state.Height = 12
	app.state.PreviewDiffText = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine"
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	if app.state.PreviewOffset != 2 {
		t.Fatalf("ctrl+e offset = %d, want 2", app.state.PreviewOffset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	if app.state.PreviewOffset != 1 {
		t.Fatalf("ctrl+y offset = %d, want 1", app.state.PreviewOffset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	if app.state.PreviewOffset != 3 {
		t.Fatalf("ctrl+e did not clamp to the final page: %d", app.state.PreviewOffset)
	}
}

func TestConfiguredPreviewScrollBindingMovesPreview(t *testing.T) {
	app, _ := createTestApp(t)
	app.keys = LoadKeyMap(config.KeymapConfig{PreviewDown: []string{"alt+j"}})
	app.state.ShowPreview = true
	app.state.Height = 12
	app.state.PreviewDiffText = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine"
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	if app.state.PreviewOffset != 0 {
		t.Fatal("default preview binding still acted after a custom binding replaced it")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}, Alt: true})
	if app.state.PreviewOffset != 1 {
		t.Fatalf("custom preview scroll binding offset = %d, want 1", app.state.PreviewOffset)
	}
}

func TestChangingSelectionInvalidatesAndClearsOldPreviewImmediately(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.PreviewDiffText = "old file contents"
	app.state.PreviewImageError = "old preview error"
	app.state.PreviewOffset = 12
	app.previewSeq = 4
	app.triggerDebouncedPreview()
	if app.state.PreviewDiffText != "" || app.state.PreviewImageError != "" || app.state.PreviewOffset != 0 {
		t.Fatalf("old preview was not cleared: text=%q error=%q offset=%d", app.state.PreviewDiffText, app.state.PreviewImageError, app.state.PreviewOffset)
	}
	if app.previewSeq != 5 {
		t.Fatalf("preview sequence = %d, want old messages invalidated at 5", app.previewSeq)
	}
	app.Update(TextPreviewMsg{Token: 4, Text: "late old contents"})
	app.Update(PreviewDiffMsg{Token: 4, Diff: "late old diff"})
	if app.state.PreviewDiffText != "" {
		t.Fatalf("late result from old selection was shown: %q", app.state.PreviewDiffText)
	}
}

func TestTextPreviewBoundedAndSafe(t *testing.T) {
	for _, tc := range []struct{ name, content, want string }{
		{"text", "hello\n世界", "hello\n世界"},
		{"empty", "", "Empty file"},
		{"binary", "hello\x00world", "Binary file"},
		{"invalid utf8", string([]byte{0xff, 0xfe}), "Binary file"},
		{"large", strings.Repeat("x", textPreviewLimit*2), "preview limited to 64 KiB"},
		{"escapes", "hello\x1b[2J\x07", "hello[2J"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(path, []byte(tc.content), 0644); err != nil {
				t.Fatal(err)
			}
			got, err := readTextPreview(path)
			if err != nil || !strings.Contains(got, tc.want) {
				t.Fatalf("preview %q, %v", got, err)
			}
			if len(got) > textPreviewLimit+100 {
				t.Fatal("unbounded preview")
			}
		})
	}
}

func TestPreviewAcceptsUTF8RuneSplitAtLimit(t *testing.T) {
	data := append([]byte(strings.Repeat("a", textPreviewLimit-1)), []byte("世")...)
	preview, valid := validPreviewUTF8(data[:textPreviewLimit], true)
	if !valid || len(preview) != textPreviewLimit-1 {
		t.Fatalf("split rune handling: valid=%v len=%d", valid, len(preview))
	}
}

func TestTextPreviewCancellationAndPriority(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if msg := textPreviewCmd(ctx, "missing", 1)(); msg != nil {
		t.Fatal("cancelled preview delivered")
	}
	app, _ := createTestApp(t)
	app.previewSeq = 2
	app.Update(TextPreviewMsg{Token: 1, Text: "stale"})
	if app.state.PreviewDiffText != "" {
		t.Fatal("stale preview applied")
	}
	app.Update(TextPreviewMsg{Token: 2, Text: "text"})
	app.Update(PreviewDiffMsg{Token: 2, Diff: "diff"})
	app.Update(TextPreviewMsg{Token: 2, Text: "late text"})
	if app.state.PreviewDiffText != "diff" {
		t.Fatal("text replaced git diff")
	}
}

func TestReplacingPreviewContentResetsScrollOffset(t *testing.T) {
	app, _ := createTestApp(t)
	app.previewSeq = 2
	app.state.PreviewOffset = 40
	app.Update(PreviewDiffMsg{Token: 2, Diff: "new diff"})
	if app.state.PreviewOffset != 0 {
		t.Fatalf("preview diff replacement retained offset %d", app.state.PreviewOffset)
	}

	app.state.PreviewOffset = 40
	app.Update(GitStatusMsg{Token: 2, Diff: "Git diff"})
	if app.state.PreviewOffset != 0 {
		t.Fatalf("Git diff replacement retained offset %d", app.state.PreviewOffset)
	}

	app.state.PreviewOffset = 40
	app.Update(PreviewImageMsg{Token: 2})
	if app.state.PreviewOffset != 0 {
		t.Fatalf("image replacement retained offset %d", app.state.PreviewOffset)
	}
}

func TestShowPreviewTextControlsTextPreviewCommands(t *testing.T) {
	app, dir := createTestApp(t)
	app.extensions = nil
	app.state.ShowPreview = true
	app.state.Files = []models.FileInfo{{Name: "alpha.txt"}}
	app.state.Cursor = 0
	ctx := context.Background()

	app.state.ShowPreviewText = true
	cmd := app.updatePreview(ctx, 20)
	if cmd == nil {
		t.Fatal("enabled text preview produced no command")
	}
	if batch, ok := cmd().(tea.BatchMsg); ok {
		found := false
		for _, subcommand := range batch {
			if _, ok := subcommand().(TextPreviewMsg); ok {
				found = true
			}
		}
		if !found {
			t.Fatal("enabled text preview did not schedule a text read")
		}
	} else if _, ok := cmd().(TextPreviewMsg); !ok {
		t.Fatalf("enabled text preview command returned %T", cmd())
	}

	app.state.ShowPreviewText = false
	cmd = app.updatePreview(ctx, 21)
	if cmd == nil {
		t.Fatal("disabled text preview should still fetch Git status and carousel data")
	}
	results := []tea.Msg{cmd()}
	if batch, ok := results[0].(tea.BatchMsg); ok {
		results = results[:0]
		for _, subcommand := range batch {
			results = append(results, subcommand())
		}
	}
	for _, result := range results {
		if _, ok := result.(TextPreviewMsg); ok {
			t.Fatal("disabled text preview still read file contents")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "alpha.txt")); err != nil {
		t.Fatal(err)
	}
}
