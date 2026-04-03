package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/file_explorer/internal/fs"
	"github.com/gaikwadyash905/file_explorer/internal/models"
)

type JobProgressMsg struct {
	JobID     string
	Completed int
}

type JobDoneMsg struct {
	JobID string
	Err   error
}

type JobWrapperMsg struct {
	Msg tea.Msg
	Sub chan tea.Msg
}

func waitForJob(sub chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-sub
		if !ok {
			return JobWrapperMsg{Msg: nil, Sub: sub}
		}
		return JobWrapperMsg{Msg: msg, Sub: sub}
	}
}

func startJob(action string, staged []string, destDir string) (*models.Job, tea.Cmd) {
	jobID := fmt.Sprintf("job-%d", time.Now().UnixNano())
	job := &models.Job{
		ID:     jobID,
		Action: action,
		Total:  len(staged),
		Status: models.JobStatusRunning,
	}

	sub := make(chan tea.Msg)

	go func() {
		count := 0
		var lastErr error
		for _, src := range staged {
			dest := filepath.Join(destDir, filepath.Base(src))
			if src != dest {
				if action == "move" {
					err := fs.Move(src, dest)
					if err != nil {
						lastErr = err
					}
				} else {
					info, statErr := os.Stat(src)
					if statErr == nil && info.IsDir() {
						err := fs.CopyDir(src, dest)
						if err != nil {
							lastErr = err
						}
					} else {
						err := fs.Copy(src, dest)
						if err != nil {
							lastErr = err
						}
					}
				}
			}
			count++
			sub <- JobProgressMsg{JobID: jobID, Completed: count}

			// tiny sleep to let ui breathe if it's very fast, or mostly just IO time
			time.Sleep(10 * time.Millisecond)
		}
		sub <- JobDoneMsg{JobID: jobID, Err: lastErr}
		close(sub)
	}()

	return job, waitForJob(sub)
}
