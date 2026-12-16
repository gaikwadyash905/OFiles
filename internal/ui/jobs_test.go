package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestConcurrentCheckpointUpdatesMergeRecords(t *testing.T) {
	testUserCacheDir(t)
	signature := fmt.Sprintf("test-%d", time.Now().UnixNano())
	path := jobCheckpointPath(signature)
	t.Cleanup(func() { _ = os.Remove(path) })

	first := completedJobItem{Destination: "/tmp/one", Size: 1}
	second := completedJobItem{Destination: "/tmp/two", Size: 2}
	persistErrors := make(chan error, 2)
	go func() {
		persistErrors <- persistCheckpoint(signature, jobCheckpoint{Completed: map[string]completedJobItem{"one": first}})
	}()
	go func() {
		persistErrors <- persistCheckpoint(signature, jobCheckpoint{Completed: map[string]completedJobItem{"two": second}})
	}()
	for range 2 {
		if err := <-persistErrors; err != nil {
			t.Fatal(err)
		}
	}
	checkpoint, err := loadJobCheckpoint(signature)
	if err != nil || len(checkpoint.Completed) != 2 || checkpoint.Completed["one"] != first || checkpoint.Completed["two"] != second {
		t.Fatalf("merged checkpoint = %+v, %v", checkpoint, err)
	}
}

func TestCheckpointLeaseHelperProcess(t *testing.T) {
	if os.Getenv("OFILES_CHECKPOINT_LOCK_HELPER") != "1" {
		return
	}
	lease, err := acquireCheckpointLease(context.Background(), os.Getenv("OFILES_CHECKPOINT_LOCK_SIGNATURE"))
	if err != nil {
		t.Fatal(err)
	}
	logFile, err := os.OpenFile(os.Getenv("OFILES_CHECKPOINT_LOCK_LOG"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(logFile, "start"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if _, err := fmt.Fprintln(logFile, "end"); err != nil {
		t.Fatal(err)
	}
	if err := logFile.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lease(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointLeaseSerializesProcesses(t *testing.T) {
	testUserCacheDir(t)
	logPath := filepath.Join(t.TempDir(), "lease-events")
	checkpointLock := jobCheckpointPath("shared-process-test") + ".lock"
	t.Cleanup(func() { _ = os.Remove(checkpointLock) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	commands := make([]*exec.Cmd, 2)
	for i := range commands {
		commands[i] = exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCheckpointLeaseHelperProcess$")
		commands[i].Env = append(os.Environ(),
			"OFILES_CHECKPOINT_LOCK_HELPER=1",
			"OFILES_CHECKPOINT_LOCK_SIGNATURE=shared-process-test",
			"OFILES_CHECKPOINT_LOCK_LOG="+logPath,
		)
		if err := commands[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for _, command := range commands {
		if err := command.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	events, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Fields(string(events)), []string{"start", "end", "start", "end"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("checkpoint lease events = %v, want serialized %v", got, want)
	}
}

func TestBackgroundJobOwnsNoUIState(t *testing.T) {
	testUserCacheDir(t)
	dir := t.TempDir()
	items := make([]jobItem, 80)
	for i := range items {
		source := filepath.Join(dir, time.Unix(int64(i), 0).Format("150405"))
		if err := os.WriteFile(source, []byte("contents"), 0644); err != nil {
			t.Fatal(err)
		}
		items[i] = jobItem{src: source, dst: source + ".copy"}
	}
	opts := defaultFileOpOptions()
	opts.Resume = true
	// Resume must count a previously completed item exactly once.
	if err := os.WriteFile(items[0].dst, []byte("contents"), 0644); err != nil {
		t.Fatal(err)
	}
	evidence, err := completedItemEvidence(context.Background(), items[0], fs.OperationOutcome{ResolvedDestination: items[0].dst}, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := persistCheckpoint(jobSignature("copy", items, opts), jobCheckpoint{Completed: map[string]completedJobItem{jobKey(items[0]): evidence}}); err != nil {
		t.Fatal(err)
	}
	job, cmd := startJobWithTargets("copy", items, opts)
	deadline := time.Now().Add(10 * time.Second)
	var done JobDoneMsg
	lastCompleted := 0
	for {
		if time.Now().After(deadline) {
			t.Fatal("job timed out")
		}
		// The model belongs to the UI; race tests catch worker writes to it.
		if job.Completed != 0 || job.Status != models.JobStatusRunning || job.BytesProcessed != 0 {
			t.Fatal("worker mutated UI model")
		}
		var msg tea.Msg = cmd()
		switch m := msg.(type) {
		case JobCheckMsg:
			cmd = waitForJob(m.Sub)
		case JobWrapperMsg:
			if progress, ok := m.Msg.(JobProgressMsg); ok {
				if progress.Completed < lastCompleted {
					t.Fatalf("progress regressed: %d to %d", lastCompleted, progress.Completed)
				}
				lastCompleted = progress.Completed
			}
			if d, ok := m.Msg.(JobDoneMsg); ok {
				done = d
				goto finished
			}
			if m.Msg == nil {
				t.Fatal("channel closed without completion")
			}
			cmd = waitForJob(m.Sub)
		default:
			t.Fatalf("unexpected message %T", msg)
		}
	}
finished:
	if done.Err != nil {
		t.Fatal(done.Err)
	}
	if done.Progress.Completed != len(items) || done.Progress.BytesProcessed != int64(len(items)*8) {
		t.Fatalf("incorrect final progress: %+v", done.Progress)
	}
	if _, err := os.Stat(jobCheckpointPath(jobSignature("copy", items, opts))); !os.IsNotExist(err) {
		t.Fatalf("completed checkpoint retained: %v", err)
	}
	for _, item := range items {
		got, err := os.ReadFile(item.dst)
		if err != nil || string(got) != "contents" {
			t.Fatalf("copy %s: %q, %v", item.dst, got, err)
		}
	}
}

func TestPersistCheckpointReportsFailuresAndUsesPrivatePermissions(t *testing.T) {
	cacheRoot := testUserCacheDir(t)
	blocker := filepath.Join(cacheRoot, "ofiles")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := persistCheckpoint("blocked", jobCheckpoint{Completed: map[string]completedJobItem{}}); err == nil {
		t.Fatal("persistCheckpoint hid a directory creation failure")
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := persistCheckpoint("private", jobCheckpoint{Completed: map[string]completedJobItem{}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(jobCheckpointPath("private"))
	if err != nil {
		t.Fatal(err)
	}
	wantMode := os.FileMode(0o600)
	if runtime.GOOS == "windows" {
		wantMode = 0o666
	}
	if info.Mode().Perm() != wantMode {
		t.Fatalf("checkpoint permissions = %o, want %o", info.Mode().Perm(), wantMode)
	}
}

func TestLoadJobCheckpointDistinguishesMissingAndMalformedFiles(t *testing.T) {
	testUserCacheDir(t)
	missing, err := loadJobCheckpoint("missing")
	if err != nil || len(missing.Completed) != 0 {
		t.Fatalf("missing checkpoint = %+v, %v", missing, err)
	}
	path := jobCheckpointPath("malformed")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkpoint, err := loadJobCheckpoint("malformed")
	if err == nil || len(checkpoint.Completed) != 0 {
		t.Fatalf("malformed checkpoint = %+v, %v", checkpoint, err)
	}
}

func TestMalformedCheckpointWarningAppearsOnJobCompletion(t *testing.T) {
	testUserCacheDir(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	destination := filepath.Join(dir, "destination")
	if err := os.WriteFile(source, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := defaultFileOpOptions()
	opts.Resume = true
	items := []jobItem{{src: source, dst: destination}}
	checkpointPath := jobCheckpointPath(jobSignature("copy", items, opts))
	if err := os.MkdirAll(filepath.Dir(checkpointPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(checkpointPath, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	job, cmd := startJobWithTargets("copy", items, opts)
	done := collectJobDone(t, cmd)
	if done.Err != nil {
		t.Fatal(done.Err)
	}
	if len(done.Warnings) == 0 || !strings.Contains(done.Warnings[0], "could not be loaded") {
		t.Fatalf("missing malformed-checkpoint warning: %+v", done.Warnings)
	}
	if job.Status != models.JobStatusRunning {
		t.Fatalf("worker mutated UI-owned job state: %v", job.Status)
	}
	if got, err := os.ReadFile(destination); err != nil || string(got) != "source" {
		t.Fatalf("job did not safely redo item: %q, %v", got, err)
	}
}

func TestResumeRechecksCopyContentsAndMovedDestinations(t *testing.T) {
	dir := t.TempDir()
	item := jobItem{src: filepath.Join(dir, "source"), dst: filepath.Join(dir, "destination")}
	if err := os.WriteFile(item.src, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item.dst, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	evidence, err := completedItemEvidence(context.Background(), item, fs.OperationOutcome{ResolvedDestination: item.dst}, 8)
	if err != nil {
		t.Fatal(err)
	}
	if !completedItemStillValid(context.Background(), "copy", item, evidence) {
		t.Fatal("valid copy rejected")
	}
	if err := os.WriteFile(item.dst, []byte("tampered"), 0644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(0, evidence.ModTimeNS)
	if err := os.Chtimes(item.dst, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if completedItemStillValid(context.Background(), "copy", item, evidence) {
		t.Fatal("tampered copy skipped")
	}
	if err := os.Remove(item.dst); err != nil {
		t.Fatal(err)
	}
	if completedItemStillValid(context.Background(), "copy", item, evidence) {
		t.Fatal("missing destination skipped")
	}
	if err := os.Rename(item.src, item.dst); err != nil {
		t.Fatal(err)
	}
	moved, err := completedItemEvidence(context.Background(), item, fs.OperationOutcome{ResolvedDestination: item.dst}, 8)
	if err != nil {
		t.Fatal(err)
	}
	if !completedItemStillValid(context.Background(), "move", item, moved) {
		t.Fatal("completed move rejected")
	}
	if err := os.WriteFile(item.src, []byte("recreated"), 0644); err != nil {
		t.Fatal(err)
	}
	if completedItemStillValid(context.Background(), "move", item, moved) {
		t.Fatal("recreated source skipped")
	}
}
