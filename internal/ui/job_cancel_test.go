package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestCancelRunningJobReportsPartialProgress(t *testing.T) {
	testUserCacheDir(t)
	dir := t.TempDir()
	items := make([]jobItem, 16)
	for i := range items {
		path := filepath.Join(dir, string(rune('a'+i)))
		if err := os.WriteFile(path, []byte("source"), 0644); err != nil {
			t.Fatal(err)
		}
		items[i] = jobItem{src: path, dst: path + ".copy"}
	}
	opts := defaultFileOpOptions()
	opts.Resume = true
	job, cmd := startJobWithTargets("copy", items, opts)
	job.Cancel()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var msg tea.Msg = cmd()
		switch m := msg.(type) {
		case JobCheckMsg:
			cmd = waitForJob(m.Sub)
		case JobWrapperMsg:
			if done, ok := m.Msg.(JobDoneMsg); ok {
				if job.Done == nil {
					t.Fatal("job does not expose its completion signal")
				}
				<-job.Done
				if !errors.Is(done.Err, context.Canceled) {
					t.Fatalf("completion error = %v", done.Err)
				}
				if done.Progress.Completed >= len(items) {
					t.Fatalf("canceled job completed all items: %+v", done.Progress)
				}
				if len(done.Incomplete) != len(items)-done.Progress.Completed {
					t.Fatalf("canceled job lost unfinished items: %+v", done)
				}
				for _, item := range items {
					if _, err := os.Stat(item.src); err != nil {
						t.Fatalf("source disappeared: %v", err)
					}
				}
				return
			}
			cmd = waitForJob(m.Sub)
		}
	}
	t.Fatal("canceled job did not finish")
}

func TestAppShutdownCancelsAndWaitsForWorkers(t *testing.T) {
	app, _ := createTestApp(t)
	canceled := make(chan struct{})
	done := make(chan struct{})
	app.state.Jobs = []*models.Job{{
		Status: models.JobStatusRunning,
		Cancel: func() { close(canceled) },
		Done:   done,
	}}
	go func() {
		<-canceled
		time.Sleep(20 * time.Millisecond)
		close(done)
	}()
	start := time.Now()
	app.Shutdown()
	if time.Since(start) < 15*time.Millisecond {
		t.Fatal("shutdown returned before the worker finished cleanup")
	}
}

func TestJobCompletionIsDeliveredWhenProgressBufferIsFull(t *testing.T) {
	sub := make(chan tea.Msg, 2)
	sub <- JobProgressMsg{CurrentFile: "stale-1"}
	sub <- JobProgressMsg{CurrentFile: "stale-2"}
	done := make(chan struct{})
	go func() {
		sendJobDone(sub, JobDoneMsg{JobID: "job"})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("job completion blocked behind buffered progress")
	}
	for len(sub) > 0 {
		msg := <-sub
		if completion, ok := msg.(JobDoneMsg); ok && completion.JobID == "job" {
			return
		}
	}
	t.Fatal("job completion was lost while replacing stale progress")
}

func TestJobCompletionShowsCheckpointWarnings(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Jobs = []*models.Job{{ID: "job", Status: models.JobStatusRunning}}
	app.Update(JobWrapperMsg{Msg: JobDoneMsg{
		JobID:    "job",
		Warnings: []string{"Resume checkpoint could not be saved: disk full"},
	}})
	if len(app.state.Jobs[0].Warnings) != 1 || app.state.Jobs[0].Warnings[0] != "Resume checkpoint could not be saved: disk full" {
		t.Fatalf("checkpoint warning was not retained: %+v", app.state.Jobs[0].Warnings)
	}
	if !strings.Contains(app.state.Message, "warning") {
		t.Fatalf("checkpoint warning was not surfaced in the status message: %q", app.state.Message)
	}
}

func TestClearFinishedJobsPreservesActiveAndRetryableJobs(t *testing.T) {
	app, _ := createTestApp(t)
	app.retryJobs = map[string][]jobItem{"failed-retry": {{src: "source", dst: "target"}}}
	app.state.Jobs = []*models.Job{
		{ID: "complete", Status: models.JobStatusCompleted},
		{ID: "running", Status: models.JobStatusRunning},
		{ID: "failed-retry", Status: models.JobStatusFailed, Retryable: 1},
		{ID: "canceled", Status: models.JobStatusCanceled},
	}
	app.state.JobCursor = 3
	app.state.ShowJobQueue = true
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	if len(app.state.Jobs) != 2 || app.state.Jobs[0].ID != "running" || app.state.Jobs[1].ID != "failed-retry" {
		t.Fatalf("remaining jobs = %+v", app.state.Jobs)
	}
	if len(app.retryJobs["failed-retry"]) != 1 || app.state.JobCursor != 1 || app.state.Message != "Cleared 2 finished job(s)" {
		t.Fatalf("retry data or cursor changed: retry=%v cursor=%d message=%q", app.retryJobs, app.state.JobCursor, app.state.Message)
	}
}

func TestQuitConfirmsBeforeCancelingActiveJobs(t *testing.T) {
	app, _ := createTestApp(t)
	canceled := false
	app.state.Jobs = []*models.Job{{ID: "copy", Status: models.JobStatusRunning, Cancel: func() { canceled = true }}}
	if cmd := app.requestQuit(); cmd != nil || app.state.ConfirmAction == "" || canceled {
		t.Fatal("quit skipped the active-job confirmation")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if canceled || app.state.ConfirmAction != "" {
		t.Fatal("declining quit canceled the job")
	}
	app.requestQuit()
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if !canceled || cmd == nil {
		t.Fatal("confirming quit did not cancel the job and queue quit")
	}
	result := cmd()
	_, quitQueued := result.(tea.QuitMsg)
	if batch, ok := result.(tea.BatchMsg); ok {
		for _, command := range batch {
			if _, ok := command().(tea.QuitMsg); ok {
				quitQueued = true
			}
		}
	}
	if !quitQueued {
		t.Fatal("confirmation did not queue application quit")
	}
}

func TestJobQueueCapturesKeysAndCancelsSelection(t *testing.T) {
	app, _ := createTestApp(t)
	called := false
	app.state.Jobs = []*models.Job{{ID: "one", Status: models.JobStatusRunning, Cancel: func() { called = true }}}
	app.state.ShowJobQueue = true
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if !called || app.state.Jobs[0].Status != models.JobStatusCanceling {
		t.Fatal("selected job was not canceled")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if app.state.ShowJobQueue {
		t.Fatal("queue did not close")
	}
}

func TestJobHonorsParentCancellation(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opts := defaultFileOpOptions()
	opts.Context = ctx
	_, cmd := startJobWithTargets("copy", []jobItem{{src: src, dst: dst}}, opts)
	done := collectJobDone(t, cmd)
	if !errors.Is(done.Err, context.Canceled) || done.Progress.Completed != 0 || len(done.Incomplete) != 1 {
		t.Fatalf("canceled job: %+v", done)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination created after cancellation: %v", err)
	}
}
