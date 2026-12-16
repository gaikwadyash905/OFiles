package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func applyNavigationCmd(app *App, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	app.Update(cmd())
}

func TestHistoryRestoresSelectionAndFilterAfterDirectoryChanges(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.Search = "/txt"
	app.applySearch()
	for i, file := range app.state.Files {
		if file.Name == "beta.txt" {
			app.state.Cursor = i
		}
	}
	_, cmd := app.changeDirTo(filepath.Join(dir, "subdir"))
	applyNavigationCmd(app, cmd)
	if err := os.WriteFile(filepath.Join(dir, "aardvark.txt"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	fs.InvalidateDirCache(dir)
	_, cmd = app.goBackHistory()
	applyNavigationCmd(app, cmd)
	if app.state.Search != "/txt" || app.state.Files[app.state.Cursor].Name != "beta.txt" {
		t.Fatalf("lost selection/filter: %+v", app.captureHistory())
	}
	_, cmd = app.goForward()
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != filepath.Join(dir, "subdir") {
		t.Fatal("forward navigation lost")
	}
	_, cmd = app.goBackHistory()
	applyNavigationCmd(app, cmd)
	if app.state.Files[app.state.Cursor].Name != "beta.txt" {
		t.Fatal("second back lost selection")
	}
}

func TestCommandCDDashTogglesPreviousDirectory(t *testing.T) {
	app, cwd := createTestApp(t)
	subdir := filepath.Join(cwd, "subdir")
	_, cmd := app.changeDirTo(subdir)
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != subdir || app.previousDirectory != cwd {
		t.Fatalf("initial navigation: cwd=%q previous=%q", app.state.Cwd, app.previousDirectory)
	}

	for _, want := range []string{cwd, subdir, cwd} {
		_, cmd := app.runCommand("cd -")
		applyNavigationCmd(app, cmd)
		if app.state.Cwd != want {
			t.Fatalf(":cd - moved to %q, want %q", app.state.Cwd, want)
		}
	}
}

func TestCommandCDDashWithoutPreviousDirectoryIsAHelpfulNoOp(t *testing.T) {
	app, cwd := createTestApp(t)
	if _, cmd := app.runCommand("cd -"); cmd != nil {
		t.Fatal(":cd - without history unexpectedly started navigation")
	}
	if app.state.Cwd != cwd || app.state.Message != "No previous directory" {
		t.Fatalf(":cd - without history changed state: cwd=%q message=%q", app.state.Cwd, app.state.Message)
	}
}

func TestFailedHistoryNavigationPreservesStacks(t *testing.T) {
	for _, forward := range []bool{false, true} {
		app, dir := createTestApp(t)
		missing := HistoryItem{Cwd: filepath.Join(dir, "missing")}
		if forward {
			app.forwardHistory = []HistoryItem{missing}
		} else {
			app.history = []HistoryItem{missing}
		}
		if forward {
			_, cmd := app.goForward()
			applyNavigationCmd(app, cmd)
		} else {
			_, cmd := app.goBackHistory()
			applyNavigationCmd(app, cmd)
		}
		if app.state.Cwd != dir || app.state.Message == "" {
			t.Fatal("failed navigation changed directory or omitted error")
		}
		if forward && (len(app.forwardHistory) != 1 || len(app.history) != 0) {
			t.Fatal("forward failure changed history")
		}
		if !forward && (len(app.history) != 1 || len(app.forwardHistory) != 0) {
			t.Fatal("back failure changed history")
		}
	}
}

func TestGoUpClearsChildFilter(t *testing.T) {
	app, dir := createTestApp(t)
	_, cmd := app.changeDirTo(filepath.Join(dir, "subdir"))
	applyNavigationCmd(app, cmd)
	app.state.Search = "/does-not-exist"
	app.applySearch()
	_, cmd = app.goUpDir()
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != dir || app.state.Search != "" || app.state.Files[app.state.Cursor].Name != "subdir" {
		t.Fatalf("parent selection: %+v", app.captureHistory())
	}
}

func TestEnterDirectorySymlinkAndReturn(t *testing.T) {
	app, dir := createTestApp(t)
	if err := os.Symlink("subdir", filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	fs.InvalidateDirCache(dir)
	files, err := fs.ListDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	app.state.AllFiles = files
	app.applySearch()
	for i, file := range app.state.Files {
		if file.Name == "linked" {
			app.state.Cursor = i
		}
	}
	_, cmd := app.enterDir()
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != filepath.Join(dir, "linked") {
		t.Fatalf("did not enter link: %s", app.state.Cwd)
	}
	_, cmd = app.goUpDir()
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != dir || app.state.Files[app.state.Cursor].Name != "linked" {
		t.Fatal("did not return to directory link")
	}
}
