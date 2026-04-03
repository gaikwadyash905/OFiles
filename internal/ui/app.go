package ui

import (
	"sync"

	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/file_explorer/internal/config"
	"github.com/gaikwadyash905/file_explorer/internal/fs"
	"github.com/gaikwadyash905/file_explorer/internal/models"
	"github.com/gaikwadyash905/file_explorer/internal/search"
)

type HistoryItem struct {
	Cwd    string
	Cursor int
}

type PasteDoneMsg struct {
	Err    error
	Action string
	Count  int
}

type PreviewErrorMsg struct {
	Err error
}

type PreviewDiffMsg struct {
	Diff string
}

type debouncePreviewMsg struct {
	id int
}

func (a *App) triggerDebouncedPreview() tea.Cmd {
	a.previewId++
	currentId := a.previewId
	return tea.Tick(time.Millisecond*150, func(_ time.Time) tea.Msg {
		return debouncePreviewMsg{id: currentId}
	})
}

type App struct {
	state      models.UIState
	history    []HistoryItem
	keys       KeyMap
	previewId  int
	wasImage   bool
	configPath string
}

func NewApp(startDir string) (*tea.Program, error) {
	// Initialize icons
	cwd, _ := os.Getwd()
	assetsPath := filepath.Join(cwd, "assets", "icons")
	InitIcons(assetsPath)

	files, err := fs.ListDir(startDir)
	if err != nil {
		return nil, err
	}

	configPath, err := config.DefaultPath()
	if err != nil {
		configPath = "config/default.json"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		// Fallback if config fails
		cfg = &config.Config{
			ShowPreviewText: true,
		}
	}

	m := &App{
		state: models.UIState{
			Cwd:             startDir,
			AllFiles:        files,
			Files:           files,
			Cursor:          0,
			Mode:            models.ModeNormal,
			Staged:          make(map[string]bool),
			ShowPreviewText: cfg.ShowPreviewText,
			IsGitRepo:       isGitRepo(startDir),
			GitStatus:       fs.GetGitStatus(startDir),
			Favourites:      cfg.Favourites,
		},
		history:    make([]HistoryItem, 0),
		keys:       DefaultKeyMap(),
		configPath: configPath,
	}
	// // m.updateCarousel() removed, done via Init removed, done via Init
	return tea.NewProgram(m), nil
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(a.updateCarouselCmd(), a.triggerDebouncedPreview())
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle error messages
	if err, ok := msg.(error); ok {
		a.state.Message = "Error: " + err.Error()
		return a, nil
	}

	// Handle file list updates
	if files, ok := msg.([]models.FileInfo); ok {
		a.state.AllFiles = files
		// Re-apply search if it exists
		a.applySearch()
		if a.state.PendingSelect != "" {
			target := a.state.PendingSelect
			a.state.PendingSelect = ""
			for i, f := range a.state.Files {
				if f.Name == target {
					a.state.Cursor = i
					break
				}
			}
		}

		a.state.Message = "Directory loaded" // Optional feedback
		// Adjust cursor if needed
		if a.state.Cursor >= len(a.state.Files) {
			a.state.Cursor = len(a.state.Files) - 1
		}
		if a.state.Cursor < 0 {
			a.state.Cursor = 0
		}

		// Calculate dynamic page size
		pageSize := a.state.Height - 8
		if pageSize < 1 {
			pageSize = 10 // Fallback
		}

		// Adjust offset to keep cursor in view
		if a.state.Cursor < a.state.Offset {
			a.state.Offset = a.state.Cursor
		} else if a.state.Cursor >= a.state.Offset+pageSize {
			a.state.Offset = a.state.Cursor - pageSize + 1
		}
		// Ensure offset is valid
		if len(a.state.Files) > 0 && a.state.Offset > len(a.state.Files)-pageSize {
			a.state.Offset = len(a.state.Files) - pageSize
		}
		if a.state.Offset < 0 {
			a.state.Offset = 0
		}
		return a, a.triggerDebouncedPreview()
	}

	switch msg := msg.(type) {
	case GitStatusMsg:
		a.state.GitStatus = msg.Status
		if msg.Diff != "" {
			a.state.PreviewDiffText = msg.Diff
			a.state.PreviewImageError = ""
		}
		return a, nil
	case ClearPreviewMsg:
		// do nothing, it just ensures the clear command finished
		return a, nil
	case debouncePreviewMsg:
		if msg.id == a.previewId {
			return a, a.updatePreview()
		}
		return a, nil
	case CarouselUpdateMsg:
		a.state.ParentFiles = msg.ParentFiles
		a.state.ChildFiles = msg.ChildFiles
		return a, nil

	case JobWrapperMsg:
		if msg.Msg == nil {
			return a, nil
		}

		switch inner := msg.Msg.(type) {
		case JobProgressMsg:
			for _, j := range a.state.Jobs {
				if j.ID == inner.JobID {
					j.Completed = inner.Completed
				}
			}
			return a, waitForJob(msg.Sub)
		case JobDoneMsg:
			for _, j := range a.state.Jobs {
				if j.ID == inner.JobID {
					j.Status = models.JobStatusCompleted
					if inner.Err != nil {
						j.Status = models.JobStatusFailed
						j.Error = inner.Err.Error()
					}
				}
			}
			return a, a.reloadDir() // Reload explicitly upon a job finish
		}

	case PasteDoneMsg:
		if msg.Err != nil {
			a.state.Message = fmt.Sprintf("Failed %s: %v", msg.Action, msg.Err)
		} else {
			a.state.Message = fmt.Sprintf("Done: %s %d files", msg.Action, msg.Count)
		}
		// Clear staged items after attempt to avoid double paste accidents
		a.state.Staged = make(map[string]bool)
		return a, a.reloadDir()

	case PreviewErrorMsg:
		// Keep preview errors silent to avoid UI noise.
		a.state.PreviewImageError = ""
		return a, nil

	case PreviewDiffMsg:
		a.state.PreviewDiffText = msg.Diff
		a.state.PreviewImageError = ""
		return a, nil

	case tea.WindowSizeMsg:
		a.state.Width = msg.Width
		a.state.Height = msg.Height
		return a, a.triggerDebouncedPreview() // Update preview on resize

	case tea.KeyMsg:
		// Calculate dynamic page size
		pageSize := a.state.Height - 8
		if pageSize < 1 {
			pageSize = 10 // Fallback
		}

		switch a.state.Mode {
		case models.ModeNormal:
			switch {
			case key.Matches(msg, a.keys.Down):
				if a.state.Cursor < len(a.state.Files)-1 {
					a.state.Cursor++
					// Scroll down if cursor moves past the bottom of the page
					if a.state.Cursor >= a.state.Offset+pageSize {
						a.state.Offset = a.state.Cursor - pageSize + 1
					}
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Up):
				if a.state.Cursor > 0 {
					a.state.Cursor--
					// Scroll up if cursor moves past the top of the page
					if a.state.Cursor < a.state.Offset {
						a.state.Offset = a.state.Cursor
					}
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Left):
				if !a.state.ShowPreview {
					return a.goBack()
				}
			case key.Matches(msg, a.keys.Right):
				if !a.state.ShowPreview {
					return a.enterDir()
				}
			case key.Matches(msg, a.keys.Preview):
				a.state.ShowPreview = !a.state.ShowPreview
				return a, a.triggerDebouncedPreview()
			case key.Matches(msg, a.keys.Esc):
				if a.state.ShowPreview {
					a.state.ShowPreview = false
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.CommandMode):
				a.state.Mode = models.ModeCommand
				a.state.Command = ":"
			case key.Matches(msg, a.keys.SearchMode):
				a.state.Mode = models.ModeSearch
				a.state.Search = "/"
			case key.Matches(msg, a.keys.ToggleFavs):
				a.state.Mode = models.ModeFavourites
				a.state.FavCursor = 0
				return a, nil
			case key.Matches(msg, a.keys.Mounts):
				return a, a.openMounts()
			case key.Matches(msg, a.keys.MarkFav):
				if len(a.state.Files) > 0 {
					f := a.state.Files[a.state.Cursor]
					path := filepath.Join(a.state.Cwd, f.Name)
					index := -1
					for i, fav := range a.state.Favourites {
						if fav == path {
							index = i
							break
						}
					}
					if index >= 0 {
						a.state.Favourites = append(a.state.Favourites[:index], a.state.Favourites[index+1:]...)
						a.state.Message = "Removed from favourites"
					} else {
						a.state.Favourites = append(a.state.Favourites, path)
						a.state.Message = "Added to favourites"
					}
					a.saveFavourites()
					return a, nil
				}
			case key.Matches(msg, a.keys.Quit):
				return a, tea.Quit
			case key.Matches(msg, a.keys.Stage):
				if len(a.state.Files) > 0 {
					f := a.state.Files[a.state.Cursor]
					absPath := filepath.Join(a.state.Cwd, f.Name)
					if a.state.Staged[absPath] {
						delete(a.state.Staged, absPath)
					} else {
						a.state.Staged[absPath] = true
					}
					// Move cursor down automatically
					if a.state.Cursor < len(a.state.Files)-1 {
						a.state.Cursor++
						if a.state.Cursor >= a.state.Offset+pageSize {
							a.state.Offset = a.state.Cursor - pageSize + 1
						}
					}
					return a, nil
				}
			case key.Matches(msg, a.keys.JobQueue):
				a.state.ShowJobQueue = !a.state.ShowJobQueue
				return a, nil
			case key.Matches(msg, a.keys.Paste):
				if len(a.state.Staged) > 0 {
					a.state.Mode = models.ModePastePrompt
					return a, nil
				} else {
					a.state.Message = "No files staged"
				}
			}

		case models.ModePastePrompt:
			switch msg.String() {
			case "m", "M":
				return a, a.doPaste("move")
			case "c", "C":
				return a, a.doPaste("copy")
			case "esc", "q":
				a.state.Mode = models.ModeNormal
				a.state.Message = "Paste canceled"
			}

		case models.ModeCommand:
			if a.state.ConfirmAction != "" {
				switch {
				case msg.String() == "y" || msg.String() == "Y":
					err := a.state.ConfirmDestructor()
					if err != nil {
						a.state.Message = "Failed: " + err.Error()
					} else {
						a.state.Message = "Done: " + a.state.ConfirmAction
					}
					a.state.ConfirmAction = ""
					a.state.ConfirmDestructor = nil
					a.state.Mode = models.ModeNormal
					return a, a.reloadDir()
				case msg.String() == "n" || msg.String() == "N" || key.Matches(msg, a.keys.Esc):
					a.state.Message = "Canceled"
					a.state.ConfirmAction = ""
					a.state.ConfirmDestructor = nil
					a.state.Mode = models.ModeNormal
				}
				return a, nil
			}

			switch {
			case key.Matches(msg, a.keys.Up):
				if a.state.HistoryIndex > 0 {
					a.state.HistoryIndex--
					a.state.Command = a.state.CommandHistory[a.state.HistoryIndex]
				}
			case key.Matches(msg, a.keys.Down):
				if a.state.HistoryIndex < len(a.state.CommandHistory)-1 {
					a.state.HistoryIndex++
					a.state.Command = a.state.CommandHistory[a.state.HistoryIndex]
				} else {
					a.state.HistoryIndex = len(a.state.CommandHistory)
					a.state.Command = ":"
				}
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.Command = ""
			case key.Matches(msg, a.keys.Enter):
				cmd := a.state.Command
				if len(a.state.CommandHistory) == 0 || (len(a.state.CommandHistory) > 0 && a.state.CommandHistory[len(a.state.CommandHistory)-1] != cmd) {
					a.state.CommandHistory = append(a.state.CommandHistory, cmd)
				}
				a.state.HistoryIndex = len(a.state.CommandHistory)
				if len(cmd) > 0 && cmd[0] == ':' {
					cmd = cmd[1:]
				}
				a.state.Mode = models.ModeNormal
				a.state.Command = ""
				return a.runCommand(cmd)
			case key.Matches(msg, a.keys.Tab):
				a.autocompleteCommand()
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.Command) > 1 {
					a.state.Command = a.state.Command[:len(a.state.Command)-1]
				} else {
					a.state.Mode = models.ModeNormal
					a.state.Command = ""
				}
			default:
				if len(msg.String()) == 1 {
					a.state.Command += msg.String()
				}
			}

		case models.ModeSearch:
			switch {
			case key.Matches(msg, a.keys.Right):
				if !a.state.ShowPreview {
					a.state.Mode = models.ModeNormal
					return a.enterDir()
				}
			case key.Matches(msg, a.keys.Left):
				if !a.state.ShowPreview {
					a.state.Mode = models.ModeNormal
					return a.goBack()
				}
			case key.Matches(msg, a.keys.Down):
				if a.state.Cursor < len(a.state.Files)-1 {
					a.state.Cursor++
					if a.state.Cursor >= a.state.Offset+pageSize {
						a.state.Offset = a.state.Cursor - pageSize + 1
					}
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Up):
				if a.state.Cursor > 0 {
					a.state.Cursor--
					if a.state.Cursor < a.state.Offset {
						a.state.Offset = a.state.Cursor
					}
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.Search = ""
				a.applySearch()
			case key.Matches(msg, a.keys.Enter):
				a.state.Mode = models.ModeNormal
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.Search) > 1 {
					a.state.Search = a.state.Search[:len(a.state.Search)-1]
				} else {
					a.state.Mode = models.ModeNormal
					a.state.Search = ""
				}
				a.applySearch()
			default:
				if len(msg.String()) == 1 {
					a.state.Search += msg.String()
				}
				a.applySearch()
			}

		case models.ModeFavourites:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.ToggleFavs):
				a.state.Mode = models.ModeNormal
				return a, nil
			case key.Matches(msg, a.keys.Up):
				if a.state.FavCursor > 0 {
					a.state.FavCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				if a.state.FavCursor < len(a.state.Favourites)-1 {
					a.state.FavCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.MarkFav):
				if len(a.state.Favourites) > 0 {
					idx := a.state.FavCursor
					a.state.Favourites = append(a.state.Favourites[:idx], a.state.Favourites[idx+1:]...)
					if a.state.FavCursor >= len(a.state.Favourites) {
						a.state.FavCursor = len(a.state.Favourites) - 1
					}
					if a.state.FavCursor < 0 {
						a.state.FavCursor = 0
					}
					a.state.Message = "Removed from favourites"
					a.saveFavourites()
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				if len(a.state.Favourites) > 0 {
					target := a.state.Favourites[a.state.FavCursor]
					info, err := os.Stat(target)
					if err != nil {
						a.state.Message = "Favourite not found"
						return a, nil
					}
					if info.IsDir() {
						a.state.Cwd = target
						a.state.PendingSelect = ""
					} else {
						a.state.Cwd = filepath.Dir(target)
						a.state.PendingSelect = filepath.Base(target)
					}
					a.state.Mode = models.ModeNormal
					return a, a.reloadDir()
				}
				return a, nil
			}

		case models.ModeMounts:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.Mounts):
				a.state.Mode = models.ModeNormal
				return a, nil
			case key.Matches(msg, a.keys.Up):
				if a.state.MountCursor > 0 {
					a.state.MountCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				if a.state.MountCursor < len(a.state.Mounts)-1 {
					a.state.MountCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				if len(a.state.Mounts) == 0 {
					return a, nil
				}
				target := a.state.Mounts[a.state.MountCursor]
				info, err := os.Stat(target)
				if err != nil {
					a.state.Message = "Mount not found"
					return a, nil
				}
				if !info.IsDir() {
					a.state.Message = "Not a directory"
					return a, nil
				}
				files, err := fs.ListDir(target)
				if err != nil {
					a.state.Message = err.Error()
					return a, nil
				}
				a.history = append(a.history, HistoryItem{
					Cwd:    a.state.Cwd,
					Cursor: a.state.Cursor,
				})
				a.state.Cwd = target
				a.state.AllFiles = files
				a.state.Search = ""
				a.applySearch()
				a.state.Cursor = 0
				a.state.Offset = 0
				a.state.Mode = models.ModeNormal
				a.state.IsGitRepo = isGitRepo(target)
				a.state.GitStatus = fs.GetGitStatus(target)
				return a, a.triggerDebouncedPreview()
			}

		case models.ModeFZF:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.FzfQuery = ""
				a.state.FzfResults = nil
			case key.Matches(msg, a.keys.Up):
				if a.state.FzfCursor > 0 {
					a.state.FzfCursor--
				}
			case key.Matches(msg, a.keys.Down):
				if a.state.FzfCursor < len(a.state.FzfResults)-1 {
					a.state.FzfCursor++
				}
			case key.Matches(msg, a.keys.Enter):
				if len(a.state.FzfResults) > 0 && a.state.FzfCursor < len(a.state.FzfResults) {
					target := a.state.FzfResults[a.state.FzfCursor]
					a.state.Mode = models.ModeNormal
					a.state.FzfQuery = ""
					a.state.FzfResults = nil
					// Try to navigate to it
					for i, f := range a.state.AllFiles {
						if f.Name == target {
							a.state.Cursor = i
							if a.state.Cursor >= a.state.Offset+pageSize {
								a.state.Offset = a.state.Cursor - pageSize + 1
							} else if a.state.Cursor < a.state.Offset {
								a.state.Offset = a.state.Cursor
							}
							break
						}
					}
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.FzfQuery) > 0 {
					a.state.FzfQuery = a.state.FzfQuery[:len(a.state.FzfQuery)-1]
					a.updateFzf()
				}
			default:
				if len(msg.String()) == 1 {
					a.state.FzfQuery += msg.String()
					a.updateFzf()
				}
			}
		}
	}

	return a, nil
}

func (a *App) applySearch() {
	if len(a.state.Search) <= 1 { // just "/" or empty
		a.state.Files = a.state.AllFiles
		return
	}
	pattern := strings.ToLower(a.state.Search[1:])
	var filtered []models.FileInfo
	for _, f := range a.state.AllFiles {
		if strings.Contains(strings.ToLower(f.Name), pattern) {
			filtered = append(filtered, f)
		}
	}
	a.state.Files = filtered
	if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}
	if a.state.Cursor < 0 {
		a.state.Cursor = 0
	}
	pageSize := a.state.Height - 8
	if pageSize < 1 {
		pageSize = 10
	}
	if len(a.state.Files) == 0 {
		a.state.Offset = 0
		return
	}
	if a.state.Offset > len(a.state.Files)-pageSize {
		a.state.Offset = len(a.state.Files) - pageSize
	}
	if a.state.Offset < 0 {
		a.state.Offset = 0
	}
	if a.state.Cursor < a.state.Offset {
		a.state.Offset = a.state.Cursor
	} else if a.state.Cursor >= a.state.Offset+pageSize {
		a.state.Offset = a.state.Cursor - pageSize + 1
	}
}

func (a *App) updateFzf() {
	var names []string
	for _, f := range a.state.AllFiles {
		names = append(names, f.Name)
	}
	a.state.FzfResults = search.FuzzyFind(names, a.state.FzfQuery)
	if a.state.FzfCursor >= len(a.state.FzfResults) {
		a.state.FzfCursor = len(a.state.FzfResults) - 1
	}
	if a.state.FzfCursor < 0 {
		a.state.FzfCursor = 0
	}
}

func (a *App) openMounts() tea.Cmd {
	mounts, err := fs.ListMounts()
	if err != nil {
		a.state.Message = "Mounts: " + err.Error()
		return nil
	}
	if len(mounts) == 0 {
		a.state.Message = "No mounts found"
		return nil
	}
	a.state.Mounts = mounts
	a.state.MountCursor = 0
	a.state.Mode = models.ModeMounts
	return nil
}

func (a *App) saveFavourites() {
	configPath := a.configPath
	if configPath == "" {
		configPath = "config/default.json"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		cfg = &config.Config{
			ShowPreviewText: a.state.ShowPreviewText,
		}
	}
	cfg.ShowPreviewText = a.state.ShowPreviewText
	cfg.Favourites = a.state.Favourites
	_ = cfg.Save(configPath)
}

func (a *App) doPaste(action string) tea.Cmd {
	a.state.Mode = models.ModeNormal
	staged := make([]string, 0, len(a.state.Staged))
	for p := range a.state.Staged {
		staged = append(staged, p)
	}

	job, cmd := startJob(action, staged, a.state.Cwd)
	a.state.Jobs = append(a.state.Jobs, job)
	a.state.Message = fmt.Sprintf("Started background %s on %d files", action, len(staged))

	// Clear staging area immediately
	a.state.Staged = make(map[string]bool)
	return tea.Batch(cmd, a.reloadDir())
}

func (a *App) View() string {
	return renderMillerLayout(a.state)
}

func (a *App) goBack() (tea.Model, tea.Cmd) {
	parent := filepath.Dir(a.state.Cwd)
	if parent == a.state.Cwd {
		return a, nil // Already at root
	}

	files, err := fs.ListDir(parent)
	if err != nil {
		return a, nil // TODO: handle error
	}

	// Check history to restore cursor
	newCursor := 0
	if len(a.history) > 0 {
		last := a.history[len(a.history)-1]
		if last.Cwd == parent {
			newCursor = last.Cursor
			a.history = a.history[:len(a.history)-1]
		}
	} else {
		// Fallback: try to find the directory we just left
		currentDirName := filepath.Base(a.state.Cwd)
		for i, f := range files {
			if f.Name == currentDirName {
				newCursor = i
				break
			}
		}
	}

	a.state.Cwd = parent
	a.state.AllFiles = files
	a.applySearch()
	a.state.Cursor = newCursor
	a.state.IsGitRepo = isGitRepo(parent)
	a.state.GitStatus = fs.GetGitStatus(parent)

	// Calculate dynamic page size
	pageSize := a.state.Height - 8
	if pageSize < 1 {
		pageSize = 10 // Fallback
	}

	// Adjust offset to keep cursor in view
	if a.state.Cursor < a.state.Offset {
		a.state.Offset = a.state.Cursor
	} else if a.state.Cursor >= a.state.Offset+pageSize {
		a.state.Offset = a.state.Cursor - pageSize + 1
	}
	// Ensure offset is valid
	if a.state.Offset > len(files)-pageSize {
		a.state.Offset = len(files) - pageSize
	}
	if a.state.Offset < 0 {
		a.state.Offset = 0
	}

	return a, a.triggerDebouncedPreview()
}

func (a *App) enterDir() (tea.Model, tea.Cmd) {
	if len(a.state.Files) == 0 {
		return a, nil
	}

	selected := a.state.Files[a.state.Cursor]
	if !selected.IsDir {
		return a, nil
	}

	newPath := filepath.Join(a.state.Cwd, selected.Name)
	files, err := fs.ListDir(newPath)
	if err != nil {
		return a, nil // TODO: handle error
	}

	// Push current state to history
	a.history = append(a.history, HistoryItem{
		Cwd:    a.state.Cwd,
		Cursor: a.state.Cursor,
	})

	a.state.Cwd = newPath
	a.state.AllFiles = files
	a.state.Search = "" // clear search on entering a new dir
	a.applySearch()
	a.state.Cursor = 0
	a.state.Offset = 0
	a.state.IsGitRepo = isGitRepo(newPath)
	a.state.GitStatus = fs.GetGitStatus(newPath)

	return a, a.triggerDebouncedPreview()
}

func isGitRepo(path string) bool {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = path
	err := cmd.Run()
	return err == nil
}

func findKitten() (string, error) {
	path, err := exec.LookPath("kitten")
	if err == nil {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	commonPaths := []string{
		filepath.Join(home, ".local", "kitty.app", "bin", "kitten"),
		filepath.Join(home, ".local", "bin", "kitten"),
	}

	for _, p := range commonPaths {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", fmt.Errorf("kitten not found")
}

var cachedKittenPath string
var kittenPathOnce sync.Once

func getKittenPath() string {
	kittenPathOnce.Do(func() {
		cachedKittenPath, _ = findKitten()
	})
	return cachedKittenPath
}

func (a *App) updatePreview() tea.Cmd {
	var cmds []tea.Cmd

	// Async UI state for carousel
	cmds = append(cmds, a.updateCarouselCmd())

	// Clear error state
	a.state.PreviewImageError = ""
	a.state.PreviewDiffText = ""

	kittenPath := getKittenPath()
	// Only clear if we previously had an image
	if a.wasImage {
		cmds = append(cmds, clearPreviewCmd(kittenPath))
		a.wasImage = false
	}

	selectedFile := ""
	if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
		selectedFile = a.state.Files[a.state.Cursor].Name
	}
	if a.state.IsGitRepo {
		cmds = append(cmds, fetchGitStatusCmd(a.state.Cwd, selectedFile, a.state.GitStatus))
	}

	if !a.state.ShowPreview || len(a.state.Files) == 0 || a.state.Cursor >= len(a.state.Files) {
		return tea.Batch(cmds...)
	}

	file := a.state.Files[a.state.Cursor]

	ext := strings.ToLower(filepath.Ext(file.Name))
	isImage := false
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp":
		isImage = true
	}

	if !isImage || file.IsDir {
		return tea.Batch(cmds...)
	}
	if kittenPath == "" {
		return tea.Batch(cmds...)
	}

	previewPath := filepath.Join(a.state.Cwd, file.Name)
	a.wasImage = true

	width := a.state.Width
	height := a.state.Height
	if width < 30 {
		width = 30
	}
	if height < 10 {
		height = 10
	}

	minOuterWidth := 10
	parentOuterWidth := width * 20 / 100
	previewOuterWidth := width * 30 / 100
	if parentOuterWidth < minOuterWidth {
		parentOuterWidth = minOuterWidth
	}
	if previewOuterWidth < minOuterWidth {
		previewOuterWidth = minOuterWidth
	}
	currentOuterWidth := width - parentOuterWidth - previewOuterWidth
	if currentOuterWidth < minOuterWidth {
		currentOuterWidth = minOuterWidth
		previewOuterWidth = width - parentOuterWidth - currentOuterWidth
		if previewOuterWidth < minOuterWidth {
			previewOuterWidth = minOuterWidth
			parentOuterWidth = width - currentOuterWidth - previewOuterWidth
			if parentOuterWidth < minOuterWidth {
				parentOuterWidth = minOuterWidth
			}
		}
	}

	parentWidth := parentOuterWidth - 2
	previewWidth := previewOuterWidth - 2
	currentWidth := currentOuterWidth - 2
	if parentWidth < 1 {
		parentWidth = 1
	}
	if previewWidth < 1 {
		previewWidth = 1
	}
	if currentWidth < 1 {
		currentWidth = 1
	}

	pathRowOuterHeight := 3
	footerHeight := 1
	boxOuterHeight := height - pathRowOuterHeight - footerHeight
	if boxOuterHeight < 3 {
		boxOuterHeight = 3
	}
	boxHeight := boxOuterHeight - 2
	if boxHeight < 1 {
		boxHeight = 1
	}
	previewBoxX := parentOuterWidth + currentOuterWidth
	previewBoxY := pathRowOuterHeight
	previewContentHeight := boxHeight
	imgH := previewContentHeight
	if previewContentHeight > 5 {
		imgH = previewContentHeight - 4
	}
	imgW := previewWidth
	imgX := previewBoxX + 1
	imgY := previewBoxY + 1

	if imgW < 1 || imgH < 1 {
		return tea.Batch(cmds...)
	}

	placeArg := fmt.Sprintf("%dx%d@%d,%d", imgW, imgH, imgX, imgY)

	cmds = append(cmds, func() tea.Msg {
		if kittenPath == "" {
			if isImage && !file.IsDir {
				return PreviewErrorMsg{Err: fmt.Errorf("kitten not found")}
			}
			return nil
		}

		cmd := exec.Command(kittenPath, "icat", "--transfer-mode=file", "--place", placeArg, "--align", "left", previewPath)
		cmd.Stdout = os.Stdout
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			errMsg := strings.TrimSpace(stderr.String())
			if errMsg == "" {
				errMsg = err.Error()
			}
			if strings.Contains(errMsg, "does not support reporting screen sizes in pixels") {
			}
			if strings.Contains(errMsg, "Invalid --place specification") {
			}
			return nil // silent error to avoid UI spam
		}
		return nil
	})

	return tea.Batch(cmds...)
}
