//go:build linux

package ui

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func TestCrossDeviceMoveJobCanBeUndone(t *testing.T) {
	targetDir, err := os.MkdirTemp("/dev/shm", "ofiles-cross-device-undo-")
	if err != nil {
		t.Skipf("separate /dev/shm filesystem unavailable: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(targetDir) })

	app, sourceDir := createTestApp(t)
	t.Cleanup(app.Shutdown)
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	app.undoJournalPath = journal
	app.undoJournalLock, err = acquireUndoJournalLease(journal)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "cross-device-source.txt")
	destination := filepath.Join(targetDir, "cross-device-destination.txt")
	if err := os.WriteFile(source, []byte("move across devices safely"), 0o600); err != nil {
		t.Fatal(err)
	}
	sourceInfo, err := os.Stat(filepath.Dir(source))
	if err != nil {
		t.Fatal(err)
	}
	targetInfo, err := os.Stat(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	sourceStat, sourceOK := sourceInfo.Sys().(*syscall.Stat_t)
	targetStat, targetOK := targetInfo.Sys().(*syscall.Stat_t)
	if !sourceOK || !targetOK || sourceStat.Dev == targetStat.Dev {
		t.Skip("temporary directory and /dev/shm are on the same filesystem")
	}

	items := []jobItem{{src: source, dst: destination}}
	options := defaultFileOpOptions()
	options.ConflictPolicy = fs.ConflictSkip
	options.Resume = false
	job, cmd := startJobWithTargets("move", items, options)
	if job == nil || cmd == nil {
		t.Fatal("cross-device move job did not start")
	}
	job.StagedSources = stagedSourcesForJob(app, items)
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	if done.Err != nil || done.Fallbacks != 1 || len(done.UndoMoves) != 1 || len(done.UndoKinds) != 1 || done.UndoKinds[0] != "move" {
		t.Fatalf("cross-device move result: err=%v fallbacks=%d undo=%v kinds=%v", done.Err, done.Fallbacks, done.UndoMoves, done.UndoKinds)
	}
	app.Update(JobWrapperMsg{Msg: done})
	if len(app.undoHistory) != 1 || app.undoHistory[0].Kind != "move" {
		t.Fatalf("cross-device undo history = %+v", app.undoHistory)
	}
	app.Shutdown()
	restarted := newJournalTestApp(t, sourceDir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "move" {
		t.Fatalf("cross-device undo history after restart = %+v", restarted.undoHistory)
	}

	cmd = restarted.undoLastOperation()
	if cmd == nil {
		t.Fatal("cross-device undo did not start")
	}
	result, ok := cmd().(fileMutationMsg)
	if !ok || result.Err != nil {
		t.Fatalf("cross-device undo result = %#v", result)
	}
	restarted.Update(result)
	contents, err := os.ReadFile(source)
	if err != nil || string(contents) != "move across devices safely" {
		t.Fatalf("source restore: contents=%q err=%v", contents, err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("cross-device destination remained after undo: %v", err)
	}
}

func TestCrossDeviceOverwritingMoveCanRestoreBothFiles(t *testing.T) {
	setOperationHistoryTrashHome(t)
	targetDir, err := os.MkdirTemp("/dev/shm", "ofiles-cross-device-overwrite-")
	if err != nil {
		t.Skipf("separate /dev/shm filesystem unavailable: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(targetDir) })
	app, sourceDir := createTestApp(t)
	t.Cleanup(app.Shutdown)
	source := filepath.Join(sourceDir, "incoming.txt")
	destination := filepath.Join(targetDir, "existing.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	sourceInfo, err := os.Stat(filepath.Dir(source))
	if err != nil {
		t.Fatal(err)
	}
	targetInfo, err := os.Stat(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	sourceStat, sourceOK := sourceInfo.Sys().(*syscall.Stat_t)
	targetStat, targetOK := targetInfo.Sys().(*syscall.Stat_t)
	if !sourceOK || !targetOK || sourceStat.Dev == targetStat.Dev {
		t.Skip("temporary directory and /dev/shm are on the same filesystem")
	}
	items := []jobItem{{src: source, dst: destination}}
	job, cmd := startJobWithTargets("move", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("cross-device overwrite move did not start")
	}
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	if done.Err != nil || done.Fallbacks != 1 || len(done.UndoKinds) != 1 || done.UndoKinds[0] != "overwrite-move" {
		t.Fatalf("cross-device overwrite result: err=%v fallbacks=%d kinds=%v", done.Err, done.Fallbacks, done.UndoKinds)
	}
	app.Update(JobWrapperMsg{Msg: done})
	result := app.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("cross-device overwrite undo failed: %v", result.Err)
	}
	app.Update(result)
	for path, expected := range map[string]string{source: "incoming", destination: "existing"} {
		contents, err := os.ReadFile(path)
		if err != nil || string(contents) != expected {
			t.Fatalf("restored %s contents=%q err=%v", path, contents, err)
		}
	}
}
