package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestRecursiveFinderScansAndJumps(t *testing.T) {
	app, root := createTestApp(t)
	nested := filepath.Join(root, "subdir", "deep")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "résumé.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, cmd := app.runCommand("find")
	if cmd == nil || !app.state.FzfLoading || !app.state.FzfRecursive {
		t.Fatal("find did not start background scan")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("resume")})
	// The scan result must honor a query entered while walking the tree.
	app.Update(cmd())
	if app.state.FzfLoading || len(app.state.FzfResults) != 0 {
		t.Fatal("unaccented query unexpectedly matched accented filename")
	}
	for range []rune("resume") {
		app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("résumé")})
	if !slices.Contains(app.state.FzfResults, filepath.Join("subdir", "deep", "résumé.go")) {
		t.Fatalf("nested path missing: %v", app.state.FzfResults)
	}
	_, jumpCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	applyNavigationCmd(app, jumpCmd)
	if app.state.Cwd != nested || app.state.Mode != models.ModeNormal || app.state.Files[app.state.Cursor].Name != "résumé.go" {
		t.Fatalf("find jumped incorrectly: cwd=%q selected=%q", app.state.Cwd, app.state.Files[app.state.Cursor].Name)
	}
	_, backCmd := app.goBackHistory()
	applyNavigationCmd(app, backCmd)
	if app.state.Cwd != root {
		t.Fatal("finder jump did not preserve navigation history")
	}
}

func TestFinderSkipsGitMetadataAndDoesNotFollowDirectorySymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "loop")
	if err := os.Symlink(".", link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("directory symlinks are unavailable: %v", err)
		}
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
			t.Errorf("remove directory symlink: %v", err)
		}
	})
	paths, truncated, err := scanFinderPaths(context.Background(), root)
	if err != nil || truncated || !slices.Contains(paths, "loop") || slices.Contains(paths, filepath.Join(".git", "index")) {
		t.Fatalf("unexpected scan: paths=%v truncated=%v err=%v", paths, truncated, err)
	}
}

func TestFilesystemFinderSkipsWorktreeGitMetadataFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: ../repo/.git/worktrees/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "source.go"), []byte("package source\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, truncated, err := scanFilesystemFinderPaths(context.Background(), root)
	if err != nil || truncated || slices.Contains(paths, ".git") || !slices.Contains(paths, "source.go") {
		t.Fatalf("filesystem finder paths=%v truncated=%v err=%v", paths, truncated, err)
	}
}

func TestFinderIgnoresCanceledScan(t *testing.T) {
	app, _ := createTestApp(t)
	_, cmd := app.runCommand("find")
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(cmd())
	if app.state.Mode != models.ModeNormal || len(app.state.FzfResults) != 0 {
		t.Fatal("canceled scan reopened finder")
	}
}

func TestFinderAllCommandIncludesHiddenPaths(t *testing.T) {
	app, _ := createTestApp(t)
	_, cmd := app.runCommand("find --all")
	if cmd == nil || !app.state.FzfIncludeIgnored {
		t.Fatal("--all did not select filesystem scan")
	}
	app.Update(cmd())
	if !slices.Contains(app.state.FzfResults, ".hidden.txt") {
		t.Fatalf("--all missed hidden path: %v", app.state.FzfResults)
	}
}

func TestFindShortcutAndPickerNavigation(t *testing.T) {
	app, _ := createTestApp(t)
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	if cmd == nil || app.state.Mode != models.ModeFZF || !app.state.FzfRecursive {
		t.Fatal("f did not open recursive finder")
	}
	app.Update(cmd())
	if len(app.state.FzfResults) < 2 {
		t.Fatal("finder did not populate results")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	if app.state.FzfCursor != 1 {
		t.Fatal("ctrl+n did not move down")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if app.state.FzfCursor != 0 {
		t.Fatal("ctrl+p did not move up")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("alpha")})
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if app.state.FzfQuery != "" || app.state.FzfCursor != 0 {
		t.Fatal("ctrl+u did not clear query")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.state.Mode != models.ModeNormal {
		t.Fatal("Esc did not close finder")
	}
}

func TestCurrentFolderFinderIndexesInBackgroundAndCapsVisibleResults(t *testing.T) {
	app, _ := createTestApp(t)
	files := make([]models.FileInfo, 250)
	for i := range files {
		files[i] = models.FileInfo{Name: fmt.Sprintf("match-%04d.txt", i)}
	}
	app.state.AllFiles = files
	app.state.Files = files

	_, cmd := app.runCommand("fzf")
	if cmd == nil || app.state.Mode != models.ModeFZF || !app.state.FzfLoading {
		t.Fatal(":fzf did not start its background index")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("match")})
	if len(app.state.FzfResults) != 0 {
		t.Fatal("finder published results before its index was ready")
	}
	app.Update(cmd())
	if app.state.FzfLoading || app.state.FzfMatchCount != len(files) {
		t.Fatalf("index completion state: loading=%v matches=%d", app.state.FzfLoading, app.state.FzfMatchCount)
	}
	if len(app.state.FzfResults) != 200 {
		t.Fatalf("visible results = %d, want bounded top 200", len(app.state.FzfResults))
	}
	if got := app.state.FzfResults[0]; got != "match-0000.txt" {
		t.Fatalf("best stable result = %q, want first filename", got)
	}
	for range fzfResultPageSize {
		app.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if len(app.state.FzfResults) != len(files) {
		t.Fatalf("results after navigating to page two = %d, want all %d", len(app.state.FzfResults), len(files))
	}
	if app.state.FzfCursor != fzfResultPageSize {
		t.Fatalf("cursor after reaching page two = %d, want %d", app.state.FzfCursor, fzfResultPageSize)
	}
	if got := app.state.FzfResults[app.state.FzfCursor]; got != "match-0200.txt" {
		t.Fatalf("selected second-page result = %q, want match-0200.txt", got)
	}
}

func TestCurrentFolderFinderIgnoresIndexFromClosedSession(t *testing.T) {
	app, _ := createTestApp(t)
	_, oldCmd := app.runCommand("fzf")
	oldResult := oldCmd()
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})

	_, newCmd := app.runCommand("fzf")
	if !app.state.FzfLoading {
		t.Fatal("new finder session did not start loading")
	}
	app.Update(oldResult)
	if !app.state.FzfLoading || app.fzfIndex != nil {
		t.Fatal("stale index completed the new finder session")
	}
	app.Update(newCmd())
	if app.state.FzfLoading || app.fzfIndex == nil {
		t.Fatal("current finder index did not complete")
	}
}

func TestFinderQueryEditResetsSelectionToBestMatch(t *testing.T) {
	app, _ := createTestApp(t)
	_, cmd := app.runCommand("find")
	app.Update(cmd())
	if len(app.state.FzfResults) < 2 {
		t.Fatal("finder did not populate results")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.state.FzfCursor != 1 {
		t.Fatal("test did not move selection")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("alpha")})
	if app.state.FzfCursor != 0 {
		t.Fatalf("editing the query left cursor at %d; want best match at 0", app.state.FzfCursor)
	}
}

func TestFindShortcutCanBeRemapped(t *testing.T) {
	app, _ := createTestApp(t)
	app.keys = LoadKeyMap(config.KeymapConfig{Find: []string{"ctrl+t"}})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	if app.state.Mode != models.ModeNormal {
		t.Fatal("default binding remained active after remap")
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if cmd == nil || app.state.Mode != models.ModeFZF {
		t.Fatal("remapped shortcut did not open finder")
	}
}

func TestFindShortcutClearsPendingNormalCommand(t *testing.T) {
	app, _ := createTestApp(t)
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	if app.state.PendingKey != "g" {
		t.Fatal("test did not enter a pending command")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	if app.state.PendingKey != "" || app.state.Mode != models.ModeFZF {
		t.Fatal("finder left pending command active")
	}
}

func TestPreviewBindingDoesNotConflictWithVisualMode(t *testing.T) {
	app, _ := createTestApp(t)
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("P")})
	if !app.state.ShowPreview || app.state.Mode != models.ModeNormal {
		t.Fatal("default preview binding did not toggle preview")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if app.state.Mode != models.ModeVisual {
		t.Fatal("v did not enter visual mode")
	}
	custom, _ := createTestApp(t)
	custom.keys = LoadKeyMap(config.KeymapConfig{Preview: []string{"T"}})
	custom.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("P")})
	if custom.state.ShowPreview {
		t.Fatal("old preview key remained active after remap")
	}
	custom.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("T")})
	if !custom.state.ShowPreview {
		t.Fatal("custom preview key did not work")
	}
}

func TestFinderRespectsGitIgnoreAndAllMode(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	root := t.TempDir()
	for _, path := range []string{"src", "docs", "build", "empty"} {
		if err := os.Mkdir(filepath.Join(root, path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		".gitignore":         "build/\n*.log\n",
		"src/main.go":        "package main\n",
		"docs/notes.md":      "notes\n",
		"build/artifact.bin": "generated\n",
		"debug.log":          "ignored\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "src/main.go"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	paths, truncated, err := scanFinderPaths(context.Background(), root)
	if err != nil || truncated {
		t.Fatalf("git scan: truncated=%v err=%v", truncated, err)
	}
	for _, path := range []string{"src", filepath.Join("src", "main.go"), "docs", filepath.Join("docs", "notes.md"), ".gitignore"} {
		if !slices.Contains(paths, path) {
			t.Fatalf("git scan missed %q: %v", path, paths)
		}
	}
	for _, path := range []string{"build", filepath.Join("build", "artifact.bin"), "debug.log"} {
		if slices.Contains(paths, path) {
			t.Fatalf("git scan included ignored %q", path)
		}
	}
	all, _, err := scanFilesystemFinderPaths(context.Background(), root)
	if err != nil || !slices.Contains(all, filepath.Join("build", "artifact.bin")) || !slices.Contains(all, "empty") {
		t.Fatalf("all scan omitted ignored or empty paths: %v, %v", all, err)
	}
	fromSrc, _, err := scanFinderPaths(context.Background(), filepath.Join(root, "src"))
	if err != nil || !slices.Equal(fromSrc, []string{"main.go"}) {
		t.Fatalf("nested git scan: %v, %v", fromSrc, err)
	}
}

func TestProjectFindReachesSiblingFromNestedDirectory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	app, root := createTestApp(t)
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "sibling.md"), []byte("sibling"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "generated.log"), []byte("ignored"), 0o644); err != nil {
		t.Fatal(err)
	}
	init := exec.Command("git", "init", "-q")
	init.Dir = root
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	nested := filepath.Join(root, "subdir")
	_, navigationCmd := app.changeDirTo(nested)
	applyNavigationCmd(app, navigationCmd)
	_, localCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	app.Update(localCmd())
	if slices.Contains(app.state.FzfResults, filepath.Join("docs", "sibling.md")) {
		t.Fatal("local find crossed out of current directory")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	_, projectCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	if projectCmd == nil || !app.state.FzfProject {
		t.Fatal("g f did not start project scan")
	}
	app.Update(projectCmd())
	if app.fzfRoot != root || !slices.Contains(app.state.FzfResults, filepath.Join("docs", "sibling.md")) || slices.Contains(app.state.FzfResults, filepath.Join("docs", "generated.log")) {
		t.Fatalf("project results: root=%q paths=%v", app.fzfRoot, app.state.FzfResults)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sibling")})
	_, jumpCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	applyNavigationCmd(app, jumpCmd)
	if app.state.Cwd != docs || app.state.Files[app.state.Cursor].Name != "sibling.md" {
		t.Fatalf("project jump: cwd=%q selected=%q", app.state.Cwd, app.state.Files[app.state.Cursor].Name)
	}
	_, backCmd := app.goBackHistory()
	applyNavigationCmd(app, backCmd)
	if app.state.Cwd != nested {
		t.Fatal("project jump did not preserve nested origin")
	}
	_, allCmd := app.runCommand("find --all --project")
	app.Update(allCmd())
	if !slices.Contains(app.state.FzfResults, filepath.Join("docs", "generated.log")) {
		t.Fatal("combined project/all scan omitted ignored sibling")
	}
}

func TestProjectFindFallsBackOutsideGit(t *testing.T) {
	app, root := createTestApp(t)
	_, cmd := app.runCommand("find --project")
	app.Update(cmd())
	if app.fzfRoot != root || app.state.FzfProject || !slices.Contains(app.state.FzfResults, "alpha.txt") {
		t.Fatalf("project fallback: root=%q project=%v results=%v", app.fzfRoot, app.state.FzfProject, app.state.FzfResults)
	}
}
