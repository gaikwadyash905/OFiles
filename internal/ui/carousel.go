package ui

import (
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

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

func (a *App) updateCarousel() {
	// deprecated, handled by updateCarouselCmd
}
