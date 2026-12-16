package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func blockMacroStoreWrites(t *testing.T) {
	t.Helper()
	configRoot := testUserConfigDir(t)
	if err := os.WriteFile(filepath.Join(configRoot, "ofiles"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMacroMutationsRollBackWhenPersistenceFails(t *testing.T) {
	blockMacroStoreWrites(t)
	store := NewMacroStore()
	if err := store.RecordMacro("new", []string{":pwd"}, ""); err == nil {
		t.Fatal("RecordMacro hid persistence failure")
	}
	if _, exists := store.Macros["new"]; exists {
		t.Fatal("failed macro creation remained in memory")
	}

	existing := &Macro{Name: "existing", Commands: []string{":ls"}, CreatedAt: 10}
	store.Macros[existing.Name] = existing
	if err := store.RecordMacro(existing.Name, []string{":pwd"}, "updated"); err == nil {
		t.Fatal("RecordMacro update hid persistence failure")
	}
	if store.Macros[existing.Name] != existing {
		t.Fatal("failed macro update replaced the in-memory persisted value")
	}
	if err := store.DeleteMacro(existing.Name); err == nil {
		t.Fatal("DeleteMacro hid persistence failure")
	}
	if store.Macros[existing.Name] != existing {
		t.Fatal("failed macro deletion was not rolled back")
	}
}

func TestWorkflowMutationsRollBackWhenPersistenceFails(t *testing.T) {
	blockMacroStoreWrites(t)
	store := NewMacroStore()
	if err := store.DefineWorkflow("new", "", nil, []string{":pwd"}); err == nil {
		t.Fatal("DefineWorkflow hid persistence failure")
	}
	if _, exists := store.Workflows["new"]; exists {
		t.Fatal("failed workflow creation remained in memory")
	}

	existing := &Workflow{Name: "existing", Commands: []string{":ls"}, CreatedAt: 10}
	store.Workflows[existing.Name] = existing
	if err := store.DeleteWorkflow(existing.Name); err == nil {
		t.Fatal("DeleteWorkflow hid persistence failure")
	}
	if store.Workflows[existing.Name] != existing {
		t.Fatal("failed workflow deletion was not rolled back")
	}
}

func TestReferencedMacroCannotBeDeletedAndBrokenWorkflowFailsExplicitly(t *testing.T) {
	store := NewMacroStore()
	store.Macros["build"] = &Macro{Name: "build", Commands: []string{":refresh"}}
	store.Workflows["release"] = &Workflow{Name: "release", Macros: []string{"build"}}
	if err := store.DeleteMacro("build"); err == nil {
		t.Fatal("deleted a macro that a workflow depends on")
	}
	if store.Macros["build"] == nil {
		t.Fatal("referenced macro was removed")
	}
	delete(store.Macros, "build") // Simulate an old or hand-edited macros.json.
	if commands, err := store.ExecuteWorkflow("release"); err == nil || commands != nil {
		t.Fatalf("broken workflow executed with commands=%v err=%v", commands, err)
	}
}

func TestListWorkflowsIsSortedByName(t *testing.T) {
	store := NewMacroStore()
	store.Workflows["zeta"] = &Workflow{Name: "zeta"}
	store.Workflows["alpha"] = &Workflow{Name: "alpha"}
	store.Workflows["mu"] = &Workflow{Name: "mu"}
	got := store.ListWorkflows()
	if len(got) != 3 || got[0].Name != "alpha" || got[1].Name != "mu" || got[2].Name != "zeta" {
		t.Fatalf("workflow ordering = %+v", got)
	}
}

func TestMacroPlaybackDoesNotSwallowJobMessagesAndStopsOnFailure(t *testing.T) {
	app, _ := createTestApp(t)
	job := &models.Job{ID: "job", Status: models.JobStatusRunning}
	app.state.Jobs = []*models.Job{job}
	app.macroPlayQueue = []string{":q"}
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if len(app.macroPlayQueue) != 1 {
		t.Fatalf("unrelated resize event advanced macro queue: %v", app.macroPlayQueue)
	}
	sub := make(chan tea.Msg, 1)
	_, progressCmd := app.Update(JobWrapperMsg{Msg: JobProgressMsg{JobID: job.ID, Completed: 1, Total: 2}, Sub: sub})
	if progressCmd == nil || len(app.macroPlayQueue) != 1 || job.Completed != 1 {
		t.Fatalf("macro intercepted job progress: queue=%v completed=%d cmd=%v", app.macroPlayQueue, job.Completed, progressCmd != nil)
	}
	_, checkCmd := app.Update(JobCheckMsg{Sub: sub})
	if checkCmd == nil || len(app.macroPlayQueue) != 1 {
		t.Fatalf("macro intercepted job poll: queue=%v cmd=%v", app.macroPlayQueue, checkCmd != nil)
	}
	_, doneCmd := app.Update(JobWrapperMsg{Msg: JobDoneMsg{JobID: job.ID, Progress: JobProgressMsg{Completed: 2, Total: 2}}, Sub: sub})
	if doneCmd == nil || len(app.macroPlayQueue) != 1 || job.Status != models.JobStatusCompleted {
		t.Fatalf("macro intercepted job completion: queue=%v status=%v cmd=%v", app.macroPlayQueue, job.Status, doneCmd != nil)
	}
	app.Update(errors.New("operation failed"))
	if len(app.macroPlayQueue) != 0 || app.state.Message != "Macro stopped: operation failed" {
		t.Fatalf("failed macro did not stop cleanly: queue=%v message=%q", app.macroPlayQueue, app.state.Message)
	}
}

func TestMacroPlaybackProcessesAsyncGitResultBeforeNextCommand(t *testing.T) {
	app, _ := createTestApp(t)
	app.macroPlayQueue = []string{":refresh"}
	_, next := app.Update(GitBranchesMsg{Cwd: app.state.Cwd, Branches: []string{"main", "feature"}})
	if next == nil || app.state.Message != "Branches: main, feature" || len(app.macroPlayQueue) != 1 {
		t.Fatalf("Git result was swallowed: message=%q queue=%v next=%v", app.state.Message, app.macroPlayQueue, next != nil)
	}
	app.Update(next())
	if len(app.macroPlayQueue) != 0 || app.state.Message != "Refreshing folder…" {
		t.Fatalf("next macro command did not run after Git result: message=%q queue=%v", app.state.Message, app.macroPlayQueue)
	}
}

func TestMacroPlaybackAdvancesAfterSynchronousCommandsWithoutUserInput(t *testing.T) {
	app, _ := createTestApp(t)
	app.macroPlayQueue = []string{":set hidden", ":refresh"}
	model, step := app.Update(app.continueMacroPlayback()())
	app = model.(*App)
	if !app.state.ShowHidden || len(app.macroPlayQueue) != 1 || step == nil {
		t.Fatalf("first synchronous command did not advance playback: hidden=%t queue=%v step=%v", app.state.ShowHidden, app.macroPlayQueue, step != nil)
	}
	model, refresh := app.Update(step())
	app = model.(*App)
	if app.state.Message != "Refreshing folder…" || len(app.macroPlayQueue) != 0 || refresh == nil {
		t.Fatalf("second command did not run: message=%q queue=%v refresh=%v", app.state.Message, app.macroPlayQueue, refresh != nil)
	}
}

func TestMacroStoreSaveIsAtomicAndPrivate(t *testing.T) {
	configRoot := testUserConfigDir(t)
	store := NewMacroStore()
	store.Macros["demo"] = &Macro{Name: "demo", Commands: []string{":pwd"}}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configRoot, "ofiles", "macros.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	wantMode := os.FileMode(0o600)
	if runtime.GOOS == "windows" {
		// Windows exposes the read-only attribute rather than POSIX mode bits.
		wantMode = 0o666
	}
	if info.Mode().Perm() != wantMode {
		t.Fatalf("macro file permissions = %o, want %o", info.Mode().Perm(), wantMode)
	}
	loaded, err := LoadMacroStore()
	if err != nil || loaded.Macros["demo"] == nil {
		t.Fatalf("saved macro did not round-trip: store=%+v err=%v", loaded, err)
	}
}
