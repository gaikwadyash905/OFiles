package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func collectJobDone(t *testing.T, cmd tea.Cmd) JobDoneMsg {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		switch message := cmd().(type) {
		case JobCheckMsg:
			cmd = waitForJob(message.Sub)
		case JobWrapperMsg:
			if done, ok := message.Msg.(JobDoneMsg); ok {
				return done
			}
			cmd = waitForJob(message.Sub)
		default:
			t.Fatalf("unexpected job message %T", message)
		}
	}
	t.Fatal("job timed out")
	return JobDoneMsg{}
}

func TestDryRunMoveDoesNotMutateStagingOrFavourites(t *testing.T) {
	app, dir := createTestApp(t)
	app.extensions = nil
	source := filepath.Join(dir, "dry-run-source.txt")
	target := filepath.Join(dir, "dry-run-target.txt")
	if err := os.WriteFile(source, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	app.state.Favourites = append(app.state.Favourites, source)
	_, cmd := app.runCommand(":mv dry-run-source.txt dry-run-target.txt --dry-run")
	if cmd == nil {
		t.Fatal(":mv --dry-run did not start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		model, next := app.Update(cmd())
		app = model.(*App)
		if app.state.Message == "Dry run completed; no files changed" {
			break
		}
		if next == nil {
			t.Fatalf("dry-run move stopped before completion: %q", app.state.Message)
		}
		cmd = next
	}
	if app.state.Message != "Dry run completed; no files changed" {
		t.Fatalf("dry-run move did not complete: %q", app.state.Message)
	}
	if !app.state.Staged[source] || !slices.Contains(app.state.Favourites, source) {
		t.Fatalf("dry-run move mutated path state: staged=%v favourites=%v", app.state.Staged, app.state.Favourites)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("dry-run removed source: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("dry-run created destination: %v", err)
	}
}

func TestFailedPasteRetriesOnlyUnfinishedTarget(t *testing.T) {
	app, dir := createTestApp(t)
	for _, name := range []string{"A", "B"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	good := filepath.Join(dir, "A", "report.txt")
	missing := filepath.Join(dir, "B", "report.txt")
	if err := os.WriteFile(good, []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[good], app.state.Staged[missing] = true, true
	cmd := completePastePlan(t, app, app.doPaste("copy"))
	if cmd == nil || len(app.state.Staged) != 0 {
		t.Fatal("paste did not start or clear active staging")
	}
	done := collectJobDone(t, cmd)
	if done.Err == nil || done.Progress.Completed != 1 || len(done.Incomplete) != 1 || done.Incomplete[0].src != missing || done.Incomplete[0].dst != filepath.Join(dir, "report (copy 1).txt") {
		t.Fatalf("incomplete plan: %+v", done)
	}
	app.Update(JobWrapperMsg{Msg: done})
	if app.state.Jobs[0].Retryable != 1 || len(app.retryJobs[done.JobID]) != 1 {
		t.Fatal("failed job was not made retryable")
	}
	if app.state.Staged[good] || !app.state.Staged[missing] {
		t.Fatalf("staging after partial copy = %v; want only the failed source staged", app.state.Staged)
	}
	if err := os.WriteFile(missing, []byte("retried"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.ShowJobQueue = true
	_, retryCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	retryCmd = completeOverwriteCheck(t, app, retryCmd)
	if retryCmd == nil || len(app.state.Jobs) != 2 || app.state.ShowJobQueue || app.state.Jobs[0].Retryable != 0 {
		t.Fatal("queue did not launch unfinished retry")
	}
	retried := collectJobDone(t, retryCmd)
	if retried.Err != nil || retried.Progress.Completed != 1 {
		t.Fatalf("retry failed: %+v", retried)
	}
	for path, want := range map[string]string{
		filepath.Join(dir, "report.txt"):          "done",
		filepath.Join(dir, "report (copy 1).txt"): "retried",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
}

func TestSkippedAndDryRunPasteKeepSourcesStaged(t *testing.T) {
	for _, mode := range []string{"skipped", "dry-run"} {
		t.Run(mode, func(t *testing.T) {
			app, dir := createTestApp(t)
			app.extensions = nil
			sourceDir := filepath.Join(dir, "staging")
			if err := os.Mkdir(sourceDir, 0o755); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(sourceDir, "source.txt")
			destination := filepath.Join(dir, "source.txt")
			if err := os.WriteFile(source, []byte("source"), 0o644); err != nil {
				t.Fatal(err)
			}
			if mode == "skipped" {
				if err := os.WriteFile(destination, []byte("existing"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app.state.Staged[source] = true
			opts := defaultFileOpOptions()
			if mode == "skipped" {
				opts.ConflictPolicy = fs.ConflictSkip
			} else {
				opts.DryRun = true
			}
			cmd := app.startPasteItems("copy", dir, []jobItem{{src: source, dst: destination}}, opts)
			if cmd == nil {
				t.Fatal("paste job did not start")
			}
			done := collectJobDone(t, cmd)
			app.Update(JobWrapperMsg{Msg: done})
			if !app.state.Staged[source] {
				t.Fatal("unapplied paste source was removed from staging")
			}
			if mode == "skipped" {
				contents, err := os.ReadFile(destination)
				if err != nil || string(contents) != "existing" {
					t.Fatalf("destination contents = %q, err=%v", contents, err)
				}
			} else {
				if _, err := os.Lstat(destination); !os.IsNotExist(err) {
					t.Fatalf("dry-run created destination: %v", err)
				}
			}
		})
	}
}

func TestRetryConfirmsExistingTargetAndKeepsPlanOnCancel(t *testing.T) {
	app, dir := createTestApp(t)
	item := jobItem{src: filepath.Join(dir, "alpha.txt"), dst: filepath.Join(dir, "beta.txt")}
	previous := &models.Job{ID: "old", Action: "copy", Status: models.JobStatusFailed, ConflictPolicy: string(fs.ConflictOverwrite), Retryable: 1}
	app.state.Jobs = []*models.Job{previous}
	app.retryJobs = map[string][]jobItem{"old": {item}}
	app.state.ShowJobQueue = true
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	_, cmd = app.Update(cmd())
	if cmd != nil || app.state.ConfirmAction == "" || app.state.ShowJobQueue || previous.Retryable != 1 {
		t.Fatal("retry skipped overwrite confirmation")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if len(app.retryJobs["old"]) != 1 {
		t.Fatal("canceling retry discarded the unfinished plan")
	}
}

func TestRejectedRetryHookRestoresPlan(t *testing.T) {
	app, _ := createTestApp(t)
	item := jobItem{src: "source", dst: "destination"}
	app.state.Jobs = []*models.Job{{ID: "old", Action: "copy", Retryable: 0}}
	app.Update(ExtensionHookResultMsg{Allowed: false, RetryOf: "old", Items: []jobItem{item}, Message: "blocked"})
	if len(app.retryJobs["old"]) != 1 || app.state.Jobs[0].Retryable != 1 || app.state.Message != "blocked" {
		t.Fatal("rejected hook lost retry plan")
	}
}

func TestCommandHookDoesNotClearUnrelatedStaging(t *testing.T) {
	app, dir := createTestApp(t)
	staged := filepath.Join(dir, "beta.txt")
	app.state.Staged[staged] = true
	item := jobItem{src: filepath.Join(dir, "alpha.txt"), dst: filepath.Join(dir, "copied.txt")}
	_, cmd := app.Update(ExtensionHookResultMsg{Allowed: true, Action: "copy", Items: []jobItem{item}, Opts: defaultFileOpOptions()})
	if cmd == nil || !app.state.Staged[staged] {
		t.Fatal("command hook cleared unrelated staged file")
	}
	if done := collectJobDone(t, cmd); done.Err != nil {
		t.Fatal(done.Err)
	}
}

func TestRetryRunsThroughExtensionHook(t *testing.T) {
	app, dir := createTestApp(t)
	app.extensions = newExtensionSurface(config.Default())
	item := jobItem{src: filepath.Join(dir, "alpha.txt"), dst: filepath.Join(dir, "retry-copy.txt")}
	previous := &models.Job{ID: "old", Action: "copy", Status: models.JobStatusFailed, ConflictPolicy: string(fs.ConflictOverwrite), Retryable: 1}
	app.state.Jobs = []*models.Job{previous}
	app.retryJobs = map[string][]jobItem{"old": {item}}
	app.state.Staged[filepath.Join(dir, "beta.txt")] = true
	app.state.ShowJobQueue = true
	_, hookCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	hookCmd = completeOverwriteCheck(t, app, hookCmd)
	if hookCmd == nil || len(app.retryJobs["old"]) != 0 {
		t.Fatal("retry did not dispatch through hook")
	}
	hookResult, ok := hookCmd().(ExtensionHookResultMsg)
	if !ok || !hookResult.Allowed || hookResult.RetryOf != "old" {
		t.Fatalf("hook result: %+v", hookResult)
	}
	_, jobCmd := app.Update(hookResult)
	if jobCmd == nil || !app.state.Staged[filepath.Join(dir, "beta.txt")] {
		t.Fatal("hook retry did not start or cleared unrelated staging")
	}
	if done := collectJobDone(t, jobCmd); done.Err != nil {
		t.Fatal(done.Err)
	}
}

func TestMoveJobCompletionClearsOnlySourcesThatMoved(t *testing.T) {
	app, dir := createTestApp(t)
	moved := filepath.Join(dir, "alpha.txt")
	kept := filepath.Join(dir, "beta.txt")
	destination := filepath.Join(dir, "moved-alpha.txt")
	if err := os.WriteFile(kept, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[moved] = true
	app.state.Staged[kept] = true
	app.state.Favourites = []string{moved}
	items := []jobItem{{src: moved, dst: destination}, {src: filepath.Join(dir, "missing.txt"), dst: filepath.Join(dir, "missing-destination.txt")}}
	job, cmd := startJobWithTargets("move", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("move job did not start")
	}
	job.StagedSources = stagedSourcesForJob(app, items)
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	app.Update(JobWrapperMsg{Msg: done})
	if app.state.Staged[moved] || !app.state.Staged[kept] {
		t.Fatalf("staged paths after move completion = %v", app.state.Staged)
	}
	if len(done.MovedSources) != 1 || done.MovedSources[0] != moved {
		t.Fatalf("moved sources = %v", done.MovedSources)
	}
	if len(done.MovedPaths) != 1 || done.MovedPaths[0] != (MovedPath{Source: moved, Destination: destination}) {
		t.Fatalf("moved paths = %+v", done.MovedPaths)
	}
	if len(app.state.Favourites) != 1 || app.state.Favourites[0] != destination {
		t.Fatalf("favourites after move = %v", app.state.Favourites)
	}
}

func TestExplicitCopyDoesNotConsumeStagedSource(t *testing.T) {
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "source.txt")
	destination := filepath.Join(dir, "copy.txt")
	if err := os.WriteFile(source, []byte("keep staged"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	items := []jobItem{{src: source, dst: destination}}
	model, cmd := app.Update(ExtensionHookResultMsg{Allowed: true, Action: "copy", Items: items, Opts: defaultFileOpOptions()})
	app = model.(*App)
	if cmd == nil {
		t.Fatal("explicit copy did not start")
	}
	var job *models.Job
	for _, candidate := range app.state.Jobs {
		if candidate.Action == "copy" {
			job = candidate
		}
	}
	if job == nil || len(job.StagedSources) != 0 {
		t.Fatalf("explicit copy consumed staging intent: %+v", job)
	}
	done := collectJobDone(t, cmd)
	app.Update(JobWrapperMsg{Msg: done})
	if !app.state.Staged[source] {
		t.Fatal("explicit copy removed its source from staging")
	}
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "keep staged" {
		t.Fatalf("copy contents=%q err=%v", contents, err)
	}
}

func TestOverwritingRegularFileMoveCapturesUndoBackup(t *testing.T) {
	setOperationHistoryTrashHome(t)
	_, dir := createTestApp(t)
	source := filepath.Join(dir, "incoming.txt")
	destination := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := []jobItem{{src: source, dst: destination}}
	job, cmd := startJobWithTargets("move", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("move job did not start")
	}
	done := collectJobDone(t, cmd)
	if done.Err != nil {
		t.Fatal(done.Err)
	}
	if len(done.UndoMoves) != 1 || len(done.UndoSources) != 1 || len(done.UndoBackups) != 1 || done.UndoBackups[0] == nil || done.UndoKinds[0] != "overwrite-move" {
		t.Fatalf("overwriting regular-file move lacks undo evidence: %+v", done)
	}
	backupContents, err := os.ReadFile(done.UndoBackups[0].TrashedPath)
	if err != nil || string(backupContents) != "existing" {
		t.Fatalf("previous destination was not preserved in Trash: contents=%q err=%v", backupContents, err)
	}
	newContents, err := os.ReadFile(destination)
	if err != nil || string(newContents) != "incoming" {
		t.Fatalf("move destination contents=%q err=%v", newContents, err)
	}
}

func TestDirectoryMergeMoveRemainsOutsideUndo(t *testing.T) {
	setOperationHistoryTrashHome(t)
	root := t.TempDir()
	sourceDir := filepath.Join(root, "incoming")
	destinationDir := filepath.Join(root, "existing")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(destinationDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "new.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destinationDir, "old.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	job, cmd := startJobWithTargets("move", []jobItem{{src: sourceDir, dst: destinationDir}}, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("directory merge move did not start")
	}
	done := collectJobDone(t, cmd)
	if done.Err != nil {
		t.Fatal(done.Err)
	}
	if len(done.UndoMoves) != 0 || len(done.UndoBackups) != 0 {
		t.Fatalf("directory merge was incorrectly marked undoable: moves=%v backups=%v", done.UndoMoves, done.UndoBackups)
	}
	for name, expected := range map[string]string{"old.txt": "old", "new.txt": "new"} {
		contents, err := os.ReadFile(filepath.Join(destinationDir, name))
		if err != nil || string(contents) != expected {
			t.Fatalf("merged %s contents=%q err=%v", name, contents, err)
		}
	}
}
