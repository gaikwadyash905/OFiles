package ui

import (
	"context"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
)

type GitStatusMsg struct {
	Token     int64
	Status    map[string]string
	Branch    string
	Conflicts []string
	Ignored   []string
	Complete  bool
	Diff      string // diff for the currently selected file if applicable
}

type GitStatusRefreshMsg struct {
	Token int64
}

type ClearPreviewMsg struct{}

func fetchGitStatusCmd(cwd string, selectedFile string, currentStatus map[string]string, token int64) tea.Cmd {
	return func() tea.Msg {
		snapshot := fs.GetGitStatusSnapshot(cwd)
		status := snapshot.Status
		if status == nil {
			status = currentStatus
		}
		diff := ""
		if selectedFile != "" {
			fileStatus := status[selectedFile]
			if fileStatus == "M " || fileStatus == " M" || fileStatus == "MM" {
				diff = fs.GetGitDiff(cwd, selectedFile)
			}
		}
		return GitStatusMsg{
			Token:     token,
			Status:    status,
			Branch:    snapshot.Branch,
			Conflicts: snapshot.Conflicts,
			Ignored:   snapshot.Ignored,
			Complete:  snapshot.Complete,
			Diff:      diff,
		}
	}
}

func clearPreviewCmd(ctx context.Context, kittenPath string, token int64) tea.Cmd {
	return func() tea.Msg {
		if ctx.Err() != nil {
			return ClearPreviewMsg{}
		}
		if kittenPath != "" {
			clearCmd := exec.CommandContext(ctx, kittenPath, "icat", "--clear")
			clearCmd.Stdout = os.Stdout
			_ = clearCmd.Run()
		}
		return ClearPreviewMsg{}
	}
}
