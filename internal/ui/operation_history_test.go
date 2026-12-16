package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func runMutationForTest(t *testing.T, app *App, command string) fileMutationMsg {
	t.Helper()
	model, cmd := app.runCommand(command)
	app = model.(*App)
	if cmd == nil {
		t.Fatalf("%s returned no operation", command)
	}
	result := cmd()
	msg, ok := result.(fileMutationMsg)
	if !ok {
		t.Fatalf("%s returned %T, want fileMutationMsg", command, result)
	}
	if msg.Err != nil {
		t.Fatalf("%s failed: %v", command, msg.Err)
	}
	app.Update(msg)
	return msg
}

func TestRenameUndoHistorySupportsMultipleStepsAndRemapsState(t *testing.T) {
	app, dir := createTestApp(t)
	alpha := filepath.Join(dir, "alpha.txt")
	if err := os.WriteFile(alpha, []byte("contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[alpha] = true
	app.state.Favourites = []string{alpha}

	runMutationForTest(t, app, ":rename alpha.txt step-one.txt")
	runMutationForTest(t, app, ":rename step-one.txt step-two.txt")
	if len(app.undoHistory) != 2 {
		t.Fatalf("undo history has %d entries, want 2", len(app.undoHistory))
	}

	for _, want := range []string{"step-one.txt", "alpha.txt"} {
		model, cmd := app.runCommand(":undo")
		app = model.(*App)
		if cmd == nil {
			t.Fatalf("undo %s returned no operation", want)
		}
		msg, ok := cmd().(fileMutationMsg)
		if !ok || msg.Err != nil {
			t.Fatalf("undo %s returned %#v", want, msg)
		}
		app.Update(msg)
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Fatalf("undo did not restore %s: %v", want, err)
		}
	}
	if len(app.undoHistory) != 0 {
		t.Fatalf("undo history still has %d entries", len(app.undoHistory))
	}
	if !app.state.Staged[alpha] || len(app.state.Favourites) != 1 || app.state.Favourites[0] != alpha {
		t.Fatalf("undo did not restore staged/favourite paths: staged=%v favourites=%v", app.state.Staged, app.state.Favourites)
	}
}

func TestMoveJobCanBeUndoneAndRestoresStagingAndFavourite(t *testing.T) {
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "move-source.txt")
	destination := filepath.Join(dir, "move-destination.txt")
	if err := os.WriteFile(source, []byte("move safely"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	app.state.Favourites = []string{source}
	items := []jobItem{{src: source, dst: destination}}
	job, cmd := startJobWithTargets("move", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("move job did not start")
	}
	job.StagedSources = stagedSourcesForJob(app, items)
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	if len(done.UndoMoves) != 1 || len(done.UndoSources) != 1 || len(done.UndoKinds) != 1 || done.UndoKinds[0] != "rename" {
		t.Fatalf("undo evidence = moves %v, sources %d", done.UndoMoves, len(done.UndoSources))
	}
	app.Update(JobWrapperMsg{Msg: done})
	if _, err := os.Lstat(source); !os.IsNotExist(err) || len(app.undoHistory) != 1 {
		t.Fatalf("move completion history=%d source error=%v", len(app.undoHistory), err)
	}
	model, undoCmd := app.runCommand(":undo")
	app = model.(*App)
	if undoCmd == nil {
		t.Fatal(":undo did not start")
	}
	mutation, ok := undoCmd().(fileMutationMsg)
	if !ok || mutation.Err != nil {
		t.Fatalf("undo result = %#v", mutation)
	}
	app.Update(mutation)
	data, err := os.ReadFile(source)
	if err != nil || string(data) != "move safely" {
		t.Fatalf("restored source contents = %q, err=%v", data, err)
	}
	if app.state.Staged[source] != true || len(app.state.Favourites) != 1 || app.state.Favourites[0] != source {
		t.Fatalf("restored path state staged=%v favourites=%v", app.state.Staged, app.state.Favourites)
	}
	if len(app.undoHistory) != 0 {
		t.Fatalf("undo history retains %d entry after undo", len(app.undoHistory))
	}
}

func TestUndoMovedOperationRestoresWithoutOverwriting(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "original.txt")
	destination := filepath.Join(dir, "moved.txt")
	if err := os.WriteFile(destination, []byte("moved contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	record := undoRecord{
		Action: "cross-device move", Kind: "move", Moves: []MovedPath{{Source: source, Destination: destination}},
		Sources: []os.FileInfo{info},
	}
	moves, err := undoMovedOperation(record)
	if err != nil || len(moves) != 1 || moves[0].Source != destination || moves[0].Destination != source {
		t.Fatalf("undo cross-device move = %+v, err=%v", moves, err)
	}
	contents, err := os.ReadFile(source)
	if err != nil || string(contents) != "moved contents" {
		t.Fatalf("restored contents = %q, err=%v", contents, err)
	}
}

func TestUndoMovedOperationPreservesBothPathsOnConflict(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "original.txt")
	destination := filepath.Join(dir, "moved.txt")
	if err := os.WriteFile(source, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("moved contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	record := undoRecord{
		Action: "cross-device move", Kind: "move", Moves: []MovedPath{{Source: source, Destination: destination}},
		Sources: []os.FileInfo{info},
	}
	if _, err := undoMovedOperation(record); err == nil {
		t.Fatal("undo overwrote a path created after the move")
	}
	for path, want := range map[string]string{source: "replacement", destination: "moved contents"} {
		contents, err := os.ReadFile(path)
		if err != nil || string(contents) != want {
			t.Fatalf("path %q = %q, err=%v; want %q", path, contents, err, want)
		}
	}
}

func TestCopyJobUndoMovesEditedCopyToTrashAndRestoresStaging(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "source-folder")
	destination := filepath.Join(dir, "copy-folder")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "original.txt"), []byte("source remains"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	items := []jobItem{{src: source, dst: destination}}
	job, cmd := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("copy job did not start")
	}
	job.StagedSources = stagedSourcesForJob(app, items)
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	if done.Err != nil || len(done.UndoCopies) != 1 || len(done.UndoCopySources) != 1 || done.UndoCopies[0].Destination != destination {
		t.Fatalf("copy undo evidence: err=%v copies=%v identities=%d", done.Err, done.UndoCopies, len(done.UndoCopySources))
	}
	if err := os.WriteFile(filepath.Join(destination, "after-copy-edit.txt"), []byte("preserve this edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.state.Favourites = append(app.state.Favourites, destination)
	app.Update(JobWrapperMsg{Msg: done})
	if len(app.undoHistory) != 1 || app.undoHistory[0].Kind != "copy" {
		t.Fatalf("copy undo history = %+v", app.undoHistory)
	}
	if app.state.Staged[source] {
		t.Fatal("successful copy did not consume staged source")
	}

	cmd = app.undoLastOperation()
	if cmd == nil {
		t.Fatal("copy undo did not start")
	}
	result, ok := cmd().(fileMutationMsg)
	if !ok || result.Err != nil {
		t.Fatalf("copy undo result = %#v", result)
	}
	app.Update(result)
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("copied directory remained after undo: %v", err)
	}
	if !app.state.Staged[source] || indexOfString(app.state.Favourites, destination) >= 0 || len(app.undoHistory) != 0 {
		t.Fatalf("undo did not restore source state: staged=%v favourites=%v history=%d", app.state.Staged, app.state.Favourites, len(app.undoHistory))
	}
	data, err := os.ReadFile(filepath.Join(source, "original.txt"))
	if err != nil || string(data) != "source remains" {
		t.Fatalf("original source changed: data=%q err=%v", data, err)
	}

	trashFiles := filepath.Join(dataHome, "Trash", "files")
	entries, err := os.ReadDir(trashFiles)
	if err != nil || len(entries) != 1 {
		t.Fatalf("copied output was not retained in Trash: entries=%v err=%v", entries, err)
	}
	trashedEdit, err := os.ReadFile(filepath.Join(trashFiles, entries[0].Name(), "after-copy-edit.txt"))
	if err != nil || string(trashedEdit) != "preserve this edit" {
		t.Fatalf("edit was not preserved in Trash: contents=%q err=%v", trashedEdit, err)
	}
}

func TestCopyJobUndoTracksAdditionsInDirectoryMerge(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "source-folder")
	destination := filepath.Join(dir, "existing-folder")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "new.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(source, "new-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "new-dir", "deep.txt"), []byte("deep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(source, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "shared", "added.txt"), []byte("shared addition"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "keep.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(destination, "shared"), 0o711); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "shared", "keep.txt"), []byte("nested keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	destinationInfo, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	sharedInfo, err := os.Stat(filepath.Join(destination, "shared"))
	if err != nil {
		t.Fatal(err)
	}
	job, cmd := startJobWithTargets("copy", []jobItem{{src: source, dst: destination}}, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("directory copy job did not start")
	}
	done := collectJobDone(t, cmd)
	if done.Err != nil || len(done.UndoCopies) != 3 {
		t.Fatalf("merged directory additions lack undo evidence: err=%v undo=%v", done.Err, done.UndoCopies)
	}
	if info, err := os.Stat(destination); err != nil || info.Mode().Perm() != destinationInfo.Mode().Perm() {
		t.Fatalf("merge changed existing destination directory mode: info=%v err=%v", info, err)
	}
	if info, err := os.Stat(filepath.Join(destination, "shared")); err != nil || info.Mode().Perm() != sharedInfo.Mode().Perm() {
		t.Fatalf("merge changed existing child directory mode: info=%v err=%v", info, err)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "keep.txt")); err != nil || string(data) != "keep" {
		t.Fatalf("existing destination content changed: data=%q err=%v", data, err)
	}
	app.state.Jobs = append(app.state.Jobs, job)
	app.Update(JobWrapperMsg{Msg: done})
	if len(app.undoHistory) != 1 || len(app.undoHistory[0].Moves) != 3 {
		t.Fatalf("merge undo history = %+v", app.undoHistory)
	}
	result := app.undoLastOperation()().(fileMutationMsg)
	if result.Err != nil {
		t.Fatalf("undo additive merge: %v", result.Err)
	}
	app.Update(result)
	if _, err := os.Lstat(filepath.Join(destination, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("new merged file remained after undo: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(destination, "new-dir")); !os.IsNotExist(err) {
		t.Fatalf("new merged directory remained after undo: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(destination, "shared", "added.txt")); !os.IsNotExist(err) {
		t.Fatalf("merged child addition remained after undo: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "keep.txt")); err != nil || string(data) != "keep" {
		t.Fatalf("undo changed pre-existing merge content: data=%q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "shared", "keep.txt")); err != nil || string(data) != "nested keep" {
		t.Fatalf("undo changed pre-existing nested content: data=%q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", "new.txt")); err != nil || string(data) != "new" {
		t.Fatalf("merged file addition was not recoverable in Trash: data=%q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", "new-dir", "deep.txt")); err != nil || string(data) != "deep" {
		t.Fatalf("merged directory addition was not recoverable in Trash: data=%q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", "added.txt")); err != nil || string(data) != "shared addition" {
		t.Fatalf("merged child addition was not recoverable in Trash: data=%q err=%v", data, err)
	}
	if info, err := os.Stat(destination); err != nil || info.Mode().Perm() != destinationInfo.Mode().Perm() {
		t.Fatalf("undo changed existing destination directory mode: info=%v err=%v", info, err)
	}
	if info, err := os.Stat(filepath.Join(destination, "shared")); err != nil || info.Mode().Perm() != sharedInfo.Mode().Perm() {
		t.Fatalf("undo changed existing child directory mode: info=%v err=%v", info, err)
	}
}

func TestCopyJobUndoRestoresOverwrittenMergeChildren(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "incoming")
	destination := filepath.Join(dir, "existing")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "replace.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "added.txt"), []byte("added"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "replace.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	job, cmd := startJobWithTargets("copy", []jobItem{{src: source, dst: destination}}, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("overwriting directory merge did not start")
	}
	done := collectJobDone(t, cmd)
	if done.Err != nil || len(done.UndoCopies) != 2 || len(done.UndoCopyBackups) != 2 {
		t.Fatalf("merge undo evidence: err=%v undo=%v backups=%v", done.Err, done.UndoCopies, done.UndoCopyBackups)
	}
	var backedUp int
	for _, entry := range done.UndoCopyBackups {
		if entry != nil {
			backedUp++
			if contents, err := os.ReadFile(entry.TrashedPath); err != nil || string(contents) != "old" {
				t.Fatalf("old merge child not preserved: contents=%q err=%v", contents, err)
			}
		}
	}
	if backedUp != 1 {
		t.Fatalf("merge had %d child backups, want 1", backedUp)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "replace.txt")); err != nil || string(data) != "new" {
		t.Fatalf("merge did not apply overwrite: data=%q err=%v", data, err)
	}
	app.state.Jobs = append(app.state.Jobs, job)
	app.Update(JobWrapperMsg{Msg: done})
	if len(app.undoHistory) != 2 {
		t.Fatalf("merge undo history contains %d entries, want additive group plus child replacement", len(app.undoHistory))
	}
	firstUndo := app.undoLastOperation()().(fileMutationMsg)
	if firstUndo.Err != nil {
		t.Fatalf("undo added merge child: %v", firstUndo.Err)
	}
	app.Update(firstUndo)
	if _, err := os.Lstat(filepath.Join(destination, "added.txt")); !os.IsNotExist(err) {
		t.Fatalf("added child remained after first undo: %v", err)
	}
	if contents, err := os.ReadFile(filepath.Join(destination, "replace.txt")); err != nil || string(contents) != "new" {
		t.Fatalf("first undo changed replaced child: contents=%q err=%v", contents, err)
	}
	secondUndo := app.undoLastOperation()().(fileMutationMsg)
	if secondUndo.Err != nil {
		t.Fatalf("undo replaced merge child: %v", secondUndo.Err)
	}
	app.Update(secondUndo)
	if contents, err := os.ReadFile(filepath.Join(destination, "replace.txt")); err != nil || string(contents) != "old" {
		t.Fatalf("second undo did not restore replaced child: contents=%q err=%v", contents, err)
	}
	trashEntries, err := os.ReadDir(filepath.Join(dataHome, "Trash", "files"))
	if err != nil {
		t.Fatal(err)
	}
	foundReplacement := false
	for _, entry := range trashEntries {
		contents, readErr := os.ReadFile(filepath.Join(dataHome, "Trash", "files", entry.Name()))
		if readErr == nil && string(contents) == "new" {
			foundReplacement = true
			break
		}
	}
	if !foundReplacement {
		t.Fatal("replacement child was not kept in Trash")
	}
}

func TestDirectoryMergeRollbackRestoresOverwrittenChildren(t *testing.T) {
	setOperationHistoryTrashHome(t)
	destination := t.TempDir()
	replaced := filepath.Join(destination, "replace.txt")
	added := filepath.Join(destination, "added.txt")
	if err := os.WriteFile(replaced, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup, err := fs.TrashWithResult(replaced)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replaced, []byte("partial replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(added, []byte("partial addition"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rollbackDirectoryMerge([]string{added, replaced}, []*fs.TrashEntry{&backup}, true); err != nil {
		t.Fatalf("rollback partial merge: %v", err)
	}
	if contents, err := os.ReadFile(replaced); err != nil || string(contents) != "old" {
		t.Fatalf("rollback did not restore replaced child: contents=%q err=%v", contents, err)
	}
	if _, err := os.Lstat(added); !os.IsNotExist(err) {
		t.Fatalf("rollback left partial addition in place: %v", err)
	}
}

func TestOverwritingCopyCanBeUndoneAndRestoresPreviousDestination(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "incoming.txt")
	destination := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	app.state.Staged[destination] = true
	app.state.Favourites = []string{destination}
	items := []jobItem{{src: source, dst: destination}}
	job, cmd := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("overwrite copy job did not start")
	}
	job.StagedSources = stagedSourcesForJob(app, items)
	captureJobPathState(job, app)
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	if done.Err != nil || len(done.UndoCopies) != 1 || len(done.UndoCopyBackups) != 1 || done.UndoCopyBackups[0] == nil {
		t.Fatalf("overwrite copy evidence: err=%v copies=%v backups=%v", done.Err, done.UndoCopies, done.UndoCopyBackups)
	}
	if contents, err := os.ReadFile(done.UndoCopyBackups[0].TrashedPath); err != nil || string(contents) != "existing" {
		t.Fatalf("previous destination was not preserved: contents=%q err=%v", contents, err)
	}
	app.Update(JobWrapperMsg{Msg: done})
	if len(app.undoHistory) != 1 || app.undoHistory[0].Kind != "overwrite-copy" {
		t.Fatalf("overwrite copy history = %+v", app.undoHistory)
	}
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "incoming" {
		t.Fatalf("copy destination = %q, err=%v", contents, err)
	}

	model, undo := app.runCommand(":undo")
	app = model.(*App)
	if undo == nil {
		t.Fatal("overwrite copy undo did not start")
	}
	result, ok := undo().(fileMutationMsg)
	if !ok || result.Err != nil {
		t.Fatalf("overwrite copy undo = %#v", result)
	}
	app.Update(result)
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "existing" {
		t.Fatalf("previous destination was not restored: contents=%q err=%v", contents, err)
	}
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "incoming" {
		t.Fatalf("source changed during copy undo: contents=%q err=%v", contents, err)
	}
	if !app.state.Staged[source] || !app.state.Staged[destination] || !slices.Contains(app.state.Favourites, destination) {
		t.Fatalf("undo did not restore original path state: staged=%v favourites=%v", app.state.Staged, app.state.Favourites)
	}
	trashEntries, err := os.ReadDir(filepath.Join(dataHome, "Trash", "files"))
	if err != nil || len(trashEntries) != 1 {
		t.Fatalf("replacement copy was not retained in Trash: entries=%v err=%v", trashEntries, err)
	}
	if contents, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", trashEntries[0].Name())); err != nil || string(contents) != "incoming" {
		t.Fatalf("replacement copy was not recoverable: contents=%q err=%v", contents, err)
	}
}

func TestOverwritingCopyUndoRefusesLaterDestinationReplacement(t *testing.T) {
	setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "incoming.txt")
	destination := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	items := []jobItem{{src: source, dst: destination}}
	job, cmd := startJobWithTargets("copy", items, defaultFileOpOptions())
	if job == nil || cmd == nil {
		t.Fatal("overwrite copy job did not start")
	}
	app.state.Jobs = append(app.state.Jobs, job)
	done := collectJobDone(t, cmd)
	if done.Err != nil {
		t.Fatal(done.Err)
	}
	app.Update(JobWrapperMsg{Msg: done})
	if err := os.Remove(destination); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("later occupant"), 0o600); err != nil {
		t.Fatal(err)
	}
	undo := app.undoLastOperation()
	if undo == nil {
		t.Fatal("overwrite copy undo did not start")
	}
	result, ok := undo().(fileMutationMsg)
	if !ok || result.Err == nil {
		t.Fatalf("undo should reject a replacement destination: %#v", result)
	}
	if contents, err := os.ReadFile(destination); err != nil || string(contents) != "later occupant" {
		t.Fatalf("undo changed the later destination: contents=%q err=%v", contents, err)
	}
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "incoming" {
		t.Fatalf("undo changed the source: contents=%q err=%v", contents, err)
	}
	if len(app.undoHistory) != 1 {
		t.Fatalf("failed undo discarded history: %d entries", len(app.undoHistory))
	}
}

func TestRenameUndoRefusesReplacementAndKeepsHistory(t *testing.T) {
	app, dir := createTestApp(t)
	alpha := filepath.Join(dir, "alpha.txt")
	beta := filepath.Join(dir, "renamed.txt")
	if err := os.WriteFile(alpha, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	runMutationForTest(t, app, ":rename alpha.txt renamed.txt")
	if err := os.Remove(beta); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beta, []byte("replacement"), 0o644); err != nil {
		t.Fatal(err)
	}

	model, cmd := app.runCommand(":undo")
	app = model.(*App)
	if cmd == nil {
		t.Fatal("undo returned no operation")
	}
	msg, ok := cmd().(fileMutationMsg)
	if !ok || msg.Err == nil {
		t.Fatalf("undo accepted a replacement at the renamed path: %#v", msg)
	}
	app.Update(msg)
	if len(app.undoHistory) != 1 {
		t.Fatalf("failed undo discarded history: %d entries", len(app.undoHistory))
	}
	if got, err := os.ReadFile(beta); err != nil || string(got) != "replacement" {
		t.Fatalf("replacement file changed: %q, %v", got, err)
	}
	if _, err := os.Stat(alpha); !os.IsNotExist(err) {
		t.Fatalf("failed undo created original path: %v", err)
	}
}

func TestUndoRequiresNoDestinationCollision(t *testing.T) {
	app, dir := createTestApp(t)
	alpha := filepath.Join(dir, "alpha.txt")
	if err := os.WriteFile(alpha, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	runMutationForTest(t, app, ":rename alpha.txt renamed.txt")
	if err := os.WriteFile(alpha, []byte("late arrival"), 0o644); err != nil {
		t.Fatal(err)
	}

	model, cmd := app.runCommand(":undo")
	app = model.(*App)
	if cmd == nil {
		t.Fatal("undo returned no operation")
	}
	msg := cmd().(fileMutationMsg)
	if msg.Err == nil {
		t.Fatal("undo overwrote a late-arriving destination")
	}
	app.Update(msg)
	if got, err := os.ReadFile(alpha); err != nil || string(got) != "late arrival" {
		t.Fatalf("late arrival changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "renamed.txt")); err != nil || string(got) != "original" {
		t.Fatalf("renamed source changed: %q, %v", got, err)
	}
}

func TestUndoPreservesBatchRenameCycles(t *testing.T) {
	app, dir := createTestApp(t)
	left := filepath.Join(dir, "left.txt")
	right := filepath.Join(dir, "right.txt")
	if err := os.WriteFile(left, []byte("left"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(right, []byte("right"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := []fs.RenamePlan{{Source: left, Destination: right}, {Source: right, Destination: left}}
	moves := []MovedPath{{Source: left, Destination: right}, {Source: right, Destination: left}}
	cmd := app.startFileMutationWithDetails("Renamed staged files", "Renaming…", "", "", nil, moves, func() error {
		return fs.ApplyBatchRename(plan)
	})
	mutation, ok := cmd().(fileMutationMsg)
	if !ok || mutation.Err != nil {
		t.Fatalf("cycle rename returned %#v", mutation)
	}
	app.Update(mutation)
	undoModel, undoCmd := app.runCommand(":undo")
	app = undoModel.(*App)
	if undoCmd == nil {
		t.Fatal("cycle undo returned no operation")
	}
	undo := undoCmd().(fileMutationMsg)
	if undo.Err != nil {
		t.Fatalf("cycle undo failed: %v", undo.Err)
	}
	app.Update(undo)
	for path, want := range map[string]string{left: "left", right: "right"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("cycle undo at %s = %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestUndoWithoutRenameHistoryIsClearNoOp(t *testing.T) {
	app, _ := createTestApp(t)
	model, cmd := app.runCommand(":undo")
	app = model.(*App)
	if cmd != nil || app.state.Message != "Nothing to undo" || app.state.Mode != models.ModeNormal {
		t.Fatalf("empty undo was not a clear no-op: cmd=%v message=%q mode=%v", cmd, app.state.Message, app.state.Mode)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	if app.state.Mode != models.ModeCommand {
		t.Fatal("empty undo left the UI in an unexpected mode")
	}
}

func TestUndoKeyReversesMostRecentRename(t *testing.T) {
	app, dir := createTestApp(t)
	runMutationForTest(t, app, ":rename alpha.txt recent.txt")
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if cmd == nil {
		t.Fatal("u did not start undo")
	}
	msg, ok := cmd().(fileMutationMsg)
	if !ok || msg.Err != nil {
		t.Fatalf("u undo returned %#v", msg)
	}
	app.Update(msg)
	if _, err := os.Stat(filepath.Join(dir, "alpha.txt")); err != nil {
		t.Fatalf("u did not restore original filename: %v", err)
	}
}

func setOperationHistoryTrashHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dataHome := filepath.Join(home, "data")
	t.Setenv("XDG_DATA_HOME", dataHome)
	return dataHome
}

func confirmTrashCommand(t *testing.T, app *App, command string) fileMutationMsg {
	t.Helper()
	model, cmd := app.runCommand(command)
	app = model.(*App)
	if cmd != nil || app.state.ConfirmDestructor == nil {
		t.Fatalf("%s did not request confirmation", command)
	}
	if err := app.state.ConfirmDestructor(); err != nil {
		t.Fatalf("accept %s: %v", command, err)
	}
	if app.confirmCmd == nil {
		t.Fatalf("%s did not prepare Trash operation", command)
	}
	result := app.confirmCmd()
	msg, ok := result.(fileMutationMsg)
	if !ok || msg.Err != nil {
		t.Fatalf("%s returned %#v", command, result)
	}
	app.clearConfirmation()
	app.Update(msg)
	return msg
}

func TestTrashUndoRestoresFileStageAndFavourite(t *testing.T) {
	dataHome := setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	original := filepath.Join(dir, "alpha.txt")
	app.state.Staged[original] = true
	app.state.Favourites = []string{original}

	confirmTrashCommand(t, app, ":del alpha.txt")
	if _, err := os.Lstat(original); !os.IsNotExist(err) {
		t.Fatalf("trash did not remove original path: %v", err)
	}
	if app.state.Staged[original] || len(app.state.Favourites) != 0 || len(app.undoHistory) != 1 {
		t.Fatalf("trash did not update state/history: staged=%v favourites=%v history=%d", app.state.Staged, app.state.Favourites, len(app.undoHistory))
	}

	model, cmd := app.runCommand(":undo")
	app = model.(*App)
	if cmd == nil {
		t.Fatal("undo trash returned no operation")
	}
	msg, ok := cmd().(fileMutationMsg)
	if !ok || msg.Err != nil {
		t.Fatalf("undo trash returned %#v", msg)
	}
	app.Update(msg)
	if got, err := os.ReadFile(original); err != nil || string(got) != "alpha content" {
		t.Fatalf("undo trash restored %q, %v", got, err)
	}
	if !app.state.Staged[original] || len(app.state.Favourites) != 1 || app.state.Favourites[0] != original {
		t.Fatalf("undo did not restore stage/favourite state: staged=%v favourites=%v", app.state.Staged, app.state.Favourites)
	}
	if len(app.undoHistory) != 0 {
		t.Fatalf("undo history still has %d entries", len(app.undoHistory))
	}
	trashFiles := filepath.Join(dataHome, "Trash", "files")
	if entries, err := os.ReadDir(trashFiles); err != nil || len(entries) != 0 {
		t.Fatalf("Trash entry remains after undo: entries=%v err=%v", entries, err)
	}
}

func TestManualTrashRestoreInvalidatesUndoEntry(t *testing.T) {
	setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	original := filepath.Join(dir, "alpha.txt")
	confirmTrashCommand(t, app, ":del alpha.txt")
	entry := app.undoHistory[len(app.undoHistory)-1].TrashEntry
	if entry == nil {
		t.Fatal("Trash operation did not retain its entry")
	}
	model, cmd := app.runCommand(":restore " + strconv.Quote(entry.TrashedPath))
	app = model.(*App)
	if cmd == nil {
		t.Fatal(":restore returned no operation")
	}
	msg, ok := cmd().(fileMutationMsg)
	if !ok || msg.Err != nil {
		t.Fatalf(":restore returned %#v", msg)
	}
	app.Update(msg)
	if len(app.undoHistory) != 0 {
		t.Fatalf(":restore left a stale undo entry: %d", len(app.undoHistory))
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatalf(":restore did not return file to original path: %v", err)
	}
}

func TestTrashUndoRefusesLateOriginalPath(t *testing.T) {
	setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	original := filepath.Join(dir, "alpha.txt")
	confirmTrashCommand(t, app, ":del alpha.txt")
	if err := os.WriteFile(original, []byte("late arrival"), 0o644); err != nil {
		t.Fatal(err)
	}
	trashed := app.undoHistory[len(app.undoHistory)-1].TrashEntry.TrashedPath

	model, cmd := app.runCommand(":undo")
	app = model.(*App)
	if cmd == nil {
		t.Fatal("undo Trash returned no operation")
	}
	msg := cmd().(fileMutationMsg)
	if msg.Err == nil {
		t.Fatal("undo overwrote an item that arrived at the original path")
	}
	app.Update(msg)
	if len(app.undoHistory) != 1 {
		t.Fatalf("failed undo discarded history: %d", len(app.undoHistory))
	}
	if got, err := os.ReadFile(original); err != nil || string(got) != "late arrival" {
		t.Fatalf("late arrival changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(trashed); err != nil || string(got) != "alpha content" {
		t.Fatalf("trashed original changed: %q, %v", got, err)
	}
}

func TestPartialTrashBatchKeepsSuccessfulItemsUndoable(t *testing.T) {
	setOperationHistoryTrashHome(t)
	app, dir := createTestApp(t)
	original := filepath.Join(dir, "alpha.txt")
	missing := filepath.Join(dir, "missing.txt")
	app.state.Staged[original] = true
	app.state.Favourites = []string{original}
	cmd := app.startTrashMutation("Moved selection to trash", "Moving selection…", []string{original, missing})
	msg := cmd().(fileMutationMsg)
	if msg.Err == nil || !msg.PartialSuccess || len(msg.UndoRecords) != 1 {
		t.Fatalf("partial Trash result = %#v", msg)
	}
	app.Update(msg)
	if app.state.Staged[original] || len(app.state.Favourites) != 0 || len(app.undoHistory) != 1 {
		t.Fatalf("partial Trash state not recorded: staged=%v favourites=%v history=%d", app.state.Staged, app.state.Favourites, len(app.undoHistory))
	}

	model, undoCmd := app.runCommand(":undo")
	app = model.(*App)
	if undoCmd == nil {
		t.Fatal("partial Trash item was not undoable")
	}
	undo := undoCmd().(fileMutationMsg)
	if undo.Err != nil {
		t.Fatalf("undo partial Trash item: %v", undo.Err)
	}
	app.Update(undo)
	if _, err := os.Stat(original); err != nil || !app.state.Staged[original] || len(app.state.Favourites) != 1 || app.state.Favourites[0] != original {
		t.Fatalf("partial Trash undo did not restore original state: err=%v staged=%v favourites=%v", err, app.state.Staged, app.state.Favourites)
	}
}

func TestOversizedRenameDoesNotRetainUndoMetadata(t *testing.T) {
	app, _ := createTestApp(t)
	moves := make([]MovedPath, maxUndoBatchPaths+1)
	for i := range moves {
		name := strconv.Itoa(i)
		moves[i] = MovedPath{Source: filepath.Join("source", name), Destination: filepath.Join("target", name)}
	}
	cmd := app.startFileMutationWithDetails("Renamed staged files", "Renaming…", "", "", nil, moves, func() error { return nil })
	msg, ok := cmd().(fileMutationMsg)
	if !ok || len(msg.UndoRecords) != 0 || !strings.Contains(msg.UndoRecordWarning, "more than 10000 entries") {
		t.Fatalf("oversized rename undo state = %#v", msg)
	}
	app.Update(msg)
	if len(app.undoHistory) != 0 || !strings.Contains(app.state.Message, "undo unavailable") {
		t.Fatalf("oversized rename retained undo metadata: history=%d message=%q", len(app.undoHistory), app.state.Message)
	}
}
