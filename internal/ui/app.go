package ui

import (
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"sync"

	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/search"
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
	Token int64
	Err   error
}

type PreviewDiffMsg struct {
	Token int64
	Diff  string
}

type PreviewImageMsg struct {
	Token int64
}

type ShellOutputMsg struct {
	Command string
	Output  string
	Err     error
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

// GetChosenPaths returns the chosen paths if opened in chooser mode
func (a *App) GetChosenPaths() []string {
	return a.state.ChosenPaths
}

type App struct {
	state            models.UIState
	history          []HistoryItem
	forwardHistory   []HistoryItem
	keys             KeyMap
	hints            KeyHints
	previewId        int
	previewSeq       int64
	previewCtxCancel context.CancelFunc
	countBuffer      string
	leaderActive     bool
	leaderAction     string
	showKeyHelp      bool
	localMarks       map[string]models.NavMark
	globalMarks      map[string]models.NavMark
	lastCommand      string
	lastFileAction   func() tea.Cmd
	lastPasteAction  string
	confirmCmd       tea.Cmd
	wasImage         bool
	configPath       string
	configWritable   bool
	fileOps          config.FileOpsConfig
	extensions       *extensionSurface
	macroStore       *MacroStore
	macroPlayQueue   []string
	uiScale          int
}

type AppOptions struct {
	ConfigPath    string
	UseConfig     bool
	ShowIcons     bool
	Deterministic bool
	QuietMode     bool
	NoNoiseMode   bool
	MinimalChrome bool
	ChooseFile    bool
	ChooseDir     bool
	ChooseMulti   bool
}

func NewApp(startDir string, opts AppOptions) (*tea.Program, error) {
	files, err := fs.ListDir(startDir)
	if err != nil {
		return nil, err
	}

	configPath := opts.ConfigPath
	if configPath == "" {
		configPath, _ = config.DefaultPath()
		if configPath == "" {
			configPath = "config/default.json"
		}
	}

	var cfg *config.Config
	if opts.UseConfig {
		cfg = config.LoadOrDefault(configPath)
	} else {
		cfg = config.Default()
		configPath = ""
	}
	if cfg == nil {
		cfg = config.Default()
	}
	if opts.Deterministic {
		opts.ShowIcons = false
	}
	showIcons := opts.ShowIcons

	m := &App{
		state: models.UIState{
			Cwd:             startDir,
			AllFiles:        files,
			Files:           files,
			Cursor:          0,
			Mode:            models.ModeNormal,
			Staged:          make(map[string]bool),
			ShowPreviewText: cfg.ShowPreviewText,
			ShowIcons:       showIcons,
			QuietMode:       opts.QuietMode || cfg.QuietMode,
			NoNoiseMode:     opts.NoNoiseMode || cfg.NoNoiseMode,
			MinimalChrome:   opts.MinimalChrome || cfg.MinimalChrome,
			Favourites:      cfg.Favourites,
			ChooseFile:      opts.ChooseFile,
			ChooseDir:       opts.ChooseDir,
			ChooseMulti:     opts.ChooseMulti,
		},
		history:        make([]HistoryItem, 0),
		forwardHistory: make([]HistoryItem, 0),
		keys:           LoadKeyMap(cfg.Keymap),
		hints:          LoadKeyHints(cfg.Keymap),
		localMarks:     make(map[string]models.NavMark),
		globalMarks:    make(map[string]models.NavMark),
		configPath:     configPath,
		configWritable: opts.UseConfig,
		fileOps:        cfg.FileOps,
		extensions:     newExtensionSurface(cfg),
		macroPlayQueue: make([]string, 0),
	}
	m.updateFavouritesFilter()

	// Load and apply UI scale from config
	m.uiScale = cfg.UIScale
	ApplyUIScale(m.uiScale)
	ApplyThemePack(cfg.ThemePack)
	ApplyIconPack(cfg.IconPack)
	if snapshot := fs.GetGitStatusSnapshot(startDir); snapshot.RepoRoot != "" {
		m.state.IsGitRepo = true
		m.state.GitStatus = snapshot.Status
		m.state.GitBranch = snapshot.Branch
		m.state.GitConflicts = snapshot.Conflicts
		m.state.GitIgnored = make(map[string]bool, len(snapshot.Ignored))
		for _, name := range snapshot.Ignored {
			m.state.GitIgnored[name] = true
		}
	}

	// Try to load macro store
	macroStore, err := LoadMacroStore()
	if err == nil {
		m.macroStore = macroStore
	}

	for name, mark := range cfg.GlobalMarks {
		m.globalMarks[name] = models.NavMark{Cwd: mark.Path, Cursor: mark.Cursor}
	}

	if !cfg.FirstRunDone {
		m.showKeyHelp = true
		cfg.FirstRunDone = true
		if m.configWritable && m.configPath != "" {
			_ = cfg.SaveSettings(m.configPath)
		}
	}

	pOpts := []tea.ProgramOption{tea.WithOutput(os.Stderr)}
	return tea.NewProgram(m, pOpts...), nil
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(a.updateCarouselCmd(a.previewSeq), a.triggerDebouncedPreview())
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle error messages
	if err, ok := msg.(error); ok {
		a.state.Message = "Error: " + err.Error()
		return a, nil
	}

	// Process macro play queue before any other input processing
	if len(a.macroPlayQueue) > 0 && a.state.Mode == models.ModeNormal {
		cmd := a.macroPlayQueue[0]
		a.macroPlayQueue = a.macroPlayQueue[1:]
		return a.runCommand(cmd)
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

		a.state.Message = "Directory loaded"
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
		if msg.Token != a.previewSeq {
			return a, nil
		}
		a.state.GitStatus = msg.Status
		a.state.GitBranch = msg.Branch
		a.state.GitConflicts = msg.Conflicts
		a.state.GitIgnored = make(map[string]bool, len(msg.Ignored))
		for _, name := range msg.Ignored {
			a.state.GitIgnored[name] = true
		}
		if msg.Diff != "" {
			a.state.PreviewDiffText = msg.Diff
			a.state.PreviewImageError = ""
		}
		if !msg.Complete {
			return a, tea.Tick(180*time.Millisecond, func(time.Time) tea.Msg {
				return GitStatusRefreshMsg{Token: msg.Token}
			})
		}
		return a, nil

	case GitStatusRefreshMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
		name := ""
		if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
			name = a.state.Files[a.state.Cursor].Name
		}
		return a, fetchGitStatusCmd(a.state.Cwd, name, a.state.GitStatus, msg.Token)
	case ClearPreviewMsg:
		// do nothing, it just ensures the clear command finished
		return a, nil
	case debouncePreviewMsg:
		if msg.id == a.previewId {
			return a, a.startPreviewUpdate()
		}
		return a, nil
	case CarouselUpdateMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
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
					j.BytesProcessed = inner.BytesProcessed
					j.TotalBytes = inner.TotalBytes
					j.CurrentFile = inner.CurrentFile
					j.SpeedBytesPerSec = inner.SpeedBytesPerSec
					j.ETASeconds = inner.ETASeconds
					if inner.Warning != "" {
						j.Warnings = append(j.Warnings, inner.Warning)
					}
					if inner.CrossDeviceFallback {
						j.Warnings = append(j.Warnings, "cross-device fallback used")
					}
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
			if inner.Err != nil {
				a.state.Message = "Job failed: " + inner.Err.Error()
			} else {
				a.state.Message = "Job completed"
			}
			if a.extensions != nil {
				payload := map[string]any{"event": "after-job", "job_id": inner.JobID}
				if inner.Err != nil {
					payload["error"] = inner.Err.Error()
				}
				return a, tea.Batch(a.reloadDir(), a.extensions.notify("after-job", payload))
			}
			return a, a.reloadDir()
		}

	case ExtensionHookResultMsg:
		if !msg.Allowed {
			if strings.TrimSpace(msg.Message) != "" {
				a.state.Message = msg.Message
			} else {
				a.state.Message = "Operation blocked by extension hook"
			}
			return a, nil
		}
		if msg.Action == "copy" || msg.Action == "move" {
			job, cmd := startJobWithTargets(msg.Action, msg.Items, msg.Opts)
			if job == nil || cmd == nil {
				a.state.Message = "Nothing to paste"
				return a, nil
			}
			a.state.Jobs = append(a.state.Jobs, job)
			if msg.Opts.DryRun {
				a.state.Message = "Started dry-run " + msg.Action
			} else {
				a.state.Message = fmt.Sprintf("Started background %s on %d items", msg.Action, len(msg.Items))
			}
			a.state.Staged = make(map[string]bool)
			if strings.TrimSpace(msg.Message) != "" {
				a.state.Message = msg.Message
			}
			return a, cmd
		}
		if strings.TrimSpace(msg.Message) != "" {
			a.state.Message = msg.Message
		}
		return a, nil

	case JobCheckMsg:
		// Continue polling for job messages
		return a, waitForJob(msg.Sub)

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
		if msg.Token != a.previewSeq {
			return a, nil
		}
		// Keep preview errors silent to avoid UI noise.
		a.state.PreviewImageError = ""
		return a, nil

	case PreviewDiffMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
		a.state.PreviewDiffText = msg.Diff
		a.state.PreviewImageError = ""
		return a, nil

	case PreviewImageMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
		a.wasImage = true
		a.state.PreviewImageError = ""
		a.state.PreviewDiffText = ""
		return a, nil

	case ShellOutputMsg:
		output := msg.Output
		if msg.Err != nil {
			errText := msg.Err.Error()
			if strings.TrimSpace(output) == "" {
				output = "Error: " + errText
			} else {
				output = output + "\n\nError: " + errText
			}
		}
		a.state.ShellCommand = msg.Command
		a.state.ShellOutput = output
		a.state.Mode = models.ModeShellOutput
		return a, a.reloadDir()

	case tea.WindowSizeMsg:
		a.state.Width = msg.Width
		a.state.Height = msg.Height
		return a, a.triggerDebouncedPreview() // Update preview on resize

	case tea.KeyMsg:
		if a.state.ConfirmAction != "" {
			switch msg.String() {
			case "y", "Y", "enter":
				err := a.state.ConfirmDestructor()
				if err != nil {
					a.state.Message = "Failed: " + err.Error()
				} else {
					a.state.Message = "Done: " + a.state.ConfirmAction
				}
				a.state.ConfirmAction = ""
				a.state.ConfirmDestructor = nil
				a.state.ConfirmInput = ""
				a.state.ConfirmRequired = ""
				a.state.ConfirmTier = models.ConfirmTierLow
				a.state.Mode = models.ModeNormal
				a.state.Command = ""
				return a, a.reloadDir()
			case "n", "N", "esc", "q":
				a.state.Message = "Canceled"
				a.state.ConfirmAction = ""
				a.state.ConfirmDestructor = nil
				a.state.ConfirmInput = ""
				a.state.ConfirmRequired = ""
				a.state.ConfirmTier = models.ConfirmTierLow
				a.state.Mode = models.ModeNormal
				a.state.Command = ""
				return a, nil
			}
			return a, nil
		}

		if handled, cmd := a.handleGlobalInput(msg); handled {
			return a, cmd
		}
		count := a.consumeCount()
		// Calculate dynamic page size
		pageSize := a.state.Height - 8
		if pageSize < 1 {
			pageSize = 10 // Fallback
		}

		switch a.state.Mode {
		case models.ModeRename:
			return a.handleVimRenameMode(msg)
		case models.ModeVisual:
			return a.handleVimVisualMode(msg, count, pageSize)
		case models.ModeNormal:
			if m, cmd := a.handleVimNormalMode(msg, count, pageSize); m != nil {
				return m, cmd
			}
			switch {
			case key.Matches(msg, a.keys.Down):
				moved := false
				for i := 0; i < count && a.state.Cursor < len(a.state.Files)-1; i++ {
					a.state.Cursor++
					moved = true
					if a.state.Cursor >= a.state.Offset+pageSize {
						a.state.Offset = a.state.Cursor - pageSize + 1
					}
				}
				if moved {
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Up):
				moved := false
				for i := 0; i < count && a.state.Cursor > 0; i++ {
					a.state.Cursor--
					moved = true
					if a.state.Cursor < a.state.Offset {
						a.state.Offset = a.state.Cursor
					}
				}
				if moved {
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Left):
				return a.goUpDir()
			case key.Matches(msg, a.keys.Right):
				return a.enterDir()
			case key.Matches(msg, a.keys.Enter):
				if a.state.ChooseMulti {
					if len(a.state.Staged) > 0 {
						var paths []string
						for p := range a.state.Staged {
							paths = append(paths, p)
						}
						a.state.ChosenPaths = paths
						return a, tea.Quit
					}
					if len(a.state.Files) > 0 {
						f := a.state.Files[a.state.Cursor]
						a.state.ChosenPaths = []string{filepath.Join(a.state.Cwd, f.Name)}
						return a, tea.Quit
					}
				} else if a.state.ChooseFile {
					if len(a.state.Files) > 0 {
						f := a.state.Files[a.state.Cursor]
						if !f.IsDir {
							a.state.ChosenPaths = []string{filepath.Join(a.state.Cwd, f.Name)}
							return a, tea.Quit
						} else {
							return a.enterDir()
						}
					}
				} else if a.state.ChooseDir {
					if len(a.state.Files) > 0 {
						f := a.state.Files[a.state.Cursor]
						if f.IsDir {
							a.state.ChosenPaths = []string{filepath.Join(a.state.Cwd, f.Name)}
							return a, tea.Quit
						}
					}
				}
				return a.enterDir()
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
				a.state.FavouritesQuery = ""
				a.state.FavouritesSearch = false
				a.updateFavouritesFilter()
				return a, nil
			case key.Matches(msg, a.keys.ClearStaged):
				a.state.Staged = map[string]bool{}
				a.state.Message = "Staging area cleared"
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
					a.updateFavouritesFilter()
					return a, nil
				}
			case key.Matches(msg, a.keys.Quit):
				return a, tea.Quit
			case key.Matches(msg, a.keys.Stage):
				if len(a.state.Files) > 0 {
					for i := 0; i < count; i++ {
						if a.state.Cursor >= len(a.state.Files) {
							break
						}
						f := a.state.Files[a.state.Cursor]
						absPath := filepath.Join(a.state.Cwd, f.Name)
						if a.state.Staged[absPath] {
							delete(a.state.Staged, absPath)
						} else {
							a.state.Staged[absPath] = true
						}
						if a.state.Cursor < len(a.state.Files)-1 {
							a.state.Cursor++
							if a.state.Cursor >= a.state.Offset+pageSize {
								a.state.Offset = a.state.Cursor - pageSize + 1
							}
						}
					}
					return a, nil
				}
			case key.Matches(msg, a.keys.JobQueue):
				a.state.ShowJobQueue = !a.state.ShowJobQueue
				return a, nil
			case key.Matches(msg, a.keys.OpenExternal):
				return a, a.openSelectedExternally()
			case key.Matches(msg, a.keys.GitConflicts):
				return a, a.enterGitConflictMode()
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.Files) == 0 {
					return a, nil
				}
				deleteCmd := a.deleteSelectedToTrash()
				a.lastFileAction = a.deleteSelectedToTrash
				return a, deleteCmd
			case key.Matches(msg, a.keys.Paste):
				if len(a.state.Staged) > 0 {
					action := a.lastPasteAction
					if action == "" {
						action = "copy"
					}
					return a, a.doPaste(action)
				} else {
					a.state.Message = "No files staged"
				}
			case key.Matches(msg, a.keys.NewItem):
				a.state.Mode = models.ModeNewItem
				a.state.NewItemInput = ""
				return a, nil
			case key.Matches(msg, a.keys.Repeat):
				return a, a.repeatLastCommand()
			}

			switch msg.String() {
			case "m", "M":
				return a, a.doPaste("move")
			case "c", "C":
				return a, a.doPaste("copy")
			case "esc", "q":
				a.state.Mode = models.ModeNormal
				a.state.Message = "Paste canceled"
			}

		case models.ModeGitConflict:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.GitConflicts):
				a.state.Mode = models.ModeNormal
				return a, nil
			case key.Matches(msg, a.keys.Up):
				if a.state.GitConflictCursor > 0 {
					a.state.GitConflictCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				if a.state.GitConflictCursor < len(a.state.GitConflicts)-1 {
					a.state.GitConflictCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				return a, a.jumpToConflict(a.state.GitConflictCursor)
			}

		case models.ModeCommand:
			switch {
			case msg.Type == tea.KeyUp:
				if a.state.HistoryIndex > 0 {
					a.state.HistoryIndex--
					a.state.Command = a.state.CommandHistory[a.state.HistoryIndex]
				}
			case msg.Type == tea.KeyDown:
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

		case models.ModeNewItem:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.NewItemInput = ""
			case key.Matches(msg, a.keys.Enter):
				input := strings.TrimSpace(a.state.NewItemInput)
				a.state.Mode = models.ModeNormal
				a.state.NewItemInput = ""
				if input == "" {
					return a, nil
				}
				args, err := parseCommandArgs(input)
				if err != nil {
					a.state.Message = err.Error()
					return a, nil
				}
				items, err := expandCreateItems(args)
				if err != nil {
					a.state.Message = err.Error()
					return a, nil
				}
				if err := createItems(a.state.Cwd, items); err != nil {
					a.state.Message = err.Error()
					return a, nil
				}
				return a, a.reloadDir()
			case key.Matches(msg, a.keys.Backspace):
				if a.state.NewItemInput != "" {
					a.state.NewItemInput = a.state.NewItemInput[:len(a.state.NewItemInput)-1]
				}
			default:
				if len(msg.String()) == 1 {
					a.state.NewItemInput += msg.String()
				}
			}

		case models.ModeSearch:
			switch {
			case key.Matches(msg, a.keys.Right):
				a.state.Mode = models.ModeNormal
				return a.enterDir()
			case key.Matches(msg, a.keys.Left):
				a.state.Mode = models.ModeNormal
				return a.goUpDir()
			case key.Matches(msg, a.keys.Down):
				moved := false
				for i := 0; i < count && a.state.Cursor < len(a.state.Files)-1; i++ {
					a.state.Cursor++
					moved = true
					if a.state.Cursor >= a.state.Offset+pageSize {
						a.state.Offset = a.state.Cursor - pageSize + 1
					}
				}
				if moved {
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Up):
				moved := false
				for i := 0; i < count && a.state.Cursor > 0; i++ {
					a.state.Cursor--
					moved = true
					if a.state.Cursor < a.state.Offset {
						a.state.Offset = a.state.Cursor
					}
				}
				if moved {
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.Search = ""
				a.applySearch()
				return a, a.triggerDebouncedPreview()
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
				return a, a.triggerDebouncedPreview()
			default:
				if len(msg.String()) == 1 {
					a.state.Search += msg.String()
				}
				a.applySearch()
				return a, a.triggerDebouncedPreview()
			}

		case models.ModeFavourites:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.ToggleFavs):
				a.state.Mode = models.ModeNormal
				a.state.FavouritesSearch = false
				a.state.FavouritesQuery = ""
				a.state.FavouritesFiltered = nil
				return a, nil
			case key.Matches(msg, a.keys.SearchMode):
				a.state.FavouritesSearch = true
				a.state.FavouritesQuery = ""
				a.updateFavouritesFilter()
				return a, nil
			case key.Matches(msg, a.keys.Up):
				max := len(a.favouritesView()) - 1
				for i := 0; i < count && a.state.FavCursor > 0 && max >= 0; i++ {
					a.state.FavCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				max := len(a.favouritesView()) - 1
				for i := 0; i < count && a.state.FavCursor < max; i++ {
					a.state.FavCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.MarkFav):
				if len(a.favouritesView()) > 0 {
					selected := a.favouritesView()[a.state.FavCursor]
					idx := indexOfString(a.state.Favourites, selected)
					if idx >= 0 {
						a.state.Favourites = append(a.state.Favourites[:idx], a.state.Favourites[idx+1:]...)
						a.state.Message = "Removed from favourites"
						a.saveFavourites()
						a.updateFavouritesFilter()
						if a.state.FavCursor >= len(a.favouritesView()) {
							a.state.FavCursor = len(a.favouritesView()) - 1
						}
						if a.state.FavCursor < 0 {
							a.state.FavCursor = 0
						}
					}
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				if len(a.favouritesView()) > 0 {
					target := a.favouritesView()[a.state.FavCursor]
					info, err := os.Stat(target)
					if err != nil {
						a.state.Message = "Favourite not found"
						return a, nil
					}
					a.history = append(a.history, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})
					a.clearForwardHistory()
					if info.IsDir() {
						a.state.Cwd = target
						a.state.PendingSelect = ""
					} else {
						a.state.Cwd = filepath.Dir(target)
						a.state.PendingSelect = filepath.Base(target)
					}
					a.clearForwardHistory()
					a.state.Mode = models.ModeNormal
					return a, a.reloadDir()
				}
				return a, nil
			default:
				if a.state.FavouritesSearch {
					switch {
					case key.Matches(msg, a.keys.Backspace):
						if len(a.state.FavouritesQuery) > 0 {
							a.state.FavouritesQuery = a.state.FavouritesQuery[:len(a.state.FavouritesQuery)-1]
							a.updateFavouritesFilter()
						} else {
							a.state.FavouritesSearch = false
						}
					case len(msg.String()) == 1:
						a.state.FavouritesQuery += msg.String()
						a.updateFavouritesFilter()
					}
					return a, nil
				}
			}

		case models.ModeMounts:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.Mounts):
				a.state.Mode = models.ModeNormal
				a.state.MountsSearch = false
				a.state.MountsQuery = ""
				a.state.MountsFiltered = nil
				return a, nil
			case key.Matches(msg, a.keys.SearchMode):
				a.state.MountsSearch = true
				a.state.MountsQuery = ""
				a.updateMountsFilter()
				return a, nil
			case key.Matches(msg, a.keys.Up):
				max := len(a.mountsView()) - 1
				for i := 0; i < count && a.state.MountCursor > 0 && max >= 0; i++ {
					a.state.MountCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				max := len(a.mountsView()) - 1
				for i := 0; i < count && a.state.MountCursor < max; i++ {
					a.state.MountCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				if len(a.mountsView()) == 0 {
					return a, nil
				}
				target := a.mountsView()[a.state.MountCursor]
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
				a.clearForwardHistory()
				a.state.Cwd = target
				a.state.AllFiles = files
				a.state.Search = ""
				a.applySearch()
				a.state.Cursor = 0
				a.state.Offset = 0
				a.state.Mode = models.ModeNormal
				a.state.IsGitRepo = isGitRepo(target)
				a.state.GitStatus = fs.GetGitStatus(target)
				a.state.GitIgnored = nil
				return a, a.triggerDebouncedPreview()
			default:
				if a.state.MountsSearch {
					switch {
					case key.Matches(msg, a.keys.Backspace):
						if len(a.state.MountsQuery) > 0 {
							a.state.MountsQuery = a.state.MountsQuery[:len(a.state.MountsQuery)-1]
							a.updateMountsFilter()
						} else {
							a.state.MountsSearch = false
						}
					case len(msg.String()) == 1:
						a.state.MountsQuery += msg.String()
						a.updateMountsFilter()
					}
					return a, nil
				}
			}

		case models.ModeFZF:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.FzfQuery = ""
				a.state.FzfResults = nil
			case msg.Type == tea.KeyUp:
				for i := 0; i < count && a.state.FzfCursor > 0; i++ {
					a.state.FzfCursor--
				}
			case msg.Type == tea.KeyDown:
				for i := 0; i < count && a.state.FzfCursor < len(a.state.FzfResults)-1; i++ {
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

		case models.ModeCommandPalette:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.PaletteQuery = ""
				a.state.PaletteResults = nil
				a.state.PaletteCursor = 0
			case key.Matches(msg, a.keys.Up):
				if a.state.PaletteCursor > 0 {
					a.state.PaletteCursor--
				}
			case key.Matches(msg, a.keys.Down):
				if a.state.PaletteCursor < len(a.state.PaletteResults)-1 {
					a.state.PaletteCursor++
				}
			case key.Matches(msg, a.keys.Enter):
				if len(a.state.PaletteResults) > 0 && a.state.PaletteCursor < len(a.state.PaletteResults) {
					selectedName := a.state.PaletteResults[a.state.PaletteCursor]
					// Track usage
					if a.state.CommandUsageHistory == nil {
						a.state.CommandUsageHistory = make(map[string]int)
					}
					a.state.CommandUsageHistory[selectedName]++

					a.state.Mode = models.ModeNormal
					a.state.PaletteQuery = ""
					a.state.PaletteResults = nil
					a.state.PaletteCursor = 0

					// Execute the selected command
					return a.runCommand(selectedName)
				}
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.PaletteQuery) > 0 {
					a.state.PaletteQuery = a.state.PaletteQuery[:len(a.state.PaletteQuery)-1]
				} else {
					a.state.Mode = models.ModeNormal
					a.state.PaletteQuery = ""
					a.state.PaletteResults = nil
					a.state.PaletteCursor = 0
				}
				results := FuzzyMatchCommands(a.state.PaletteQuery)
				a.state.PaletteResults = a.state.PaletteResults[:0]
				for _, cmd := range results {
					a.state.PaletteResults = append(a.state.PaletteResults, cmd.Name)
				}
				SortCommandNamesByUsage(a.state.PaletteResults, a.state.CommandUsageHistory)
				if a.state.PaletteCursor >= len(a.state.PaletteResults) {
					if len(a.state.PaletteResults) == 0 {
						a.state.PaletteCursor = 0
					} else {
						a.state.PaletteCursor = len(a.state.PaletteResults) - 1
					}
				}
			default:
				if len(msg.String()) == 1 {
					a.state.PaletteQuery += msg.String()
					results := FuzzyMatchCommands(a.state.PaletteQuery)
					a.state.PaletteResults = a.state.PaletteResults[:0]
					for _, cmd := range results {
						a.state.PaletteResults = append(a.state.PaletteResults, cmd.Name)
					}
					SortCommandNamesByUsage(a.state.PaletteResults, a.state.CommandUsageHistory)
					a.state.PaletteCursor = 0 // Reset to top on new query
				}
			}

		case models.ModeMacroPlay:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.MacroPlayQuery = ""
				a.state.MacroPlayResults = nil
				a.state.MacroPlayCursor = 0
			case key.Matches(msg, a.keys.Up):
				if a.state.MacroPlayCursor > 0 {
					a.state.MacroPlayCursor--
				}
			case key.Matches(msg, a.keys.Down):
				if a.state.MacroPlayCursor < len(a.state.MacroPlayResults)-1 {
					a.state.MacroPlayCursor++
				}
			case key.Matches(msg, a.keys.Enter):
				if len(a.state.MacroPlayResults) > 0 && a.state.MacroPlayCursor < len(a.state.MacroPlayResults) {
					selectedName := a.state.MacroPlayResults[a.state.MacroPlayCursor]
					
					a.state.Mode = models.ModeNormal
					a.state.MacroPlayQuery = ""
					a.state.MacroPlayResults = nil
					a.state.MacroPlayCursor = 0
					
					cmds, err := a.macroStore.PlayMacro(selectedName)
					if err != nil {
						a.state.Message = err.Error()
						return a, nil
					}
					var batch []tea.Cmd
					for _, c := range cmds {
						_, cmd := a.runCommand(c)
						if cmd != nil {
							batch = append(batch, cmd)
						}
					}
					return a, tea.Sequence(batch...)
				}
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.MacroPlayQuery) > 0 {
					a.state.MacroPlayQuery = a.state.MacroPlayQuery[:len(a.state.MacroPlayQuery)-1]
				} else {
					a.state.Mode = models.ModeNormal
					a.state.MacroPlayQuery = ""
					a.state.MacroPlayResults = nil
					a.state.MacroPlayCursor = 0
				}
				a.updateMacroPlayResults()
			default:
				if len(msg.String()) == 1 {
					a.state.MacroPlayQuery += msg.String()
					a.updateMacroPlayResults()
				}
			}

		case models.ModeShellOutput:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.Enter):
				a.state.Mode = models.ModeNormal
				a.state.ShellOutput = ""
				a.state.ShellCommand = ""
				return a, nil
			case key.Matches(msg, a.keys.CommandMode):
				a.state.Mode = models.ModeCommand
				a.state.Command = ":"
				a.state.ShellOutput = ""
				a.state.ShellCommand = ""
				return a, nil
			}

		case models.ModeMacroRecord:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.MacroRecordingInput = ""
				a.state.Message = ""
			case key.Matches(msg, a.keys.Enter):
				name := strings.TrimSpace(a.state.MacroRecordingInput)
				a.state.MacroRecordingInput = ""
				a.state.Mode = models.ModeNormal
				if name == "" {
					a.state.Message = "Macro name cannot be empty"
					return a, nil
				}
				a.state.IsMacroRecording = true
				a.state.MacroRecordingName = name
				a.state.MacroRecordedCommands = []string{}
				a.state.Message = fmt.Sprintf("Recording macro '%s'. Type commands. :macro stop to finish.", name)
				return a, nil
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.MacroRecordingInput) > 0 {
					a.state.MacroRecordingInput = a.state.MacroRecordingInput[:len(a.state.MacroRecordingInput)-1]
					a.state.Message = fmt.Sprintf("Macro name: %s", a.state.MacroRecordingInput)
				}
			default:
				if len(msg.String()) == 1 {
					a.state.MacroRecordingInput += msg.String()
					a.state.Message = fmt.Sprintf("Macro name: %s", a.state.MacroRecordingInput)
				}
			}
		}
	}

	return a, nil
}

func (a *App) applySearch() {
	var baseList []models.FileInfo
	if !a.state.ShowHidden {
		for _, f := range a.state.AllFiles {
			if !strings.HasPrefix(f.Name, ".") || (len(a.state.Search) > 1 && strings.HasPrefix(a.state.Search[1:], ".")) {
				baseList = append(baseList, f)
			}
		}
	} else {
		baseList = append([]models.FileInfo(nil), a.state.AllFiles...)
	}

	if len(a.state.Search) <= 1 {
		a.state.Files = baseList
	} else {
		pattern := strings.ToLower(a.state.Search[1:])
		var filtered []models.FileInfo
		for _, f := range baseList {
			if strings.Contains(strings.ToLower(f.Name), pattern) {
				filtered = append(filtered, f)
			}
		}
		a.state.Files = filtered
	}

	if len(a.state.Files) == 0 {
		a.state.Cursor = 0
	} else if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}

	// Apply sorting
	sortFiles(a.state.Files, a.state.SortMode, a.state.SortReverse)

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

func sortFiles(files []models.FileInfo, mode string, reverse bool) {
	if mode == "" {
		mode = "name"
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		var res bool
		switch mode {
		case "size":
			res = files[i].Size > files[j].Size
		case "time":
			res = files[i].ModTime.After(files[j].ModTime)
		case "ext":
			extI := strings.ToLower(filepath.Ext(files[i].Name))
			extJ := strings.ToLower(filepath.Ext(files[j].Name))
			if extI == extJ {
				res = strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
			} else {
				res = extI < extJ
			}
		default: // "name"
			res = strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
		}
		if reverse {
			return !res
		}
		return res
	})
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

func (a *App) updateFavouritesFilter() {
	a.state.FavouritesFiltered = filterList(a.state.Favourites, a.state.FavouritesQuery)
	if a.state.FavCursor >= len(a.favouritesView()) {
		a.state.FavCursor = len(a.favouritesView()) - 1
	}
	if a.state.FavCursor < 0 {
		a.state.FavCursor = 0
	}
}

func (a *App) updateMountsFilter() {
	a.state.MountsFiltered = filterList(a.state.Mounts, a.state.MountsQuery)
	if a.state.MountCursor >= len(a.mountsView()) {
		a.state.MountCursor = len(a.mountsView()) - 1
	}
	if a.state.MountCursor < 0 {
		a.state.MountCursor = 0
	}
}

func (a *App) favouritesView() []string {
	if a.state.FavouritesSearch || a.state.FavouritesQuery != "" {
		return a.state.FavouritesFiltered
	}
	return a.state.Favourites
}

func (a *App) mountsView() []string {
	if a.state.MountsSearch || a.state.MountsQuery != "" {
		return a.state.MountsFiltered
	}
	return a.state.Mounts
}

func (a *App) updateMacroPlayResults() {
	if a.macroStore == nil {
		return
	}
	macros := a.macroStore.ListMacros()
	var names []string
	for _, m := range macros {
		names = append(names, m.Name)
	}
	if a.state.MacroPlayQuery == "" {
		a.state.MacroPlayResults = names
	} else {
		// Just a simple fuzzy search or substring match
		var filtered []string
		q := strings.ToLower(a.state.MacroPlayQuery)
		for _, name := range names {
			if strings.Contains(strings.ToLower(name), q) {
				filtered = append(filtered, name)
			}
		}
		a.state.MacroPlayResults = filtered
	}
	if a.state.MacroPlayCursor >= len(a.state.MacroPlayResults) {
		a.state.MacroPlayCursor = len(a.state.MacroPlayResults) - 1
		if a.state.MacroPlayCursor < 0 {
			a.state.MacroPlayCursor = 0
		}
	}
}

func filterList(items []string, query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return append([]string(nil), items...)
	}
	filtered := make([]string, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item), query) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func indexOfString(items []string, value string) int {
	for i, item := range items {
		if item == value {
			return i
		}
	}
	return -1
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
	a.state.MountsQuery = ""
	a.state.MountsSearch = false
	a.updateMountsFilter()
	a.state.Mode = models.ModeMounts
	return nil
}

func (a *App) saveFavourites() {
	if !a.configWritable || a.configPath == "" {
		return
	}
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
	_ = cfg.SaveSettings(configPath)
}

func (a *App) doPaste(action string) tea.Cmd {
	a.state.Mode = models.ModeNormal
	a.lastPasteAction = action
	a.lastFileAction = func() tea.Cmd { return a.doPaste(action) }
	items := make([]jobItem, 0, len(a.state.Staged))
	for src := range a.state.Staged {
		dest := filepath.Join(a.state.Cwd, filepath.Base(src))
		if src == dest {
			continue
		}
		items = append(items, jobItem{src: src, dst: dest})
	}

	if len(items) == 0 {
		a.state.Message = "Nothing to paste"
		return nil
	}
	start := func() tea.Cmd {
		if a.extensions == nil {
			job, cmd := startJobWithTargets(action, items, fileOpOptionsFromConfig(a.fileOps))
			if job == nil || cmd == nil {
				a.state.Message = "Nothing to paste"
				return nil
			}
			a.state.Jobs = append(a.state.Jobs, job)
			a.state.Staged = make(map[string]bool)
			return cmd
		}
		payload := map[string]any{"event": "before-copy", "cwd": a.state.Cwd, "action": action, "item_count": len(items)}
		return a.extensions.requestBeforeCopy(action, items, fileOpOptionsFromConfig(a.fileOps), payload)
	}
	return a.confirmOverwrite(action, items, fileOpOptionsFromConfig(a.fileOps), start)
}

func (a *App) confirmOverwrite(action string, items []jobItem, opts FileOpOptions, start func() tea.Cmd) tea.Cmd {
	if opts.DryRun || opts.ConflictPolicy != fs.ConflictOverwrite {
		return start()
	}
	existing := existingTargets(items)
	if len(existing) == 0 {
		return start()
	}
	prompt := fmt.Sprintf("Overwrite %d existing item(s) for %s?", len(existing), action)
	a.setConfirmation(prompt, models.ConfirmTierLow, "", func() error {
		a.confirmCmd = start()
		return nil
	})
	return nil
}

func existingTargets(items []jobItem) []string {
	conflicts := make([]string, 0)
	for _, item := range items {
		if item.dst == "" {
			continue
		}
		if _, err := os.Lstat(item.dst); err == nil {
			conflicts = append(conflicts, item.dst)
		}
	}
	return conflicts
}

func (a *App) deleteSelectedToTrash() tea.Cmd {
	if len(a.state.Files) == 0 || a.state.Cursor >= len(a.state.Files) {
		return nil
	}
	f := a.state.Files[a.state.Cursor]
	target := filepath.Join(a.state.Cwd, f.Name)
	a.setConfirmation(fmt.Sprintf("Move %s to trash?", filepath.Base(target)), models.ConfirmTierLow, "", func() error {
		return fs.Delete(target)
	})
	return nil
}

func (a *App) startPreviewUpdate() tea.Cmd {
	if a.previewCtxCancel != nil {
		a.previewCtxCancel()
	}

	a.previewSeq++
	ctx, cancel := context.WithCancel(context.Background())
	a.previewCtxCancel = cancel

	return a.updatePreview(ctx, a.previewSeq)
}

func (a *App) View() string {
	if a.showKeyHelp {
		return renderKeyHelpOverlay(a.state, a.hints, a.leaderAction)
	}

	base := renderMillerLayout(a.state, a.hints)

	// Render mode-specific overlays
	switch a.state.Mode {
	case models.ModeCommandPalette:
		return lipgloss.JoinVertical(lipgloss.Top, base, renderCommandPaletteOverlay(a.state, a.hints))
	case models.ModeMacroRecord:
		return lipgloss.JoinVertical(lipgloss.Top, base, renderMacroRecordingPrompt(a.state))
	case models.ModeMacroPlay:
		return lipgloss.JoinVertical(lipgloss.Top, base, renderMacroPlayOverlay(a.state, a.hints))
	}

	return base
}

func (a *App) goUpDir() (tea.Model, tea.Cmd) {
	parent := filepath.Dir(a.state.Cwd)
	if parent == a.state.Cwd {
		return a, nil // Already at root
	}
	a.history = append(a.history, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})
	a.clearForwardHistory()

	files, err := fs.ListDir(parent)
	if err != nil {
		return a, nil // TODO: handle error
	}

	currentDirName := filepath.Base(a.state.Cwd)

	a.state.Cwd = parent
	a.state.AllFiles = files
	a.applySearch()

	// Try to find the directory we just left in the filtered/sorted list
	newCursor := 0
	for i, f := range a.state.Files {
		if f.Name == currentDirName {
			newCursor = i
			break
		}
	}

	a.state.Cursor = newCursor
	if len(a.state.Files) == 0 {
		a.state.Cursor = 0
	} else if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}
	a.state.IsGitRepo = isGitRepo(parent)
	a.state.GitStatus = fs.GetGitStatus(parent)
	a.state.GitIgnored = nil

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

	if a.state.Cursor < 0 || a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = 0 // Recover from invalid state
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
	a.clearForwardHistory()

	a.state.Cwd = newPath
	a.state.AllFiles = files
	a.state.Search = "" // clear search on entering a new dir
	a.applySearch()
	a.state.Cursor = 0
	a.state.Offset = 0
	a.state.IsGitRepo = isGitRepo(newPath)
	a.state.GitStatus = fs.GetGitStatus(newPath)
	a.state.GitIgnored = nil

	if a.extensions != nil {
		payload := map[string]any{"event": "on-enter-dir", "cwd": a.state.Cwd, "path": newPath, "name": selected.Name}
		return a, tea.Batch(a.triggerDebouncedPreview(), a.extensions.notify("on-enter-dir", payload))
	}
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

func (a *App) updatePreview(ctx context.Context, token int64) tea.Cmd {
	var cmds []tea.Cmd

	// Async UI state for carousel
	cmds = append(cmds, a.updateCarouselCmd(token))

	// Clear error state
	a.state.PreviewImageError = ""
	a.state.PreviewDiffText = ""

	kittenPath := getKittenPath()
	// Only clear if we previously had an image
	if a.wasImage {
		cmds = append(cmds, clearPreviewCmd(ctx, kittenPath, token))
		a.wasImage = false
	}

	selectedFile := ""
	if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
		selectedFile = a.state.Files[a.state.Cursor].Name
	}
	if a.state.IsGitRepo {
		cmds = append(cmds, fetchGitStatusCmd(a.state.Cwd, selectedFile, a.state.GitStatus, token))
	}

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

	if !a.state.ShowPreview || len(a.state.Files) == 0 || a.state.Cursor >= len(a.state.Files) {
		return tea.Batch(cmds...)
	}

	file := a.state.Files[a.state.Cursor]
	if file.IsDir {
		return tea.Batch(cmds...)
	}
	if a.extensions != nil {
		if providerCmd := a.extensions.previewCmd(a.state.Cwd, file.Name, token); providerCmd != nil {
			cmds = append(cmds, providerCmd)
			return tea.Batch(cmds...)
		}
	}

	ext := strings.ToLower(filepath.Ext(file.Name))
	isImage := false
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".svg":
		isImage = true
	}

	if !isImage || file.IsDir {
		return tea.Batch(cmds...)
	}

	previewPath := filepath.Join(a.state.Cwd, file.Name)
	cmds = append(cmds, func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		
		kittenPath := getKittenPath()
		if kittenPath != "" {
			x := parentOuterWidth + currentOuterWidth + 1
			y := pathRowOuterHeight + 1
			
			// Kitty needs space left for borders. The bounds inside the preview box:
			w := previewWidth - 2
			h := boxHeight
			if w > 0 && h > 0 {
				placeArg := fmt.Sprintf("%dx%d@%dx%d", w, h, x, y)
				previewCmd := exec.CommandContext(ctx, kittenPath, "icat", "--transfer-mode=memory", "--place", placeArg, previewPath)
				previewCmd.Stdout = os.Stdout
				if err := previewCmd.Run(); err == nil {
					return PreviewImageMsg{Token: token}
				}
			}
		}

		infoText, err := renderImagePreviewText(previewPath, previewWidth, boxHeight)
		if err != nil {
			return PreviewErrorMsg{Token: token, Err: err}
		}
		return PreviewDiffMsg{Token: token, Diff: infoText}
	})

	return tea.Batch(cmds...)
}

func renderImagePreviewText(path string, width int, height int) (string, error) {
	if chafaPath, err := exec.LookPath("chafa"); err == nil && chafaPath != "" {
		sizeArg := fmt.Sprintf("%dx%d", width, height)
		cmd := exec.Command(chafaPath, "-s", sizeArg, path)
		out, err := cmd.Output()
		if err == nil && len(out) > 0 {
			return string(out), nil
		}
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	cfg, format, err := image.DecodeConfig(f)
	info, statErr := f.Stat()

	var b strings.Builder
	b.WriteString(fmt.Sprintf("🖼️  Image File: %s\n\n", filepath.Base(path)))
	if err == nil {
		b.WriteString(fmt.Sprintf("Format:      %s\n", strings.ToUpper(format)))
		b.WriteString(fmt.Sprintf("Dimensions:  %d x %d pixels\n", cfg.Width, cfg.Height))
	} else {
		b.WriteString(fmt.Sprintf("Format:      %s\n", strings.TrimPrefix(filepath.Ext(path), ".")))
	}
	if statErr == nil {
		b.WriteString(fmt.Sprintf("Size:        %d bytes (%s)\n", info.Size(), formatSize(info.Size())))
		b.WriteString(fmt.Sprintf("Modified:    %s\n", info.ModTime().Format("2006-01-02 15:04:05")))
	}
	return b.String(), nil
}

func (a *App) handleVimNormalMode(msg tea.KeyMsg, count int, pageSize int) (tea.Model, tea.Cmd) {
	keyStr := msg.String()

	// If pending key sequence exists
	if a.state.PendingKey != "" {
		pending := a.state.PendingKey
		a.state.PendingKey = "" // reset
		switch pending {
		case "g":
			switch keyStr {
			case "g":
				a.state.Cursor = 0
				a.state.Offset = 0
				return a, a.triggerDebouncedPreview()
			case "h":
				if home, err := os.UserHomeDir(); err == nil {
					return a.changeDirTo(home)
				}
			case "r", "/":
				return a.changeDirTo("/")
			case "R":
				if a.state.IsGitRepo {
					if snapshot := fs.GetGitStatusSnapshot(a.state.Cwd); snapshot.RepoRoot != "" {
						return a.changeDirTo(snapshot.RepoRoot)
					}
				}
			}
			return a, nil
		case "y":
			switch keyStr {
			case "y":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					absPath := filepath.Join(a.state.Cwd, f.Name)
					a.state.Staged[absPath] = true
					a.lastPasteAction = "copy"
					a.state.Message = "Yanked (staged) " + f.Name
				}
			case "p":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					relPath := filepath.Join(a.state.Cwd, f.Name)
					a.state.Message = "Path: " + relPath
				}
			case "n":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					a.state.Message = "Name: " + f.Name
				}
			}
			return a, nil
		case "d":
			switch keyStr {
			case "d":
				if len(a.state.Files) > 0 {
					deleteCmd := a.deleteSelectedToTrash()
					a.lastFileAction = a.deleteSelectedToTrash
					return a, deleteCmd
				}
			case "D":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					target := filepath.Join(a.state.Cwd, f.Name)
					a.setConfirmation(fmt.Sprintf("Permanently delete %s?", filepath.Base(target)), models.ConfirmTierHigh, "DELETE", func() error {
						return fs.PermanentDelete(target)
					})
					return a, nil
				}
			}
			return a, nil
		case "c":
			if keyStr == "w" && len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
				a.state.Mode = models.ModeRename
				a.state.RenameInput = a.state.Files[a.state.Cursor].Name
				return a, nil
			}
			return a, nil
		case "z":
			switch keyStr {
			case "h", "a":
				a.state.ShowHidden = !a.state.ShowHidden
				a.applySearch()
				return a, a.triggerDebouncedPreview()
			case "p":
				a.state.ShowPreview = !a.state.ShowPreview
				return a, a.triggerDebouncedPreview()
			}
			return a, nil
		case "s":
			switch keyStr {
			case "n":
				a.state.SortMode = "name"
				a.applySearch()
			case "s":
				a.state.SortMode = "size"
				a.applySearch()
			case "m":
				a.state.SortMode = "time"
				a.applySearch()
			case "e":
				a.state.SortMode = "ext"
				a.applySearch()
			case "r":
				a.state.SortReverse = !a.state.SortReverse
				a.applySearch()
			}
			return a, a.triggerDebouncedPreview()
		}
	}

	switch keyStr {
	case "g":
		a.state.PendingKey = "g"
		a.state.Message = "[g] g:top h:home r:root R:git-root"
		return a, nil
	case "y":
		a.state.PendingKey = "y"
		a.state.Message = "[y] y:copy p:path n:name"
		return a, nil
	case "d":
		a.state.PendingKey = "d"
		a.state.Message = "[d] d:trash D:perm-delete"
		return a, nil
	case "c":
		a.state.PendingKey = "c"
		a.state.Message = "[c] w:rename"
		return a, nil
	case "z":
		a.state.PendingKey = "z"
		a.state.Message = "[z] h:hidden p:preview"
		return a, nil
	case "s":
		a.state.PendingKey = "s"
		a.state.Message = "[s] n:name s:size m:time e:ext r:reverse"
		return a, nil
	case "G":
		if len(a.state.Files) > 0 {
			a.state.Cursor = len(a.state.Files) - 1
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
			return a, a.triggerDebouncedPreview()
		}
	case "H":
		if len(a.state.Files) > 0 {
			a.state.Cursor = a.state.Offset
			return a, a.triggerDebouncedPreview()
		}
	case "M":
		if len(a.state.Files) > 0 {
			a.state.Cursor = min(len(a.state.Files)-1, a.state.Offset+pageSize/2)
			return a, a.triggerDebouncedPreview()
		}
	case "L":
		if len(a.state.Files) > 0 {
			a.state.Cursor = min(len(a.state.Files)-1, a.state.Offset+pageSize-1)
			return a, a.triggerDebouncedPreview()
		}
	case "ctrl+u":
		moved := false
		step := max(1, pageSize/2) * count
		if a.state.Cursor > 0 {
			a.state.Cursor = max(0, a.state.Cursor-step)
			moved = true
			if a.state.Cursor < a.state.Offset {
				a.state.Offset = a.state.Cursor
			}
		}
		if moved {
			return a, a.triggerDebouncedPreview()
		}
	case "ctrl+d":
		moved := false
		step := max(1, pageSize/2) * count
		if a.state.Cursor < len(a.state.Files)-1 {
			a.state.Cursor = min(len(a.state.Files)-1, a.state.Cursor+step)
			moved = true
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
		}
		if moved {
			return a, a.triggerDebouncedPreview()
		}
	case "ctrl+b", "pageup":
		moved := false
		step := max(1, pageSize) * count
		if a.state.Cursor > 0 {
			a.state.Cursor = max(0, a.state.Cursor-step)
			moved = true
			if a.state.Cursor < a.state.Offset {
				a.state.Offset = a.state.Cursor
			}
		}
		if moved {
			return a, a.triggerDebouncedPreview()
		}
	case "ctrl+f", "pagedown":
		moved := false
		step := max(1, pageSize) * count
		if a.state.Cursor < len(a.state.Files)-1 {
			a.state.Cursor = min(len(a.state.Files)-1, a.state.Cursor+step)
			moved = true
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
		}
		if moved {
			return a, a.triggerDebouncedPreview()
		}
	case "v", "V":
		a.state.Mode = models.ModeVisual
		a.state.VisualAnchor = a.state.Cursor
		a.state.Message = "Visual mode: select range with j/k, space stage, y copy, d trash"
		return a, nil
	case "r":
		if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
			a.state.Mode = models.ModeRename
			a.state.RenameInput = a.state.Files[a.state.Cursor].Name
			return a, nil
		}
	case "P":
		a.state.ShowPreview = !a.state.ShowPreview
		return a, a.triggerDebouncedPreview()
	case "n":
		if len(a.state.Search) > 1 {
			pattern := strings.ToLower(a.state.Search[1:])
			for i := a.state.Cursor + 1; i < len(a.state.Files); i++ {
				if strings.Contains(strings.ToLower(a.state.Files[i].Name), pattern) {
					a.state.Cursor = i
					if a.state.Cursor >= a.state.Offset+pageSize {
						a.state.Offset = a.state.Cursor - pageSize + 1
					}
					return a, a.triggerDebouncedPreview()
				}
			}
		}
	case "N":
		if len(a.state.Search) > 1 {
			pattern := strings.ToLower(a.state.Search[1:])
			for i := a.state.Cursor - 1; i >= 0; i-- {
				if strings.Contains(strings.ToLower(a.state.Files[i].Name), pattern) {
					a.state.Cursor = i
					if a.state.Cursor < a.state.Offset {
						a.state.Offset = a.state.Cursor
					}
					return a, a.triggerDebouncedPreview()
				}
			}
		}
	}

	return nil, nil
}

func (a *App) handleVimVisualMode(msg tea.KeyMsg, count int, pageSize int) (tea.Model, tea.Cmd) {
	keyStr := msg.String()

	switch keyStr {
	case "esc", "v", "V":
		a.state.Mode = models.ModeNormal
		a.state.Message = "Visual mode canceled"
		return a, nil

	case "j", "down":
		for i := 0; i < count && a.state.Cursor < len(a.state.Files)-1; i++ {
			a.state.Cursor++
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
		}
		return a, a.triggerDebouncedPreview()

	case "k", "up":
		for i := 0; i < count && a.state.Cursor > 0; i++ {
			a.state.Cursor--
			if a.state.Cursor < a.state.Offset {
				a.state.Offset = a.state.Cursor
			}
		}
		return a, a.triggerDebouncedPreview()

	case "g":
		a.state.Cursor = 0
		a.state.Offset = 0
		return a, a.triggerDebouncedPreview()

	case "G":
		if len(a.state.Files) > 0 {
			a.state.Cursor = len(a.state.Files) - 1
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
			return a, a.triggerDebouncedPreview()
		}

	case " ", "space":
		start := min(a.state.VisualAnchor, a.state.Cursor)
		end := max(a.state.VisualAnchor, a.state.Cursor)
		countStaged := 0
		for i := start; i <= end && i < len(a.state.Files); i++ {
			absPath := filepath.Join(a.state.Cwd, a.state.Files[i].Name)
			if a.state.Staged[absPath] {
				delete(a.state.Staged, absPath)
			} else {
				a.state.Staged[absPath] = true
				countStaged++
			}
		}
		a.state.Mode = models.ModeNormal
		a.state.Message = fmt.Sprintf("Toggled staging for %d items", end-start+1)
		return a, nil

	case "y":
		start := min(a.state.VisualAnchor, a.state.Cursor)
		end := max(a.state.VisualAnchor, a.state.Cursor)
		for i := start; i <= end && i < len(a.state.Files); i++ {
			absPath := filepath.Join(a.state.Cwd, a.state.Files[i].Name)
			a.state.Staged[absPath] = true
		}
		a.lastPasteAction = "copy"
		a.state.Mode = models.ModeNormal
		a.state.Message = fmt.Sprintf("Yanked (staged) %d items", end-start+1)
		return a, nil

	case "d":
		start := min(a.state.VisualAnchor, a.state.Cursor)
		end := max(a.state.VisualAnchor, a.state.Cursor)
		var targets []string
		for i := start; i <= end && i < len(a.state.Files); i++ {
			targets = append(targets, filepath.Join(a.state.Cwd, a.state.Files[i].Name))
		}
		a.state.Mode = models.ModeNormal
		if len(targets) > 0 {
			a.setConfirmation(fmt.Sprintf("Move %d visual selection items to trash?", len(targets)), models.ConfirmTierLow, "", func() error {
				for _, t := range targets {
					_ = fs.Delete(t)
				}
				return nil
			})
			return a, nil
		}
	}

	return a, nil
}

func (a *App) handleVimRenameMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.state.Mode = models.ModeNormal
		a.state.RenameInput = ""
		return a, nil

	case "enter":
		if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
			oldName := a.state.Files[a.state.Cursor].Name
			newName := strings.TrimSpace(a.state.RenameInput)
			a.state.Mode = models.ModeNormal
			a.state.RenameInput = ""
			if newName != "" && newName != oldName {
				src := filepath.Join(a.state.Cwd, oldName)
				err := fs.Rename(src, newName)
				if err != nil {
					a.state.Message = "Rename failed: " + err.Error()
					return a, nil
				}
				a.state.Message = fmt.Sprintf("Renamed %s to %s", oldName, newName)
				a.state.PendingSelect = newName
				return a, a.reloadDir()
			}
		}
		a.state.Mode = models.ModeNormal
		return a, nil

	case "backspace":
		if len(a.state.RenameInput) > 0 {
			a.state.RenameInput = a.state.RenameInput[:len(a.state.RenameInput)-1]
		}
		return a, nil

	default:
		if len(msg.String()) == 1 {
			a.state.RenameInput += msg.String()
		}
		return a, nil
	}
}

func (a *App) changeDirTo(target string) (tea.Model, tea.Cmd) {
	cleanTarget := filepath.Clean(target)
	files, err := fs.ListDir(cleanTarget)
	if err != nil {
		a.state.Message = err.Error()
		return a, nil
	}
	a.history = append(a.history, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})
	a.clearForwardHistory()

	a.state.Cwd = cleanTarget
	a.state.AllFiles = files
	a.state.Search = ""
	a.applySearch()
	a.state.Cursor = 0
	a.state.Offset = 0
	a.state.IsGitRepo = isGitRepo(cleanTarget)
	a.state.GitStatus = fs.GetGitStatus(cleanTarget)
	a.state.GitIgnored = nil

	return a, a.triggerDebouncedPreview()
}

