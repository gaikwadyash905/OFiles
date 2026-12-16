package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func newJournalTestApp(t *testing.T, cwd, journal string) *App {
	t.Helper()
	app, err := newAppModel(cwd, AppOptions{UndoJournalPath: journal})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Shutdown)
	return app
}

func recordJournalRename(t *testing.T, app *App, source, destination string) {
	t.Helper()
	if err := os.Rename(source, destination); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	app.undoSequence++
	app.appendUndo(undoRecord{
		ID: app.undoSequence, Action: "rename", Kind: "rename",
		Moves: []MovedPath{{Source: source, Destination: destination}}, Sources: []os.FileInfo{info},
	})
}

func TestUndoJournalSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "draft.txt")
	destination := filepath.Join(dir, "final.txt")
	if err := os.WriteFile(source, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := newJournalTestApp(t, dir, journal)
	recordJournalRename(t, first, source, destination)
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("journal was not persisted: %v", err)
	}
	competing := newJournalTestApp(t, dir, journal)
	if len(competing.undoHistory) != 0 || !strings.Contains(competing.state.Message, "Persistent undo disabled") {
		t.Fatalf("second instance did not fall back to session undo: history=%+v message=%q", competing.undoHistory, competing.state.Message)
	}
	competing.Shutdown()
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].ID != 1 {
		t.Fatalf("reloaded history = %+v", restarted.undoHistory)
	}
	cmd := restarted.undoLastOperation()
	if cmd == nil {
		t.Fatal("reloaded undo did not start")
	}
	result, ok := cmd().(fileMutationMsg)
	if !ok || result.Err != nil {
		t.Fatalf("undo result = %#v", result)
	}
	restarted.Update(result)
	contents, err := os.ReadFile(source)
	if err != nil || string(contents) != "keep me" {
		t.Fatalf("undo did not restore original file: contents=%q err=%v", contents, err)
	}
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Fatalf("empty undo journal was retained: %v", err)
	}
}

func TestChmodUndoSurvivesRestart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has read-only semantics rather than Unix permission bits")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(path, []byte("echo ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	app := newJournalTestApp(t, dir, journal)
	_, cmd := app.runCommand("chmod 755 script.sh")
	msg, ok := cmd().(permissionsChangedMsg)
	if !ok || len(msg.Changes) != 1 || msg.Changes[0].Err != nil {
		t.Fatalf("chmod result = %#v", msg)
	}
	model, _ := app.Update(msg)
	app = model.(*App)
	if len(app.undoHistory) != 1 || app.undoHistory[0].Kind != "chmod" {
		t.Fatalf("chmod undo history = %#v", app.undoHistory)
	}
	app.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "chmod" {
		t.Fatalf("reloaded chmod undo history = %#v", restarted.undoHistory)
	}
	result, ok := restarted.undoLastOperation()().(fileMutationMsg)
	if !ok || result.Err != nil {
		t.Fatalf("chmod undo result = %#v", result)
	}
	model, _ = restarted.Update(result)
	restarted = model.(*App)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("restored mode = %v, err=%v", info, err)
	}
	if len(restarted.undoHistory) != 0 {
		t.Fatalf("successful chmod undo left history: %#v", restarted.undoHistory)
	}
}

func TestChmodUndoRefusesFileChangedAfterOperation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has read-only semantics rather than Unix permission bits")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(path, []byte("echo ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := newJournalTestApp(t, dir, filepath.Join(t.TempDir(), "ofiles", "undo.json"))
	_, cmd := app.runCommand("chmod 755 script.sh")
	msg, ok := cmd().(permissionsChangedMsg)
	if !ok || len(msg.Changes) != 1 || msg.Changes[0].Err != nil {
		t.Fatalf("chmod result = %#v", msg)
	}
	app.Update(msg)
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	result, ok := app.undoLastOperation()().(fileMutationMsg)
	if !ok || result.Err == nil {
		t.Fatalf("undo after changing mode = %#v, want a refusal", result)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("later mode was overwritten: mode=%v err=%v", info, err)
	}
}

func TestChmodUndoRefusesReplacementAfterRestart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has read-only semantics rather than Unix permission bits")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(path, []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	app := newJournalTestApp(t, dir, journal)
	_, cmd := app.runCommand("chmod 755 script.sh")
	msg, ok := cmd().(permissionsChangedMsg)
	if !ok || len(msg.Changes) != 1 || msg.Changes[0].Err != nil {
		t.Fatalf("chmod result = %#v", msg)
	}
	app.Update(msg)
	app.Shutdown()
	if err := os.Rename(path, filepath.Join(dir, "original.sh")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	restarted := newJournalTestApp(t, dir, journal)
	result, ok := restarted.undoLastOperation()().(fileMutationMsg)
	if !ok || result.Err == nil || !strings.Contains(result.Err.Error(), "no longer the same file") {
		t.Fatalf("undo after replacement = %#v, want identity refusal", result)
	}
	contents, err := os.ReadFile(path)
	if err != nil || string(contents) != "replacement\n" {
		t.Fatalf("replacement content = %q, err=%v", contents, err)
	}
}

func TestUndoJournalRefusesReplacementAfterRestart(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "draft.txt")
	destination := filepath.Join(dir, "final.txt")
	if err := os.WriteFile(source, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := newJournalTestApp(t, dir, journal)
	recordJournalRename(t, first, source, destination)
	first.Shutdown()
	if err := os.Rename(destination, filepath.Join(dir, "held.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}

	restarted := newJournalTestApp(t, dir, journal)
	cmd := restarted.undoLastOperation()
	if cmd == nil {
		t.Fatal("reloaded undo did not start")
	}
	result := cmd().(fileMutationMsg)
	if result.Err == nil || !strings.Contains(result.Err.Error(), "different file") {
		t.Fatalf("replacement was not protected: %v", result.Err)
	}
	if _, err := os.Stat(destination); err != nil {
		t.Fatalf("replacement disappeared: %v", err)
	}
}

func TestUndoJournalPersistsCrossDeviceMoveKind(t *testing.T) {
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "before.txt")
	destination := filepath.Join(dir, "after.txt")
	if err := os.WriteFile(destination, []byte("moved"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	first := newJournalTestApp(t, dir, journal)
	first.appendUndo(undoRecord{
		ID: 1, Action: "cross-device move", Kind: "move",
		Moves: []MovedPath{{Source: source, Destination: destination}}, Sources: []os.FileInfo{info},
	})
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "move" {
		t.Fatalf("cross-device move kind did not survive restart: %+v", restarted.undoHistory)
	}
	result := restarted.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("reloaded cross-device move undo failed: %v", result.Err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("reloaded cross-device undo did not restore source: %v", err)
	}
}

func TestUndoJournalPersistsCopyRecoveryAcrossRestart(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "source.txt")
	destination := filepath.Join(dir, "copy.txt")
	secondDestination := filepath.Join(dir, "copy-two.txt")
	if err := os.WriteFile(source, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("copied"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondDestination, []byte("copied twice"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	first := newJournalTestApp(t, dir, journal)
	secondInfo, err := os.Lstat(secondDestination)
	if err != nil {
		t.Fatal(err)
	}
	first.appendUndo(undoRecord{
		ID: 1, Action: "copy", Kind: "copy", Moves: []MovedPath{{Source: source, Destination: destination}, {Source: source, Destination: secondDestination}},
		Sources: []os.FileInfo{info, secondInfo},
	})
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "copy" {
		t.Fatalf("copy history did not survive restart: %+v", restarted.undoHistory)
	}
	result := restarted.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("reloaded copy undo failed: %v", result.Err)
	}
	restarted.Update(result)
	for _, copied := range []string{destination, secondDestination} {
		if _, err := os.Lstat(copied); !os.IsNotExist(err) {
			t.Fatalf("copy %q remained after undo: %v", copied, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", "copy.txt"))
	if err != nil || string(data) != "copied" {
		t.Fatalf("copy not recoverable from Trash: data=%q err=%v", data, err)
	}
	data, err = os.ReadFile(filepath.Join(dataHome, "Trash", "files", "copy-two.txt"))
	if err != nil || string(data) != "copied twice" {
		t.Fatalf("second copy not recoverable from Trash: data=%q err=%v", data, err)
	}
	data, err = os.ReadFile(source)
	if err != nil || string(data) != "original" {
		t.Fatalf("original source changed: data=%q err=%v", data, err)
	}
}

func TestUndoJournalPersistsNewlyCreatedItemAcrossRestart(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	destination := filepath.Join(dir, "new.txt")
	first := newJournalTestApp(t, dir, journal)
	_, cmd := first.runCommand(":N new.txt")
	if cmd == nil {
		t.Fatal("create command did not start")
	}
	result, ok := cmd().(fileMutationMsg)
	if !ok || result.Err != nil || len(result.UndoRecords) != 1 {
		t.Fatalf("create result = %#v", result)
	}
	first.Update(result)
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("creation undo was not persisted: %v", err)
	}
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "copy" {
		t.Fatalf("created item undo history after restart = %#v", restarted.undoHistory)
	}
	undo := restarted.undoLastOperation()()
	undoResult, ok := undo.(fileMutationMsg)
	if !ok || undoResult.Err != nil {
		t.Fatalf("restarted create undo = %#v", undo)
	}
	restarted.Update(undoResult)
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("created file remained after restarted undo: %v", err)
	}
	contents, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", "new.txt"))
	if err != nil || len(contents) != 0 {
		t.Fatalf("created file was not recoverable from Trash: contents=%q err=%v", contents, err)
	}
}

func TestOverwritingMoveUndoRestoresPreviousDestinationAfterRestart(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "incoming.txt")
	destination := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := newJournalTestApp(t, dir, journal)
	first.state.Favourites = []string{source, destination}
	first.state.Staged[source] = true
	first.state.Staged[destination] = true
	items := []jobItem{{src: source, dst: destination}}
	job, command := startJobWithTargets("move", items, defaultFileOpOptions())
	if job == nil || command == nil {
		t.Fatal("overwrite move did not start")
	}
	job.StagedSources = stagedSourcesForJob(first, items)
	captureJobPathState(job, first)
	first.state.Jobs = append(first.state.Jobs, job)
	done := collectJobDone(t, command)
	if done.Err != nil || len(done.UndoMoves) != 1 || len(done.UndoBackups) != 1 || done.UndoBackups[0] == nil {
		t.Fatalf("overwrite move result: err=%v undo=%v backups=%v", done.Err, done.UndoMoves, done.UndoBackups)
	}
	first.Update(JobWrapperMsg{Msg: done})
	if len(first.undoHistory) != 1 || first.undoHistory[0].Kind != "overwrite-move" {
		t.Fatalf("overwrite move was not journaled: %+v", first.undoHistory)
	}
	if !slices.Contains(first.state.Favourites, destination) || !first.state.Staged[destination] {
		t.Fatalf("overwrite move unexpectedly changed existing destination state: favourites=%v staged=%v", first.state.Favourites, first.state.Staged)
	}
	backupPath := done.UndoBackups[0].TrashedPath
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("overwrite undo journal was not persisted: %v", err)
	}
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "overwrite-move" {
		t.Fatalf("overwrite undo did not survive restart: %+v", restarted.undoHistory)
	}
	restarted.state.Favourites = []string{destination}
	if err := os.WriteFile(source, []byte("later file"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocked := restarted.undoLastOperation()().(fileMutationMsg)
	if blocked.Err == nil {
		t.Fatal("overwrite undo replaced a path created after the move")
	}
	restarted.Update(blocked)
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "later file" {
		t.Fatalf("undo changed the new source occupant: contents=%q err=%v", contents, err)
	}
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "incoming" {
		t.Fatalf("blocked undo changed moved destination: contents=%q err=%v", contents, err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	result := restarted.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("overwrite move undo failed: %v", result.Err)
	}
	restarted.Update(result)
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "incoming" {
		t.Fatalf("moved source was not restored: contents=%q err=%v", contents, err)
	}
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "existing" {
		t.Fatalf("previous destination was not restored: contents=%q err=%v", contents, err)
	}
	if _, err := os.Lstat(backupPath); !os.IsNotExist(err) {
		t.Fatalf("restored backup remained in Trash: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataHome, "Trash", "files", "existing.txt")); !os.IsNotExist(err) {
		t.Fatalf("restored destination remains in Trash: %v", err)
	}
	if !slices.Contains(restarted.state.Favourites, source) || !slices.Contains(restarted.state.Favourites, destination) {
		t.Fatalf("undo did not restore both favourite paths: %v", restarted.state.Favourites)
	}
	if !restarted.state.Staged[source] || !restarted.state.Staged[destination] {
		t.Fatalf("undo did not restore both staged paths: %v", restarted.state.Staged)
	}
}

func TestOverwritingCopyUndoRestoresPreviousDestinationAfterRestart(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "incoming.txt")
	destination := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := newJournalTestApp(t, dir, journal)
	first.state.Favourites = []string{destination}
	first.state.Staged[source] = true
	first.state.Staged[destination] = true
	items := []jobItem{{src: source, dst: destination}}
	job, command := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || command == nil {
		t.Fatal("overwrite copy did not start")
	}
	job.StagedSources = stagedSourcesForJob(first, items)
	captureJobPathState(job, first)
	first.state.Jobs = append(first.state.Jobs, job)
	done := collectJobDone(t, command)
	if done.Err != nil || len(done.UndoCopies) != 1 || len(done.UndoCopyBackups) != 1 || done.UndoCopyBackups[0] == nil {
		t.Fatalf("overwrite copy result: err=%v undo=%v backups=%v", done.Err, done.UndoCopies, done.UndoCopyBackups)
	}
	first.Update(JobWrapperMsg{Msg: done})
	if len(first.undoHistory) != 1 || first.undoHistory[0].Kind != "overwrite-copy" {
		t.Fatalf("overwrite copy was not recorded: %+v", first.undoHistory)
	}
	backupPath := done.UndoCopyBackups[0].TrashedPath
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("overwrite copy undo journal was not persisted: %v", err)
	}
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "overwrite-copy" {
		t.Fatalf("overwrite copy undo did not survive restart: %+v", restarted.undoHistory)
	}
	result := restarted.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("reloaded overwrite copy undo failed: %v", result.Err)
	}
	restarted.Update(result)
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "existing" {
		t.Fatalf("reloaded undo did not restore previous destination: contents=%q err=%v", contents, err)
	}
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "incoming" {
		t.Fatalf("reloaded undo changed source: contents=%q err=%v", contents, err)
	}
	if _, err := os.Lstat(backupPath); !os.IsNotExist(err) {
		t.Fatalf("restored destination backup remains in Trash: %v", err)
	}
	trashEntries, err := os.ReadDir(filepath.Join(dataHome, "Trash", "files"))
	if err != nil || len(trashEntries) != 1 {
		t.Fatalf("replacement copy not retained in Trash: entries=%v err=%v", trashEntries, err)
	}
	if contents, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", trashEntries[0].Name())); err != nil || string(contents) != "incoming" {
		t.Fatalf("replacement copy not recoverable after restart: contents=%q err=%v", contents, err)
	}
	if !restarted.state.Staged[source] || !restarted.state.Staged[destination] || !slices.Contains(restarted.state.Favourites, destination) {
		t.Fatalf("reloaded undo did not restore path state: staged=%v favourites=%v", restarted.state.Staged, restarted.state.Favourites)
	}
}

func TestAdditiveDirectoryMergeUndoRestoresAfterRestart(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "incoming")
	destination := filepath.Join(dir, "existing")
	if err := os.MkdirAll(filepath.Join(source, "new-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(destination, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string]string{
		filepath.Join(source, "new.txt"):                 "new",
		filepath.Join(source, "new-dir", "deep.txt"):     "deep",
		filepath.Join(source, "shared", "added.txt"):     "added",
		filepath.Join(destination, "shared", "keep.txt"): "keep",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first := newJournalTestApp(t, dir, journal)
	first.state.Staged[source] = true
	items := []jobItem{{src: source, dst: destination}}
	job, command := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || command == nil {
		t.Fatal("additive directory merge did not start")
	}
	job.StagedSources = stagedSourcesForJob(first, items)
	captureJobPathState(job, first)
	first.state.Jobs = append(first.state.Jobs, job)
	done := collectJobDone(t, command)
	if done.Err != nil || len(done.UndoCopies) != 3 {
		t.Fatalf("additive merge result: err=%v undo=%v", done.Err, done.UndoCopies)
	}
	first.Update(JobWrapperMsg{Msg: done})
	if len(first.undoHistory) != 1 || len(first.undoHistory[0].Moves) != 3 {
		t.Fatalf("merge did not produce one grouped undo record: %+v", first.undoHistory)
	}
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 1 || restarted.undoHistory[0].Kind != "copy" || len(restarted.undoHistory[0].Moves) != 3 {
		t.Fatalf("grouped merge undo did not survive restart: %+v", restarted.undoHistory)
	}
	result := restarted.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("reloaded merge undo failed: %v", result.Err)
	}
	restarted.Update(result)
	for _, added := range []string{
		filepath.Join(destination, "new.txt"),
		filepath.Join(destination, "new-dir"),
		filepath.Join(destination, "shared", "added.txt"),
	} {
		if _, err := os.Lstat(added); !os.IsNotExist(err) {
			t.Fatalf("merged addition %q remained after restart undo: %v", added, err)
		}
	}
	if contents, err := os.ReadFile(filepath.Join(destination, "shared", "keep.txt")); err != nil || string(contents) != "keep" {
		t.Fatalf("restart undo changed existing destination: contents=%q err=%v", contents, err)
	}
	if !restarted.state.Staged[source] {
		t.Fatal("restart undo did not restore staged source")
	}
	if contents, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", "new-dir", "deep.txt")); err != nil || string(contents) != "deep" {
		t.Fatalf("merged directory was not preserved in Trash: contents=%q err=%v", contents, err)
	}
}

func TestDirectoryMergeChildOverwriteUndoRestoresAfterRestart(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "incoming")
	destination := filepath.Join(dir, "existing")
	if err := os.MkdirAll(filepath.Join(source, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(destination, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string]string{
		filepath.Join(source, "shared", "replace.txt"):        "new",
		filepath.Join(source, "shared", "replace-2.txt"):      "new second",
		filepath.Join(source, "shared", "added.txt"):          "added",
		filepath.Join(destination, "shared", "replace.txt"):   "old",
		filepath.Join(destination, "shared", "replace-2.txt"): "old second",
		filepath.Join(destination, "shared", "keep.txt"):      "keep",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first := newJournalTestApp(t, dir, journal)
	first.state.Staged[source] = true
	items := []jobItem{{src: source, dst: destination}}
	job, command := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || command == nil {
		t.Fatal("directory merge did not start")
	}
	job.StagedSources = stagedSourcesForJob(first, items)
	captureJobPathState(job, first)
	first.state.Jobs = append(first.state.Jobs, job)
	done := collectJobDone(t, command)
	if done.Err != nil || len(done.UndoCopies) != 3 || len(done.UndoCopyBackups) != 3 {
		t.Fatalf("directory merge result: err=%v copies=%v backups=%v", done.Err, done.UndoCopies, done.UndoCopyBackups)
	}
	first.Update(JobWrapperMsg{Msg: done})
	var replacementRecord *undoRecord
	for index := range first.undoHistory {
		if first.undoHistory[index].Kind == "overwrite-copy-batch" {
			replacementRecord = &first.undoHistory[index]
		}
	}
	if len(first.undoHistory) != 2 || replacementRecord == nil || len(replacementRecord.Moves) != 2 {
		t.Fatalf("expected one additive and one grouped replacement undo entry, got %+v", first.undoHistory)
	}
	first.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	if len(restarted.undoHistory) != 2 {
		t.Fatalf("directory merge undo entries did not survive restart: %+v", restarted.undoHistory)
	}
	for index := 0; index < 2; index++ {
		result := restarted.undoLastOperation()().(fileMutationMsg)
		if result.Err != nil {
			t.Fatalf("reloaded directory merge undo %d failed: %v", index, result.Err)
		}
		restarted.Update(result)
	}
	for _, path := range []string{
		filepath.Join(destination, "shared", "added.txt"),
	} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("added child %q remained after reloaded undo: %v", path, err)
		}
	}
	for path, want := range map[string]string{
		filepath.Join(destination, "shared", "replace.txt"):   "old",
		filepath.Join(destination, "shared", "replace-2.txt"): "old second",
	} {
		if contents, err := os.ReadFile(path); err != nil || string(contents) != want {
			t.Fatalf("reloaded undo did not restore replaced child %q: contents=%q err=%v", path, contents, err)
		}
	}
	if contents, err := os.ReadFile(filepath.Join(destination, "shared", "keep.txt")); err != nil || string(contents) != "keep" {
		t.Fatalf("reloaded undo changed unaffected child: contents=%q err=%v", contents, err)
	}
	entries, err := os.ReadDir(filepath.Join(dataHome, "Trash", "files"))
	if err != nil || len(entries) != 3 {
		t.Fatalf("copied merge children were not retained in Trash: entries=%v err=%v", entries, err)
	}
}

func TestDirectoryMergeOverwriteUndoPersistsRemainingItemsAfterPartialFailure(t *testing.T) {
	setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	journal := filepath.Join(t.TempDir(), "ofiles", "undo.json")
	source := filepath.Join(dir, "incoming")
	destination := filepath.Join(dir, "existing")
	for _, root := range []string{filepath.Join(source, "shared"), filepath.Join(destination, "shared")} {
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, contents := range map[string]string{
		filepath.Join(source, "shared", "a.txt"):      "new a",
		filepath.Join(source, "shared", "b.txt"):      "new b",
		filepath.Join(destination, "shared", "a.txt"): "old a",
		filepath.Join(destination, "shared", "b.txt"): "old b",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := newJournalTestApp(t, dir, journal)
	items := []jobItem{{src: source, dst: destination}}
	job, command := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || command == nil {
		t.Fatal("directory merge did not start")
	}
	job.StagedSources = stagedSourcesForJob(app, items)
	captureJobPathState(job, app)
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, command)
	if done.Err != nil || len(done.UndoCopies) != 2 {
		t.Fatalf("directory merge result: err=%v copies=%v", done.Err, done.UndoCopies)
	}
	app.Update(JobWrapperMsg{Msg: done})
	if len(app.undoHistory) != 1 || app.undoHistory[0].Kind != "overwrite-copy-batch" || len(app.undoHistory[0].Moves) != 2 {
		t.Fatalf("replacements were not grouped: %+v", app.undoHistory)
	}
	last := app.undoHistory[0].Moves[1]
	if err := os.Remove(app.undoHistory[0].TrashEntries[1].TrashedPath); err != nil {
		t.Fatal(err)
	}
	result := app.undoLastOperation()().(fileMutationMsg)
	if result.Err == nil || result.UndoRecordReplacement == nil {
		t.Fatalf("expected partial failure with a remaining grouped record: %+v", result)
	}
	app.Update(result)
	if len(app.undoHistory) != 1 || len(app.undoHistory[0].Moves) != 1 || app.undoHistory[0].Moves[0] != last {
		t.Fatalf("remaining replacement was not retained: %+v", app.undoHistory)
	}
	if contents, err := os.ReadFile(filepath.Join(destination, "shared", "a.txt")); err != nil || string(contents) != "old a" {
		t.Fatalf("completed replacement was not restored: contents=%q err=%v", contents, err)
	}
	if contents, err := os.ReadFile(last.Destination); err != nil || string(contents) != "new b" {
		t.Fatalf("failed replacement changed unexpectedly: contents=%q err=%v", contents, err)
	}
	app.Shutdown()

	restarted := newJournalTestApp(t, dir, journal)
	defer restarted.Shutdown()
	if len(restarted.undoHistory) != 1 || len(restarted.undoHistory[0].Moves) != 1 || restarted.undoHistory[0].Moves[0] != last {
		t.Fatalf("partial undo remainder did not survive restart: %+v", restarted.undoHistory)
	}
}

func TestRestoringOneBatchedCopyBackupKeepsOtherUndoItems(t *testing.T) {
	setOperationHistoryTrashHome(t)
	dir := t.TempDir()
	app := newJournalTestApp(t, dir, filepath.Join(t.TempDir(), "ofiles", "undo.json"))
	first := &fs.TrashEntry{OriginalPath: filepath.Join(dir, "a.txt"), TrashedPath: filepath.Join(dir, "trash", "a.txt")}
	second := &fs.TrashEntry{OriginalPath: filepath.Join(dir, "b.txt"), TrashedPath: filepath.Join(dir, "trash", "b.txt")}
	app.appendUndo(undoRecord{
		ID: 1, Action: "copy replacements", Kind: "overwrite-copy-batch",
		Moves:        []MovedPath{{Source: "source-a", Destination: first.OriginalPath}, {Source: "source-b", Destination: second.OriginalPath}},
		TrashEntries: []*fs.TrashEntry{first, second},
	})
	app.forgetRestoredTrashPath(first.TrashedPath)
	if len(app.undoHistory) != 1 || len(app.undoHistory[0].Moves) != 1 || app.undoHistory[0].Moves[0].Destination != second.OriginalPath || len(app.undoHistory[0].TrashEntries) != 1 || app.undoHistory[0].TrashEntries[0].TrashedPath != second.TrashedPath {
		t.Fatalf("restoring one saved destination discarded unrelated undo entries: %+v", app.undoHistory)
	}
}

func TestUndoJournalRejectsInvalidAndOversizedFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "undo.json")
	if err := os.WriteFile(path, []byte(`{"version":99,"records":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadUndoJournal(path); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("unsupported journal version was accepted: %v", err)
	}
	if err := os.WriteFile(path, make([]byte, maxUndoJournalSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadUndoJournal(path); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized journal was accepted: %v", err)
	}
}
