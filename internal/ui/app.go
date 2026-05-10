package ui

import (
	"context"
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
	// // m.updateCarousel() removed, done via Init removed, done via Init
	return tea.NewProgram(m), nil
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

	case tea.WindowSizeMsg:
		a.state.Width = msg.Width
		a.state.Height = msg.Height
		return a, a.triggerDebouncedPreview() // Update preview on resize

	case tea.KeyMsg:
		if a.state.ConfirmAction != "" {
			if a.state.ConfirmRequired != "" {
				switch msg.String() {
				case "esc":
					a.state.Message = "Canceled"
					a.state.ConfirmAction = ""
					a.state.ConfirmDestructor = nil
					a.state.ConfirmInput = ""
					a.state.ConfirmRequired = ""
					a.state.ConfirmTier = models.ConfirmTierLow
					a.state.Mode = models.ModeNormal
					return a, nil
				case "backspace":
					if len(a.state.ConfirmInput) > 0 {
						a.state.ConfirmInput = a.state.ConfirmInput[:len(a.state.ConfirmInput)-1]
					}
					return a, nil
				case "enter":
					if strings.EqualFold(strings.TrimSpace(a.state.ConfirmInput), a.state.ConfirmRequired) {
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
						return a, a.reloadDir()
					}
					a.state.Message = "Type the confirmation text exactly"
					return a, nil
				default:
					if len(msg.String()) == 1 {
						a.state.ConfirmInput += msg.String()
					}
				}
				return a, nil
			}
			switch msg.String() {
			case "y", "Y":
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
			case "n", "N", "esc", "enter":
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
		case models.ModeNormal:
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
			case key.Matches(msg, a.keys.Paste):
				if len(a.state.Staged) > 0 {
					a.state.Mode = models.ModePastePrompt
					return a, nil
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
				return a, nil
			case key.Matches(msg, a.keys.Up):
				for i := 0; i < count && a.state.FavCursor > 0; i++ {
					a.state.FavCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				for i := 0; i < count && a.state.FavCursor < len(a.state.Favourites)-1; i++ {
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
					a.clearForwardHistory()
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
				for i := 0; i < count && a.state.MountCursor > 0; i++ {
					a.state.MountCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down):
				for i := 0; i < count && a.state.MountCursor < len(a.state.Mounts)-1; i++ {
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
			}

		case models.ModeFZF:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.FzfQuery = ""
				a.state.FzfResults = nil
			case key.Matches(msg, a.keys.Up):
				for i := 0; i < count && a.state.FzfCursor > 0; i++ {
					a.state.FzfCursor--
				}
			case key.Matches(msg, a.keys.Down):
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
	}

	return base
}

func (a *App) goBack() (tea.Model, tea.Cmd) {
	parent := filepath.Dir(a.state.Cwd)
	if parent == a.state.Cwd {
		return a, nil // Already at root
	}
	a.forwardHistory = append(a.forwardHistory, HistoryItem{Cwd: a.state.Cwd, Cursor: a.state.Cursor})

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
	if kittenPath == "" {
		return tea.Batch(cmds...)
	}

	previewPath := filepath.Join(a.state.Cwd, file.Name)
	if ext == ".svg" {
		if raster := rasterizeSvg(previewPath); raster != "" {
			previewPath = raster
		}
	}
	a.wasImage = true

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
		if ctx.Err() != nil {
			return nil
		}
		if kittenPath == "" {
			if isImage && !file.IsDir {
				return PreviewErrorMsg{Token: token, Err: fmt.Errorf("kitten not found")}
			}
			return nil
		}

		cmd := exec.CommandContext(ctx, kittenPath, "icat", "--transfer-mode=file", "--place", placeArg, "--align", "left", previewPath)
		cmd.Stdout = os.Stdout
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			if ctx.Err() != nil {
				return nil
			}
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
