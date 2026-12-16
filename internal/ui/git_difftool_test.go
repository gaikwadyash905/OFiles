package ui

import "testing"

func TestGitDifftoolCommandReturnsExternalProcessCommand(t *testing.T) {
	app, _ := createTestApp(t)
	for i, file := range app.state.Files {
		if file.Name == "alpha.txt" {
			app.state.Cursor = i
			break
		}
	}
	_, cmd := app.runCommand(":gd")
	if cmd == nil || app.state.Message != "Opening diff tool…" {
		t.Fatal("difftool did not hand off through Bubble Tea's external-process command")
	}
}
