package ui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func TestExpandCreateItemsKeepsDocumentedBasePathClean(t *testing.T) {
	got, err := expandCreateItems([]string{"base/", "{file1,dir1/,file2}"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"base/file1", "base/dir1/", "base/file2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expandCreateItems() = %#v, want %#v", got, want)
	}
}

func TestOpenWithRequiresProgramAndSelectedFile(t *testing.T) {
	app, _ := createTestApp(t)
	app.runCommand("open-with")
	if app.state.Message != "Usage: :open-with <program> [args...]" {
		t.Fatalf("missing-program feedback = %q", app.state.Message)
	}
	app.state.Files = nil
	app.runCommand("open-with nvim")
	if app.state.Message != "Nothing selected" {
		t.Fatalf("empty-selection feedback = %q", app.state.Message)
	}
}

func TestChmodCommandAppliesOctalModeToQuotedPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows exposes only the read-only attribute through os.Chmod")
	}
	app, cwd := createTestApp(t)
	path := filepath.Join(cwd, "notes draft.txt")
	if err := os.WriteFile(path, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.runCommand(`chmod 755 "notes draft.txt"`)
	if cmd == nil {
		t.Fatal("chmod did not start")
	}
	raw := cmd()
	msg, ok := raw.(permissionsChangedMsg)
	if !ok {
		t.Fatalf("chmod result has type %T", raw)
	}
	if msg.Mode.Perm() != 0o755 || len(msg.Changes) != 1 || msg.Changes[0].Err != nil || msg.Changes[0].Path != path {
		t.Fatalf("chmod result = %+v", msg)
	}
	model, _ := app.Update(msg)
	if got := model.(*App).state.Message; got != "Permissions set to 0755 for notes draft.txt · u/:undo" {
		t.Fatalf("success feedback = %q", got)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("permissions = %v, err=%v", info, err)
	}
}

func TestChmodCommandChangesMultipleNamedPathsAndCanUndoEach(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows exposes only the read-only attribute through os.Chmod")
	}
	app, cwd := createTestApp(t)
	paths := []string{filepath.Join(cwd, "first note.txt"), filepath.Join(cwd, "second note.txt")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("notes"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, cmd := app.runCommand(`chmod 600 "first note.txt" "second note.txt"`)
	msg, ok := cmd().(permissionsChangedMsg)
	if !ok || len(msg.Changes) != 2 {
		t.Fatalf("bulk chmod result = %#v", msg)
	}
	model, _ := app.Update(msg)
	app = model.(*App)
	if len(app.undoHistory) != 2 || !strings.Contains(app.state.Message, "2 undo steps") {
		t.Fatalf("bulk chmod feedback/history = %q / %#v", app.state.Message, app.undoHistory)
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("permissions for %s = %v, err=%v", filepath.Base(path), info, err)
		}
	}
	for range paths {
		result, ok := app.undoLastOperation()().(fileMutationMsg)
		if !ok || result.Err != nil {
			t.Fatalf("bulk chmod undo = %#v", result)
		}
		model, _ = app.Update(result)
		app = model.(*App)
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("undo permissions for %s = %v, err=%v", filepath.Base(path), info, err)
		}
	}
}

func TestChmodCommandTargetsStagedPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows exposes only the read-only attribute through os.Chmod")
	}
	app, cwd := createTestApp(t)
	paths := []string{filepath.Join(cwd, "alpha.txt"), filepath.Join(cwd, "beta.txt")}
	app.state.Staged = map[string]bool{paths[0]: true, paths[1]: true}
	_, cmd := app.runCommand("chmod 600 --staged")
	msg, ok := cmd().(permissionsChangedMsg)
	if !ok || len(msg.Changes) != 2 {
		t.Fatalf("staged chmod result = %#v", msg)
	}
	app.Update(msg)
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("staged permissions for %s = %v, err=%v", filepath.Base(path), info, err)
		}
	}
}

func TestChmodCommandRejectsInvalidOctalMode(t *testing.T) {
	app, _ := createTestApp(t)
	app.runCommand("chmod 888")
	if !strings.Contains(app.state.Message, "Invalid mode") {
		t.Fatalf("invalid-mode feedback = %q", app.state.Message)
	}
}

func TestPermissionsChangeFeedbackMatchesPlatformSemantics(t *testing.T) {
	if got, want := permissionsChangeFeedback("/work/script.sh", 0o755, "linux"), "Permissions set to 0755 for script.sh"; got != want {
		t.Fatalf("Unix feedback = %q, want %q", got, want)
	}
	if got, want := permissionsChangeFeedback(`C:\work\script.sh`, 0o444, "windows"), "Marked script.sh read-only"; got != want {
		t.Fatalf("Windows read-only feedback = %q, want %q", got, want)
	}
	if got, want := permissionsChangeFeedback(`C:\work\script.sh`, 0o644, "windows"), "Cleared read-only attribute for script.sh"; got != want {
		t.Fatalf("Windows writable feedback = %q, want %q", got, want)
	}
}

func TestExternalOpenCompletionReportsResultThroughUpdate(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Message = "Opening viewer"
	model, _ := app.Update(externalOpenDoneMsg{Program: "viewer"})
	if got := model.(*App).state.Message; got != "Opened with viewer" {
		t.Fatalf("successful opener message = %q", got)
	}
	model, _ = app.Update(externalOpenDoneMsg{Program: "viewer", Err: errors.New("exit status 1")})
	if got := model.(*App).state.Message; got != "Error: exit status 1" {
		t.Fatalf("failed opener message = %q", got)
	}
}

func TestExpandCreateItemsRejectsRunawayBraceExpansion(t *testing.T) {
	group := "{" + strings.Repeat("item,", maxCreateItems) + "last}"
	if items, err := expandCreateItems([]string{group}); err == nil || items != nil || !strings.Contains(err.Error(), "more than 10000 items") {
		t.Fatalf("runaway expansion = %d items, %v; want a bounded expansion error", len(items), err)
	}
}

func TestExpandCreateItemsRejectsExcessiveBraceDepth(t *testing.T) {
	group := strings.Repeat("{", maxCreateBraceDepth+1) + "item" + strings.Repeat("}", maxCreateBraceDepth+1)
	if items, err := expandCreateItems([]string{group}); err == nil || items != nil || !strings.Contains(err.Error(), "maximum brace expansion depth") {
		t.Fatalf("deep expansion = %d items, %v; want a depth error", len(items), err)
	}
}

func TestCommandFileOperationNormalizationKeepsOptionsAndQuotedPaths(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{
			input: `cp --conflict=rename "source file.txt" "destination file.txt"`,
			want:  []string{"cp", "--conflict=rename", "source file.txt", "destination file.txt"},
		},
		{
			input: `mv "source file.txt" --buffer 4096 "destination file.txt"`,
			want:  []string{"mv", "--buffer", "4096", "source file.txt", "destination file.txt"},
		},
		{
			input: `cp -- --source "destination file.txt"`,
			want:  []string{"cp", "--", "--source", "destination file.txt"},
		},
	}
	for _, test := range tests {
		parts, err := parseCommandArgs(test.input)
		if err != nil {
			t.Fatalf("parse %q: %v", test.input, err)
		}
		got := normalizeCommandArgs(parts[0], parts)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("normalize %q = %#v, want %#v", test.input, got, test.want)
			continue
		}
		if parts[0] == "cp" || parts[0] == "mv" {
			_, operands, err := parseFileOpArgs(got[1:], defaultFileOpOptions())
			if err != nil {
				t.Errorf("parse file operation options for %q: %v", test.input, err)
				continue
			}
			if len(operands) != 2 {
				t.Errorf("operands for %q = %#v", test.input, operands)
			}
		}
	}
}

func TestCommandParserPreservesEmptyQuotedArguments(t *testing.T) {
	for _, test := range []struct {
		input string
		want  []string
	}{
		{input: `cp "" target`, want: []string{"cp", "", "target"}},
		{input: `cmd prefix''suffix ''`, want: []string{"cmd", "prefixsuffix", ""}},
		{input: `cmd " "`, want: []string{"cmd", " "}},
		{input: `cmd foo\ `, want: []string{"cmd", "foo "}},
	} {
		got, err := parseCommandArgs(test.input)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("parse %q = %#v, %v; want %#v", test.input, got, err, test.want)
		}
	}
}

func TestFileOperationOptionNormalizationPreservesConfiguredPolicy(t *testing.T) {
	parts, err := parseCommandArgs(`cp --conflict skip "two words" target`)
	if err != nil {
		t.Fatal(err)
	}
	parts = normalizeCommandArgs(parts[0], parts)
	opts, operands, err := parseFileOpArgs(parts[1:], defaultFileOpOptions())
	if err != nil {
		t.Fatal(err)
	}
	if opts.ConflictPolicy != fs.ConflictSkip || !reflect.DeepEqual(operands, []string{"two words", "target"}) {
		t.Fatalf("options=%+v operands=%#v", opts, operands)
	}
}

func TestSetSortRejectsUnknownModesWithoutChangingCurrentSort(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.SortMode = "time"
	app.runCommand("set sort=typo")
	if app.state.SortMode != "time" {
		t.Fatalf("invalid sort mode changed current mode to %q", app.state.SortMode)
	}
	if !strings.Contains(app.state.Message, "sort=name|size|time|ext") {
		t.Fatalf("invalid sort mode did not show supported choices: %q", app.state.Message)
	}

	app.runCommand("set sort=size")
	if app.state.SortMode != "size" {
		t.Fatalf("valid sort mode was not applied: %q", app.state.SortMode)
	}
	app.runCommand("set")
	if !strings.HasPrefix(app.state.Message, "Usage: :set") {
		t.Fatalf("missing option did not show usage: %q", app.state.Message)
	}
}

func TestStageAllAndUnstageAllRespectVisibleSearchResults(t *testing.T) {
	app, cwd := createTestApp(t)
	hiddenPath := filepath.Join(cwd, ".hidden.txt")
	app.state.Staged[hiddenPath] = true
	app.state.Search = "/alpha"
	app.applySearch()
	if len(app.state.Files) != 1 || app.state.Files[0].Name != "alpha.txt" {
		t.Fatalf("search fixture = %+v, want only alpha.txt", app.state.Files)
	}

	app.runCommand(":stage-all")
	alphaPath := filepath.Join(cwd, "alpha.txt")
	if !app.state.Staged[alphaPath] || !app.state.Staged[hiddenPath] || len(app.state.Staged) != 2 {
		t.Fatalf(":stage-all did not stage only visible matches while preserving hidden staged path: %#v", app.state.Staged)
	}

	app.runCommand(":unstage-all")
	if app.state.Staged[alphaPath] || !app.state.Staged[hiddenPath] || len(app.state.Staged) != 1 {
		t.Fatalf(":unstage-all changed paths outside the visible list: %#v", app.state.Staged)
	}
}

func TestSetSizesTogglesFileSizeColumn(t *testing.T) {
	app, _ := createTestApp(t)
	app.runCommand("set sizes")
	if !app.state.ShowSizes {
		t.Fatal(":set sizes did not enable the size column")
	}
	app.runCommand("set nosizes")
	if app.state.ShowSizes {
		t.Fatal(":set nosizes did not disable the size column")
	}
}
