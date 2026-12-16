package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"reflect"
	"testing"
)

func TestDirectoryChooserAcceptsEmptyCurrentFolder(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.ChooseDir = true
	app.state.Files = nil
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if !reflect.DeepEqual(app.GetChosenPaths(), []string{dir}) || cmd == nil {
		t.Fatal("current folder was not chosen")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("chooser did not quit")
	}
}

func TestMultiChooserOutputOrder(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.ChooseMulti = true
	app.state.Staged = map[string]bool{"/z": true, "/a": true, "/m": true}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !reflect.DeepEqual(app.GetChosenPaths(), []string{"/a", "/m", "/z"}) {
		t.Fatalf("unordered paths: %v", app.GetChosenPaths())
	}
}
