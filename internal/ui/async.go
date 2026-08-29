package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

// --- Carousel (parent/child pane) async updates ---

type CarouselUpdateMsg struct {
	Token       int64
	ParentFiles []models.FileInfo
	ChildFiles  []models.FileInfo
}

var lastCachedParentDir string
var cachedParentFiles []models.FileInfo

func (a *App) updateCarouselCmd(token int64) tea.Cmd {
	cwd := a.state.Cwd
	var targetChildDir string
	if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
		f := a.state.Files[a.state.Cursor]
		if f.IsDir {
			targetChildDir = filepath.Join(cwd, f.Name)
		}
	}

	return func() tea.Msg {
		var parentFiles []models.FileInfo
		var childFiles []models.FileInfo

		parentDir := filepath.Dir(cwd)
		if parentDir != cwd {
			if lastCachedParentDir != parentDir {
				parentFiles, _ = fs.ListDir(parentDir)
				lastCachedParentDir = parentDir
				cachedParentFiles = parentFiles
			} else {
				parentFiles = cachedParentFiles
			}
		}

		if targetChildDir != "" {
			childFiles, _ = fs.ListDir(targetChildDir)
		}

		return CarouselUpdateMsg{
			Token:       token,
			ParentFiles: parentFiles,
			ChildFiles:  childFiles,
		}
	}
}

// --- Git status async fetch ---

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

// --- Image preview clear ---

type ClearPreviewMsg struct{}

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
