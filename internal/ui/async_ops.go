package ui

import (
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/file_explorer/internal/fs"
)

type GitStatusMsg struct {
	Status map[string]string
	Diff   string // diff for the currently selected file if applicable
}

type ClearPreviewMsg struct{}

func fetchGitStatusCmd(cwd string, selectedFile string, currentStatus map[string]string) tea.Cmd {
	return func() tea.Msg {
		status := fs.GetGitStatus(cwd)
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
			Status: status,
			Diff:   diff,
		}
	}
}

func clearPreviewCmd(kittenPath string) tea.Cmd {
	return func() tea.Msg {
		if kittenPath != "" {
			clearCmd := exec.Command(kittenPath, "icat", "--clear")
			clearCmd.Stdout = os.Stdout
			clearCmd.Run()
		}
		return ClearPreviewMsg{}
	}
}
