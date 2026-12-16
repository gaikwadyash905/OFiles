package ui

import (
	"cmp"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"sync"

	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/search"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

type HistoryItem struct {
	Cwd      string
	Cursor   int
	Selected string
	Search   string
	Offset   int
}

type PasteDoneMsg struct {
	Err    error
	Action string
	Count  int
	Items  []jobItem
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
	Sequence uint64
	Command  string
	Output   string
	Err      error
}

type externalToolDoneMsg struct {
	Program string
	Err     error
}

type interactiveShellDoneMsg struct {
	Err error
}

type externalOpenDoneMsg struct {
	Program string
	Err     error
}

type permissionsChangedMsg struct {
	Mode    os.FileMode
	Changes []permissionChangeResult
}

type permissionChangeResult struct {
	Path         string
	PreviousMode os.FileMode
	Identity     fileIdentity
	Err          error
}

type shellCommandTask struct {
	cancel context.CancelFunc
	done   <-chan struct{}
}

type debouncePreviewMsg struct {
	id int
}

func (a *App) triggerDebouncedPreview() tea.Cmd {
	a.previewId++
	if a.previewCtxCancel != nil {
		a.previewCtxCancel()
		a.previewCtxCancel = nil
	}
	// Invalidate messages from the previous selection immediately, during the
	// debounce window, so old text or Git diffs cannot flash under the new file.
	a.previewSeq++
	a.state.PreviewDiffText = ""
	a.state.PreviewImageError = ""
	a.state.PreviewOffset = 0
	currentId := a.previewId
	return tea.Tick(time.Millisecond*150, func(_ time.Time) tea.Msg {
		return debouncePreviewMsg{id: currentId}
	})
}

// GetChosenPaths returns the chosen paths if opened in chooser mode
func (a *App) GetChosenPaths() []string {
	return a.state.ChosenPaths
}

// Shutdown cancels process-owned work and waits for background file jobs to
// leave their cleanup paths before the CLI process exits.
func (a *App) Shutdown() {
	if a == nil {
		return
	}
	for _, cancel := range []context.CancelFunc{a.previewCtxCancel, a.fzfScanCancel, a.pastePlanCancel, a.overwriteCancel, a.clipboardCancel} {
		if cancel != nil {
			cancel()
		}
	}
	shellTasks := make([]shellCommandTask, 0, len(a.shellCommands))
	for _, task := range a.shellCommands {
		task.cancel()
		shellTasks = append(shellTasks, task)
	}
	for _, job := range a.state.Jobs {
		if job != nil && job.Cancel != nil {
			job.Cancel()
		}
	}
	for _, task := range shellTasks {
		<-task.done
	}
	for _, job := range a.state.Jobs {
		if job != nil && job.Done != nil {
			<-job.Done
		}
	}
	if a.undoJournalLock != nil {
		_ = unlockCheckpointFile(a.undoJournalLock)
		_ = a.undoJournalLock.Close()
		a.undoJournalLock = nil
	}
	if a.commandHistoryLock != nil {
		_ = unlockCheckpointFile(a.commandHistoryLock)
		_ = a.commandHistoryLock.Close()
		a.commandHistoryLock = nil
	}
}

func (a *App) requestQuit() tea.Cmd {
	active := make([]*models.Job, 0)
	for _, job := range a.state.Jobs {
		if job != nil && (job.Status == models.JobStatusRunning || job.Status == models.JobStatusCanceling) {
			active = append(active, job)
		}
	}
	if len(active) == 0 {
		return tea.Quit
	}
	a.setConfirmation(fmt.Sprintf("Cancel %d active job(s) and quit?", len(active)), models.ConfirmTierLow, "", func() error {
		for _, job := range active {
			if job.Cancel != nil {
				job.Cancel()
			}
		}
		a.confirmCmd = tea.Quit
		return nil
	})
	return nil
}

type App struct {
	reloadSequence        uint64
	allFilesSorted        bool
	allFilesSortMode      string
	allFilesReversed      bool
	allFilesSearchNames   []string
	pendingNavigation     bool
	overwriteSequence     uint64
	overwriteCancel       context.CancelFunc
	pastePlanSequence     uint64
	pastePlanCancel       context.CancelFunc
	state                 models.UIState
	history               []HistoryItem
	forwardHistory        []HistoryItem
	previousDirectory     string
	keys                  KeyMap
	hints                 KeyHints
	previewId             int
	previewSeq            int64
	previewCtx            context.Context
	previewCtxCancel      context.CancelFunc
	countBuffer           string
	leaderActive          bool
	leaderAction          string
	showKeyHelp           bool
	localMarks            map[string]models.NavMark
	globalMarks           map[string]models.NavMark
	lastCommand           string
	lastFileAction        func() tea.Cmd
	lastPasteAction       string
	confirmCmd            tea.Cmd
	wasImage              bool
	configPath            string
	configWritable        bool
	fileOps               config.FileOpsConfig
	commandAliases        map[string]string
	extensions            *extensionSurface
	macroStore            *MacroStore
	macroPlayQueue        []string
	uiScale               int
	fzfRoot               string
	fzfPaths              []string
	fzfIndex              *search.FuzzyIndex
	fzfScanSequence       uint64
	fzfScanCancel         context.CancelFunc
	retryJobs             map[string][]jobItem
	shellSequence         uint64
	shellCommands         map[uint64]shellCommandTask
	clipboardSequence     uint64
	clipboardCancel       context.CancelFunc
	undoHistory           []undoRecord
	undoSequence          uint64
	undoPendingID         uint64
	undoJournalPath       string
	undoJournalLock       *os.File
	commandHistoryPath    string
	commandHistoryLock    *os.File
	commandHistoryDraft   string
	commandHistoryPrefix  string
	configReloadSequence  uint64
	showIconsAllowed      bool
	quietModeOverride     bool
	noNoiseModeOverride   bool
	minimalChromeOverride bool
}

const maxCommandHistory = 100

type AppOptions struct {
	ConfigPath         string
	UseConfig          bool
	ShowIcons          bool
	Deterministic      bool
	QuietMode          bool
	NoNoiseMode        bool
	MinimalChrome      bool
	ChooseFile         bool
	ChooseDir          bool
	ChooseMulti        bool
	InitialSelect      string
	UndoJournalPath    string
	CommandHistoryPath string
}

func NewApp(startDir string, opts AppOptions) (*tea.Program, error) {
	m, err := newAppModelWithListing(startDir, opts, false)
	if err != nil {
		return nil, err
	}
	return tea.NewProgram(m, tea.WithOutput(os.Stderr)), nil
}

func newAppModel(startDir string, opts AppOptions) (*App, error) {
	return newAppModelWithListing(startDir, opts, true)
}

func newAppModelWithListing(startDir string, opts AppOptions, loadListing bool) (*App, error) {
	startDir, err := filepath.Abs(startDir)
	if err != nil {
		return nil, err
	}
	var files []models.FileInfo
	if loadListing {
		files, err = fs.ListDir(startDir)
		if err != nil {
			return nil, err
		}
	} else {
		info, statErr := os.Stat(startDir)
		if statErr != nil {
			return nil, statErr
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("not a directory: %s", startDir)
		}
	}

	configPath := opts.ConfigPath
	if configPath == "" {
		configPath, _ = config.DefaultPath()
		if configPath == "" {
			configPath = "config/default.json"
		}
	}

	var cfg *config.Config
	var configLoadWarning string
	if opts.UseConfig {
		var loadErr error
		cfg, loadErr = config.LoadOrDefault(configPath)
		if loadErr != nil {
			cfg = config.Default()
			configLoadWarning = "Settings could not be loaded; using defaults: " + loadErr.Error()
		}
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
	showIconsAllowed := opts.ShowIcons
	showIcons := opts.ShowIcons && !cfg.NoIcons

	m := &App{
		state: models.UIState{
			Cwd:             startDir,
			AllFiles:        files,
			Files:           files,
			Cursor:          0,
			Mode:            models.ModeNormal,
			Staged:          make(map[string]bool),
			ShowPreviewText: cfg.ShowPreviewText,
			ShowPreview:     cfg.ShowPreview,
			SortMode:        cfg.SortMode,
			SortReverse:     cfg.SortReverse,
			ShowHidden:      cfg.ShowHidden,
			ShowSizes:       cfg.ShowSizes,
			ShowIcons:       showIcons,
			QuietMode:       opts.QuietMode || cfg.QuietMode,
			NoNoiseMode:     opts.NoNoiseMode || cfg.NoNoiseMode,
			MinimalChrome:   opts.MinimalChrome || cfg.MinimalChrome,
			LayoutRatios: models.LayoutRatios{
				Parent: cfg.Layout.Parent, Current: cfg.Layout.Current, Preview: cfg.Layout.Preview,
			},
			Favourites:       cfg.Favourites,
			LoadingDirectory: !loadListing,
			ChooseFile:       opts.ChooseFile,
			ChooseDir:        opts.ChooseDir,
			ChooseMulti:      opts.ChooseMulti,
		},
		allFilesSorted:        loadListing,
		history:               make([]HistoryItem, 0),
		forwardHistory:        make([]HistoryItem, 0),
		keys:                  LoadKeyMap(cfg.Keymap),
		hints:                 LoadKeyHints(cfg.Keymap),
		localMarks:            make(map[string]models.NavMark),
		globalMarks:           make(map[string]models.NavMark),
		configPath:            configPath,
		configWritable:        opts.UseConfig,
		showIconsAllowed:      showIconsAllowed,
		quietModeOverride:     opts.QuietMode,
		noNoiseModeOverride:   opts.NoNoiseMode,
		minimalChromeOverride: opts.MinimalChrome,
		fileOps:               cfg.FileOps,
		commandAliases:        cloneStringMap(cfg.CommandAliases),
		extensions:            newExtensionSurface(cfg),
		macroPlayQueue:        make([]string, 0),
		retryJobs:             make(map[string][]jobItem),
		undoHistory:           make([]undoRecord, 0),
		undoJournalPath:       opts.UndoJournalPath,
	}
	if m.undoJournalPath == "" {
		if userConfigDir, pathErr := os.UserConfigDir(); pathErr == nil {
			m.undoJournalPath = filepath.Join(userConfigDir, "ofiles", "undo.json")
		}
	}
	if m.undoJournalPath != "" {
		m.undoJournalLock, err = acquireUndoJournalLease(m.undoJournalPath)
		if err != nil {
			m.undoJournalPath = ""
			m.state.Message = "Persistent undo disabled: " + err.Error()
			err = nil
		} else {
			var sequence uint64
			m.undoHistory, sequence, err = loadUndoJournal(m.undoJournalPath)
			m.undoSequence = sequence
		}
		if err != nil {
			m.undoHistory = make([]undoRecord, 0)
			m.state.Message = "Undo history could not be loaded: " + err.Error()
		}
	}
	if opts.CommandHistoryPath != "" {
		m.commandHistoryPath = opts.CommandHistoryPath
	} else if opts.UseConfig {
		if userConfigDir, pathErr := os.UserConfigDir(); pathErr == nil {
			m.commandHistoryPath = filepath.Join(userConfigDir, "ofiles", "command-history.json")
		}
	}
	if m.commandHistoryPath != "" {
		m.commandHistoryLock, err = acquirePersistentFileLease(m.commandHistoryPath, "command history")
		if err != nil {
			m.commandHistoryPath = ""
			m.state.Message = strings.TrimSpace(m.state.Message + " · Command history is session-only: " + err.Error())
		} else {
			var saved savedCommandHistory
			saved, err = loadSavedCommandHistory(m.commandHistoryPath)
			if err != nil {
				m.state.CommandHistory = nil
				m.state.Message = strings.TrimSpace(m.state.Message + " · Command history could not be loaded: " + err.Error())
			} else {
				m.state.CommandHistory = saved.Commands
				m.state.CommandUsageHistory = saved.Usage
			}
		}
	}
	m.state.HistoryIndex = len(m.state.CommandHistory)
	initialName := filepath.Base(opts.InitialSelect)
	if !loadListing {
		if opts.InitialSelect != "" {
			m.state.PendingSelect = initialName
			m.state.ShowHidden = strings.HasPrefix(initialName, ".")
		}
	}
	if opts.InitialSelect != "" {
		for _, file := range files {
			if file.Name == initialName && strings.HasPrefix(initialName, ".") {
				m.state.ShowHidden = true
				break
			}
		}
	}
	m.applySearch()
	if opts.InitialSelect != "" {
		for i, file := range m.state.Files {
			if file.Name == initialName {
				m.state.Cursor = i
				m.state.Offset = i
				break
			}
		}
	}
	m.updateFavouritesFilter()

	// Load and apply UI scale from config
	m.uiScale = cfg.UIScale
	ApplyUIScale(m.uiScale)
	ApplyBorderStyle(cfg.BorderStyle)
	ApplyThemePack(cfg.ThemePack)
	ApplyIconPack(cfg.IconPack)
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
			if err := config.SaveFirstRunDone(m.configPath); err != nil {
				m.state.Message = fmt.Sprintf("Could not save first-run settings: %v", err)
			}
		}
	}
	if configLoadWarning != "" {
		if m.state.Message == "" {
			m.state.Message = configLoadWarning
		} else {
			m.state.Message = configLoadWarning + " · " + m.state.Message
		}
	}

	return m, nil
}

func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{a.updateCarouselCmd(a.previewSeq), a.triggerDebouncedPreview()}
	if a.state.LoadingDirectory {
		cmds = append(cmds, a.reloadDir())
	}
	return tea.Batch(cmds...)
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle error messages
	if err, ok := msg.(error); ok {
		if len(a.macroPlayQueue) > 0 {
			a.macroPlayQueue = nil
			a.state.Message = "Macro stopped: " + err.Error()
		} else {
			a.state.Message = "Error: " + err.Error()
		}
		return a, nil
	}
	if loaded, ok := msg.(configReloadMsg); ok {
		if loaded.Sequence != a.configReloadSequence {
			return a, a.continueMacroPlayback()
		}
		if loaded.Err != nil {
			if loaded.Profile != "" {
				a.state.Message = fmt.Sprintf("Could not load profile %q: %s", loaded.Profile, loaded.Err)
			} else if loaded.Theme != "" {
				a.state.Message = fmt.Sprintf("Could not load theme %q: %s", loaded.Theme, loaded.Err)
			} else {
				a.state.Message = "Could not reload config; kept current settings: " + loaded.Err.Error()
			}
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			a.showConfigReloadError()
			return a, nil
		}
		if loaded.Config == nil {
			if loaded.Profile != "" {
				a.state.Message = fmt.Sprintf("Could not load profile %q: empty settings", loaded.Profile)
			} else if loaded.Theme != "" {
				a.state.Message = fmt.Sprintf("Could not load theme %q: empty settings", loaded.Theme)
			} else {
				a.state.Message = "Could not reload config: empty settings"
			}
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if loaded.Theme != "" {
			// A palette switch must not reset unrelated runtime settings that the
			// user changed during this session (for example via :set hidden).
			ApplyThemePack(loaded.Config.ThemePack)
			a.state.Message = fmt.Sprintf("Applied theme %q for this session · set theme_pack = require(\"themes.%s\") in init.lua to keep it", loaded.Theme, loaded.Theme)
			return a, a.continueMacroPlayback()
		}
		if a.state.Mode == models.ModeShellOutput && a.state.ShellCommand == ":reload-config" {
			a.state.Mode = models.ModeNormal
		}
		a.applyRuntimeConfig(loaded.Config)
		if loaded.Profile != "" {
			a.state.Message = fmt.Sprintf("Applied profile %q for this session · set selected_profile in init.lua to keep it", loaded.Profile)
		} else {
			a.state.Message = "Reloaded config"
		}
		return a, tea.Batch(a.startPreviewUpdate(), a.continueMacroPlayback())
	}

	_, macroStep := msg.(macroPlaybackStepMsg)
	directoryLoadCompleted := false
	var completedNavigation *directoryNavigation
	directoryListingSortedByName := false
	if loaded, ok := msg.(directoryLoadedMsg); ok {
		if loaded.Cwd != a.state.Cwd || loaded.Sequence != a.reloadSequence {
			return a, nil
		}
		if loaded.Err != nil {
			if loaded.Navigation != nil {
				a.pendingNavigation = false
				if loaded.Navigation.NormalMode {
					a.state.Mode = models.ModeNormal
				}
			}
			a.state.LoadingDirectory = false
			prefix := "Error: "
			if loaded.Navigation != nil && loaded.Navigation.ErrorPrefix != "" {
				prefix = loaded.Navigation.ErrorPrefix
			}
			a.state.Message = prefix + loaded.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if loaded.Navigation != nil && loaded.Navigation.ErrorPrefix != "" && loaded.Navigation.Select != "" {
			found := false
			for _, file := range loaded.Files {
				if file.Name == loaded.Navigation.Select {
					found = true
					break
				}
			}
			if !found {
				a.pendingNavigation = false
				a.state.LoadingDirectory = false
				a.state.Message = loaded.Navigation.ErrorPrefix + "path no longer exists"
				return a, nil
			}
		}
		a.state.LoadingDirectory = false
		directoryLoadCompleted = true
		if nav := loaded.Navigation; nav != nil {
			a.pendingNavigation = false
			completedNavigation = nav
			switch nav.HistoryAction {
			case "back":
				if len(a.history) > 0 {
					a.history = a.history[:len(a.history)-1]
				}
				a.forwardHistory = append(a.forwardHistory, nav.Source)
			case "forward":
				if len(a.forwardHistory) > 0 {
					a.forwardHistory = a.forwardHistory[:len(a.forwardHistory)-1]
				}
				a.history = append(a.history, nav.Source)
			default:
				if nav.Target != a.state.Cwd {
					a.history = append(a.history, nav.Source)
					a.clearForwardHistory()
				}
			}
			if filepath.Clean(nav.Target) != filepath.Clean(a.state.Cwd) {
				a.previousDirectory = a.state.Cwd
			}
			a.state.Cwd = nav.Target
			if nav.NormalMode {
				a.state.Mode = models.ModeNormal
			}
			if nav.ShowHidden {
				a.state.ShowHidden = true
			}
			a.state.Search = ""
			a.state.Cursor = 0
			a.state.Offset = 0
			a.state.PendingSelect = "\x00"
			a.resetGitState()
			if nav.Restore != nil {
				a.state.Search = nav.Restore.Search
				a.state.Cursor = nav.Restore.Cursor
				a.state.Offset = nav.Restore.Offset
				if nav.Restore.Selected != "" {
					a.state.PendingSelect = nav.Restore.Selected
				}
			} else if nav.Select != "" {
				a.state.PendingSelect = nav.Select
			}
			if nav.Cursor != nil {
				a.state.Cursor = *nav.Cursor
			}
		}
		msg = loaded.Files
		directoryListingSortedByName = true
	}

	// Handle file list updates
	if files, ok := msg.([]models.FileInfo); ok {
		selected := a.captureHistory().Selected
		a.state.AllFiles = files
		a.allFilesSorted = directoryListingSortedByName && !a.state.SortReverse && (a.state.SortMode == "" || a.state.SortMode == "name")
		a.allFilesSortMode = a.state.SortMode
		a.allFilesReversed = a.state.SortReverse
		a.allFilesSearchNames = nil
		// Re-apply search if it exists
		a.applySearch()
		if a.state.PendingSelect == "" {
			a.state.PendingSelect = selected
		}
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

		// Adjust cursor if needed
		if a.state.Cursor >= len(a.state.Files) {
			a.state.Cursor = len(a.state.Files) - 1
		}
		if a.state.Cursor < 0 {
			a.state.Cursor = 0
		}

		pageSize := fileListPageSize(a.state)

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
		cmds := []tea.Cmd{a.triggerDebouncedPreview()}
		if completedNavigation != nil && completedNavigation.EnterName != "" && a.extensions != nil {
			path := completedNavigation.Target
			cmds = append(cmds, a.extensions.notify("on-enter-dir", map[string]any{"event": "on-enter-dir", "cwd": path, "path": path, "name": completedNavigation.EnterName}))
		}
		if directoryLoadCompleted {
			cmds = append(cmds, a.continueMacroPlayback())
		}
		return a, tea.Batch(cmds...)
	}
	if check, ok := msg.(overwriteCheckMsg); ok {
		if check.Sequence != a.overwriteSequence {
			return a, nil
		}
		if a.overwriteCancel != nil {
			a.overwriteCancel()
			a.overwriteCancel = nil
		}
		a.state.CheckingOverwrites = false
		if check.Err != nil {
			a.state.Message = "Error: cannot verify overwrite targets: " + check.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if len(check.Existing) == 0 {
			return a, check.Start()
		}
		prompt := fmt.Sprintf("Overwrite %d existing item(s) for %s?", len(check.Existing), check.Action)
		a.setConfirmation(prompt, models.ConfirmTierLow, "", func() error {
			a.confirmCmd = func() tea.Msg {
				changed, err := overwriteTargetsChanged(check.Items, check.States)
				return overwriteRecheckMsg{
					Sequence: check.Sequence,
					Action:   check.Action,
					Items:    check.Items,
					Opts:     check.Opts,
					Changed:  changed,
					Err:      err,
					Start:    check.Start,
				}
			}
			return nil
		})
		return a, nil
	}
	if check, ok := msg.(overwriteRecheckMsg); ok {
		if check.Sequence != a.overwriteSequence {
			return a, nil
		}
		if check.Err != nil {
			a.state.Message = "Error: cannot recheck overwrite targets: " + check.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if check.Changed {
			a.state.Message = "Destination changed; confirm the updated overwrite targets"
			return a, a.confirmOverwrite(check.Action, check.Items, check.Opts, check.Start)
		}
		return a, check.Start()
	}
	if plan, ok := msg.(pastePlanMsg); ok {
		if plan.Sequence != a.pastePlanSequence {
			return a, nil
		}
		if a.pastePlanCancel != nil {
			a.pastePlanCancel()
			a.pastePlanCancel = nil
		}
		a.state.PlanningPaste = false
		if plan.Err != nil {
			a.state.Message = "Cannot plan paste: " + plan.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if len(plan.Items) == 0 {
			a.state.Message = "Nothing to paste"
			return a, a.continueMacroPlayback()
		}
		if plan.Renamed > 0 {
			a.state.Message = fmt.Sprintf("Renamed %d paste target(s) to avoid collisions", plan.Renamed)
		}
		return a, a.startPasteItems(plan.Action, plan.Cwd, plan.Items, plan.Opts)
	}
	if plan, ok := msg.(fileOpPlanMsg); ok {
		if a.state.PendingFileOpPlans > 0 {
			a.state.PendingFileOpPlans--
		}
		if plan.Err != nil {
			a.state.Message = "Error: cannot resolve file operation: " + plan.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		return a, a.startCommandFileOp(plan.Action, plan.Cwd, plan.Source, plan.Target, plan.Opts)
	}
	if mutation, ok := msg.(fileMutationMsg); ok {
		if mutation.UndoRecordID != 0 && a.undoPendingID == mutation.UndoRecordID {
			a.undoPendingID = 0
		}
		if mutation.Err != nil {
			a.state.Message = "Failed: " + mutation.Err.Error()
			if mutation.UndoRecordReplacement != nil {
				a.replaceUndoRecord(*mutation.UndoRecordReplacement)
				a.state.Message += "; earlier replacement(s) were restored, remaining undo is saved"
			}
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			if mutation.RestoreRenameInput != "" && mutation.Cwd == a.state.Cwd {
				a.state.Mode = models.ModeRename
				a.state.RenameInput = mutation.RestoreRenameInput
				a.state.PendingSelect = ""
			}
			if mutation.PartialSuccess {
				for _, record := range mutation.UndoRecords {
					a.appendUndo(record)
				}
				partialMessage := mutation.PartialSuccessMessage
				if partialMessage == "" {
					partialMessage = "some items moved"
				}
				a.state.Message += " · " + partialMessage
				if len(mutation.UndoRecords) > 0 {
					a.state.Message += "; undo available"
				}
				if mutation.UndoRecordWarning != "" {
					a.state.Message += "; undo unavailable: " + mutation.UndoRecordWarning
				}
				for staged := range a.state.Staged {
					if pathWithinAny(staged, mutation.DropStaged) {
						delete(a.state.Staged, staged)
					}
				}
				if err := a.updateFavoritePaths(nil, mutation.DropStaged); err != nil {
					a.state.Message += "; favourites not saved: " + err.Error()
				}
			}
		} else {
			a.state.Message = mutation.Action
			if len(mutation.UndoRecords) > 0 {
				for _, record := range mutation.UndoRecords {
					a.appendUndo(record)
				}
				a.state.Message += " · u/:undo"
			}
			if mutation.UndoRecordWarning != "" {
				a.state.Message += " · undo unavailable: " + mutation.UndoRecordWarning
			}
			if mutation.UndoRecordID != 0 {
				a.removeUndo(mutation.UndoRecordID)
			}
			if mutation.ForgetUndoTrashPath != "" {
				a.forgetRestoredTrashPath(mutation.ForgetUndoTrashPath)
			}
			if mutation.StagedFrom != "" && a.state.Staged[mutation.StagedFrom] {
				delete(a.state.Staged, mutation.StagedFrom)
				if mutation.StagedTo != "" {
					a.state.Staged[mutation.StagedTo] = true
				}
			}
			for staged := range a.state.Staged {
				if pathWithinAny(staged, mutation.DropStaged) {
					delete(a.state.Staged, staged)
				}
			}
			var moved []MovedPath
			if mutation.StagedFrom != "" && mutation.StagedTo != "" {
				moved = append(moved, MovedPath{Source: mutation.StagedFrom, Destination: mutation.StagedTo})
			}
			moved = append(moved, mutation.MovedPaths...)
			for _, path := range mutation.MovedPaths {
				if a.state.Staged[path.Source] {
					delete(a.state.Staged, path.Source)
					a.state.Staged[path.Destination] = true
				}
			}
			if err := a.updateFavoritePaths(moved, mutation.DropStaged); err != nil {
				a.state.Message += "; favourites not saved: " + err.Error()
			}
			for _, path := range mutation.RestoreStaged {
				a.state.Staged[path] = true
			}
			if len(mutation.RestoreFavourites) > 0 {
				for _, favorite := range mutation.RestoreFavourites {
					if indexOfString(a.state.Favourites, favorite) < 0 {
						a.state.Favourites = append(a.state.Favourites, favorite)
					}
				}
				a.updateFavouritesFilter()
				if a.configWritable {
					if err := a.saveFavourites(); err != nil {
						a.state.Message += "; favourites not saved: " + err.Error()
					}
				}
			}
		}
		if mutation.Cwd == a.state.Cwd {
			return a, a.reloadDir()
		}
		return a, nil
	}

	// Only explicit playback steps advance the queue. Async results, timers,
	// resize events, and user input cannot accidentally consume a macro command.
	if len(a.macroPlayQueue) > 0 && a.state.Mode == models.ModeNormal && macroStep {
		cmd := a.macroPlayQueue[0]
		a.macroPlayQueue = a.macroPlayQueue[1:]
		model, next := a.runCommand(cmd)
		if next == nil && a.state.Mode == models.ModeNormal {
			return model, a.continueMacroPlayback()
		}
		return model, next
	}

	switch msg := msg.(type) {
	case clipboardCopyMsg:
		if msg.Sequence != a.clipboardSequence {
			return a, nil
		}
		if a.clipboardCancel != nil {
			a.clipboardCancel()
			a.clipboardCancel = nil
		}
		if msg.Kind == "terminal diagnostics" && msg.Err != nil {
			a.state.ShellCommand = ":copy-diagnostics"
			a.state.ShellOutput = "Clipboard unavailable: " + safeTerminalText(msg.Err.Error()) + "\n\n" + msg.Text
			a.state.ShellOutputOffset = 0
			a.state.Mode = models.ModeShellOutput
			return a, nil
		}
		a.state.Message = clipboardFeedback(msg)
		return a, nil
	case commandCompletionMsg:
		if a.state.Mode == models.ModeCommand && a.state.Command == msg.Original && a.state.Cwd == msg.Cwd {
			a.state.Command = msg.Completed
			if msg.Feedback != "" {
				a.state.Message = msg.Feedback
			}
		}
		return a, nil
	case finderScanMsg:
		if msg.sequence != a.fzfScanSequence || a.state.Mode != models.ModeFZF || !a.state.FzfRecursive {
			return a, nil
		}
		a.fzfScanCancel = nil
		a.state.FzfLoading = false
		if msg.err != nil {
			a.state.Message = "Find: " + msg.err.Error()
			return a, nil
		}
		a.fzfPaths = msg.paths
		a.fzfIndex = msg.index
		a.fzfRoot = msg.root
		if a.state.FzfProject && !msg.project {
			a.state.Message = "No Git worktree; searching the current tree"
		}
		a.state.FzfProject = msg.project
		a.state.FzfTruncated = msg.truncated
		a.updateFzf()
		return a, nil
	case folderFzfIndexMsg:
		if msg.sequence != a.fzfScanSequence || a.state.Mode != models.ModeFZF || a.state.FzfRecursive || a.state.Cwd != msg.cwd {
			return a, nil
		}
		a.state.FzfLoading = false
		a.fzfIndex = msg.index
		a.updateFzf()
		return a, nil
	case GitRootLookupMsg:
		if msg.Cwd != a.state.Cwd {
			return a, a.continueMacroPlayback()
		}
		if msg.Err != nil {
			a.state.Message = "Git root: " + msg.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if msg.Root == "" {
			a.state.Message = "Not in a Git worktree"
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		return a.changeDirTo(msg.Root)
	case GitBranchesMsg:
		if msg.Cwd != a.state.Cwd {
			return a, a.continueMacroPlayback()
		}
		if msg.Err != nil {
			a.state.Message = "Git branches: " + msg.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
		} else if len(msg.Branches) == 0 {
			a.state.Message = "No branches found"
		} else {
			a.state.Message = "Branches: " + strings.Join(msg.Branches, ", ")
		}
		return a, a.continueMacroPlayback()
	case GitChangesMsg:
		if msg.Cwd != a.state.Cwd {
			return a, nil
		}
		if msg.Err != nil {
			a.state.Message = "Git status failed: " + msg.Err.Error()
			return a, nil
		}
		if msg.RepoRoot == "" {
			a.state.Message = "Not inside a Git worktree"
			a.state.GitRepoRoot = ""
			a.state.GitChanges = nil
			return a, nil
		}
		a.state.GitRepoRoot = msg.RepoRoot
		a.state.GitChanges = msg.Changes
		a.state.GitChangeCursor = 0
		if len(msg.Changes) == 0 {
			a.state.Mode = models.ModeNormal
			a.state.GitChanges = nil
			a.state.Message = "Working tree clean"
			return a, nil
		}
		a.state.Mode = models.ModeGitChanges
		a.state.Message = fmt.Sprintf("Git changes: %d files", len(msg.Changes))
		return a, nil
	case GitBranchChangedMsg:
		if msg.Err != nil {
			a.state.Message = "Git branch operation failed: " + msg.Err.Error()
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		a.state.Message = msg.Action
		if msg.Cwd == a.state.Cwd {
			return a, a.reloadDir()
		}
		return a, a.continueMacroPlayback()
	case GitStatusMsg:
		if msg.Token != a.previewSeq {
			return a, a.continueMacroPlayback()
		}
		a.state.IsGitRepo = msg.RepoRoot != ""
		a.state.GitRepoRoot = msg.RepoRoot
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
			a.state.PreviewOffset = 0
		}
		if !msg.Complete {
			return a, tea.Tick(180*time.Millisecond, func(time.Time) tea.Msg {
				return GitStatusRefreshMsg{Token: msg.Token}
			})
		}
		return a, a.continueMacroPlayback()

	case GitStatusRefreshMsg:
		if msg.Token != a.previewSeq {
			return a, a.continueMacroPlayback()
		}
		name := ""
		if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
			name = a.state.Files[a.state.Cursor].Name
		}
		ctx := a.previewCtx
		if ctx == nil {
			ctx = context.Background()
		}
		return a, fetchGitStatusCmd(ctx, a.state.Cwd, name, a.state.GitStatus, msg.Token)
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
						appendJobWarning(j, inner.Warning)
					}
					if inner.CrossDeviceFallback {
						appendJobWarning(j, "cross-device fallback used")
					}
				}
			}
			return a, waitForJob(msg.Sub)
		case JobDoneMsg:
			macroStopped := inner.Err != nil && len(a.macroPlayQueue) > 0
			if macroStopped {
				a.macroPlayQueue = nil
			}
			var stagedSources []string
			var originalStagedPaths []string
			var originalFavourites []string
			if a.retryJobs == nil {
				a.retryJobs = make(map[string][]jobItem)
			}
			if len(inner.Incomplete) > 0 {
				a.retryJobs[inner.JobID] = append([]jobItem(nil), inner.Incomplete...)
			} else {
				delete(a.retryJobs, inner.JobID)
			}
			dryRun := false
			for _, j := range a.state.Jobs {
				if j.ID == inner.JobID {
					dryRun = j.DryRun
					stagedSources = append(stagedSources, j.StagedSources...)
					originalStagedPaths = append(originalStagedPaths, j.OriginalStagedPaths...)
					originalFavourites = append(originalFavourites, j.OriginalFavourites...)
					for _, warning := range inner.Warnings {
						appendJobWarning(j, warning)
					}
					if inner.Skipped > 0 {
						appendJobWarning(j, fmt.Sprintf("%d item(s) skipped", inner.Skipped))
					}
					if inner.Fallbacks > 0 {
						appendJobWarning(j, fmt.Sprintf("%d cross-device fallback(s)", inner.Fallbacks))
					}
					j.Retryable = len(inner.Incomplete)
					j.Cancel = nil
					j.Completed = inner.Progress.Completed
					j.BytesProcessed = inner.Progress.BytesProcessed
					j.TotalBytes = inner.Progress.TotalBytes
					j.SpeedBytesPerSec = inner.Progress.SpeedBytesPerSec
					j.ETASeconds = 0
					j.CurrentFile = ""
					j.Status = models.JobStatusCompleted
					if errors.Is(inner.Err, context.Canceled) {
						j.Status = models.JobStatusCanceled
						j.Error = ""
					} else if inner.Err != nil {
						j.Status = models.JobStatusFailed
						j.Error = inner.Err.Error()
					}
				}
			}
			for _, source := range inner.AppliedSources {
				if slices.Contains(stagedSources, source) {
					delete(a.state.Staged, source)
				}
			}
			for _, source := range stagedSources {
				if !slices.Contains(inner.AppliedSources, source) {
					a.state.Staged[source] = true
				}
			}
			if errors.Is(inner.Err, context.Canceled) {
				a.state.Message = fmt.Sprintf("Job canceled · %d item(s) available to retry", len(inner.Incomplete))
			} else if inner.Err != nil {
				a.state.Message = fmt.Sprintf("Job failed · %d item(s) available to retry: %v", len(inner.Incomplete), inner.Err)
			} else {
				if dryRun {
					a.state.Message = "Dry run completed; no files changed"
				} else {
					a.state.Message = "Job completed"
				}
				if inner.Skipped > 0 {
					a.state.Message = fmt.Sprintf("Job completed · %d item(s) skipped", inner.Skipped)
				}
			}
			if len(inner.Warnings) > 0 {
				a.state.Message += fmt.Sprintf(" · %d warning(s)", len(inner.Warnings))
			}
			if macroStopped {
				a.state.Message += " · macro stopped"
			}
			if err := a.updateFavoritePaths(inner.MovedPaths, nil); err != nil {
				a.state.Message += "; favourites not saved: " + err.Error()
			}
			if len(inner.UndoMoves) > 0 && len(inner.UndoMoves) == len(inner.UndoSources) {
				var sameFilesystemMoves []MovedPath
				var sameFilesystemSources []os.FileInfo
				var crossDeviceMoves []MovedPath
				var crossDeviceSources []os.FileInfo
				var overwrittenMoves []MovedPath
				var overwrittenSources []os.FileInfo
				var overwrittenEntries []*fs.TrashEntry
				var overwrittenBackupInfos []os.FileInfo
				var overwrittenBackupIDs []fileIdentity
				for index, move := range inner.UndoMoves {
					kind := "rename"
					if index < len(inner.UndoKinds) {
						kind = inner.UndoKinds[index]
					}
					if kind == "move" {
						crossDeviceMoves = append(crossDeviceMoves, move)
						crossDeviceSources = append(crossDeviceSources, inner.UndoSources[index])
					} else if kind == "overwrite-move" {
						overwrittenMoves = append(overwrittenMoves, move)
						overwrittenSources = append(overwrittenSources, inner.UndoSources[index])
						var backup *fs.TrashEntry
						if index < len(inner.UndoBackups) {
							backup = inner.UndoBackups[index]
						}
						overwrittenEntries = append(overwrittenEntries, backup)
						var backupInfo os.FileInfo
						if index < len(inner.UndoBackupInfos) {
							backupInfo = inner.UndoBackupInfos[index]
						}
						overwrittenBackupInfos = append(overwrittenBackupInfos, backupInfo)
						var backupID fileIdentity
						if index < len(inner.UndoBackupIDs) {
							backupID = inner.UndoBackupIDs[index]
						}
						overwrittenBackupIDs = append(overwrittenBackupIDs, backupID)
					} else {
						sameFilesystemMoves = append(sameFilesystemMoves, move)
						sameFilesystemSources = append(sameFilesystemSources, inner.UndoSources[index])
					}
				}
				if len(sameFilesystemMoves) > 0 {
					restoreStaged := stagedPathsForMoves(stagedSources, sameFilesystemMoves)
					a.undoSequence++
					a.appendUndo(undoRecord{
						ID: a.undoSequence, Action: "move", Kind: "rename", Moves: sameFilesystemMoves,
						Sources: sameFilesystemSources, RestoreStaged: restoreStaged,
					})
				}
				for index, move := range crossDeviceMoves {
					a.undoSequence++
					a.appendUndo(undoRecord{
						ID: a.undoSequence, Action: "cross-device move", Kind: "move", Moves: []MovedPath{move},
						Sources: []os.FileInfo{crossDeviceSources[index]}, RestoreStaged: stagedPathsForMoves(stagedSources, []MovedPath{move}),
					})
				}
				for index, move := range overwrittenMoves {
					a.undoSequence++
					restoreStaged := stagedPathsForMoves(stagedSources, []MovedPath{move})
					if slices.Contains(originalStagedPaths, move.Destination) && !slices.Contains(restoreStaged, move.Destination) {
						restoreStaged = append(restoreStaged, move.Destination)
					}
					var restoreFavourites []string
					if slices.Contains(originalFavourites, move.Destination) {
						restoreFavourites = []string{move.Destination}
					}
					a.appendUndo(undoRecord{
						ID: a.undoSequence, Action: "overwritten move", Kind: "overwrite-move",
						Moves: []MovedPath{move}, Sources: []os.FileInfo{overwrittenSources[index]},
						TrashEntry: overwrittenEntries[index], BackupSource: overwrittenBackupInfos[index], BackupIdentity: overwrittenBackupIDs[index],
						RestoreStaged: restoreStaged, RestoreFavourites: restoreFavourites,
					})
				}
				a.state.Message += fmt.Sprintf(" · u/:undo (%d move(s))", len(inner.UndoMoves))
				if len(inner.UndoMoves) < len(inner.MovedPaths) {
					a.state.Message += fmt.Sprintf(" · undo covers %d of %d moves", len(inner.UndoMoves), len(inner.MovedPaths))
				}
			}
			if len(inner.UndoCopies) > 0 && len(inner.UndoCopies) == len(inner.UndoCopySources) {
				var regularCopies []MovedPath
				var regularCopySources []os.FileInfo
				var regularRestoreStaged []string
				var regularRestoreFavourites []string
				var overwrittenCopies []MovedPath
				var overwrittenCopySources []os.FileInfo
				var overwrittenCopyEntries []*fs.TrashEntry
				var overwrittenCopyInfos []os.FileInfo
				var overwrittenCopyIDs []fileIdentity
				var overwrittenRestoreStaged []string
				var overwrittenRestoreFavourites []string
				for index, copied := range inner.UndoCopies {
					if index < len(inner.UndoCopyBackups) && inner.UndoCopyBackups[index] != nil {
						overwrittenCopies = append(overwrittenCopies, copied)
						overwrittenCopySources = append(overwrittenCopySources, inner.UndoCopySources[index])
						overwrittenCopyEntries = append(overwrittenCopyEntries, inner.UndoCopyBackups[index])
						var backupInfo os.FileInfo
						if index < len(inner.UndoCopyBackupInfos) {
							backupInfo = inner.UndoCopyBackupInfos[index]
						}
						overwrittenCopyInfos = append(overwrittenCopyInfos, backupInfo)
						var backupID fileIdentity
						if index < len(inner.UndoCopyBackupIDs) {
							backupID = inner.UndoCopyBackupIDs[index]
						}
						overwrittenCopyIDs = append(overwrittenCopyIDs, backupID)
						for _, path := range stagedPathsForMoves(stagedSources, []MovedPath{copied}) {
							if !slices.Contains(overwrittenRestoreStaged, path) {
								overwrittenRestoreStaged = append(overwrittenRestoreStaged, path)
							}
						}
						if slices.Contains(originalStagedPaths, copied.Destination) && !slices.Contains(overwrittenRestoreStaged, copied.Destination) {
							overwrittenRestoreStaged = append(overwrittenRestoreStaged, copied.Destination)
						}
						if slices.Contains(originalFavourites, copied.Destination) && !slices.Contains(overwrittenRestoreFavourites, copied.Destination) {
							overwrittenRestoreFavourites = append(overwrittenRestoreFavourites, copied.Destination)
						}
						continue
					}
					regularCopies = append(regularCopies, copied)
					regularCopySources = append(regularCopySources, inner.UndoCopySources[index])
					for _, path := range stagedPathsForMoves(stagedSources, []MovedPath{copied}) {
						if !slices.Contains(regularRestoreStaged, path) {
							regularRestoreStaged = append(regularRestoreStaged, path)
						}
					}
					if slices.Contains(originalStagedPaths, copied.Destination) && !slices.Contains(regularRestoreStaged, copied.Destination) {
						regularRestoreStaged = append(regularRestoreStaged, copied.Destination)
					}
					if slices.Contains(originalFavourites, copied.Destination) && !slices.Contains(regularRestoreFavourites, copied.Destination) {
						regularRestoreFavourites = append(regularRestoreFavourites, copied.Destination)
					}
				}
				if len(overwrittenCopies) > 0 {
					a.undoSequence++
					record := undoRecord{
						ID: a.undoSequence, Action: "overwritten copy", Kind: "overwrite-copy",
						Moves: overwrittenCopies, Sources: overwrittenCopySources,
						RestoreStaged: overwrittenRestoreStaged, RestoreFavourites: overwrittenRestoreFavourites,
					}
					if len(overwrittenCopies) == 1 {
						record.TrashEntry = overwrittenCopyEntries[0]
						record.BackupSource = overwrittenCopyInfos[0]
						record.BackupIdentity = overwrittenCopyIDs[0]
					} else {
						record.Action = "copy replacements"
						record.Kind = "overwrite-copy-batch"
						record.TrashEntries = overwrittenCopyEntries
						record.BackupSources = overwrittenCopyInfos
						record.BackupIdentities = overwrittenCopyIDs
					}
					a.appendUndo(record)
				}
				if len(regularCopies) > 0 {
					a.undoSequence++
					a.appendUndo(undoRecord{
						ID: a.undoSequence, Action: "copy", Kind: "copy", Moves: regularCopies, Sources: regularCopySources,
						RestoreStaged: regularRestoreStaged, RestoreFavourites: regularRestoreFavourites,
					})
				}
				a.state.Message += fmt.Sprintf(" · u/:undo (%d copied item(s) to Trash)", len(inner.UndoCopies))
			}
			if a.extensions != nil {
				payload := map[string]any{
					"event":                       "after-job",
					"job_id":                      inner.JobID,
					"completed":                   inner.Progress.Completed,
					"total":                       inner.Progress.Total,
					"failed_items":                inner.Failures,
					"skipped_items":               inner.Skipped,
					"cross_device_fallback_count": inner.Fallbacks,
				}
				if inner.Err != nil {
					payload["error"] = inner.Err.Error()
				}
				return a, tea.Batch(a.reloadDir(), a.extensions.notify("after-job", payload))
			}
			return a, a.reloadDir()
		}

	case ExtensionHookResultMsg:
		if !msg.Allowed {
			if msg.RetryOf != "" {
				a.restoreRetryItems(msg.RetryOf, msg.Items)
			}
			if strings.TrimSpace(msg.Message) != "" {
				a.state.Message = msg.Message
			} else {
				a.state.Message = "Operation blocked by extension hook"
			}
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
			return a, nil
		}
		if msg.Action == "copy" || msg.Action == "move" {
			job, cmd := startJobWithTargets(msg.Action, msg.Items, msg.Opts)
			if job == nil || cmd == nil {
				if msg.RetryOf != "" {
					a.restoreRetryItems(msg.RetryOf, msg.Items)
				}
				a.state.Message = "Nothing to paste"
				return a, nil
			}
			if msg.Opts.FromPaste || msg.Action == "move" {
				job.StagedSources = stagedSourcesForJob(a, msg.Items)
			}
			captureJobPathState(job, a)
			a.state.Jobs = append(a.state.Jobs, job)
			if msg.Opts.DryRun {
				a.state.Message = "Started dry-run " + msg.Action
			} else {
				a.state.Message = fmt.Sprintf("Started background %s on %d items", msg.Action, len(msg.Items))
			}
			if msg.Opts.FromPaste {
				for _, item := range msg.Items {
					delete(a.state.Staged, item.src)
				}
			}
			if strings.TrimSpace(msg.Message) != "" {
				a.state.Message = msg.Message
			}
			return a, cmd
		}
		if strings.TrimSpace(msg.Message) != "" {
			a.state.Message = msg.Message
		}
		return a, a.continueMacroPlayback()

	case JobCheckMsg:
		// Continue polling for job messages
		return a, waitForJob(msg.Sub)

	case PasteDoneMsg:
		if msg.Err != nil {
			a.state.Message = fmt.Sprintf("Failed %s: %v", msg.Action, msg.Err)
			if len(a.macroPlayQueue) > 0 {
				a.macroPlayQueue = nil
				a.state.Message += " · macro stopped"
			}
		} else {
			a.state.Message = fmt.Sprintf("Done: %s %d files", msg.Action, msg.Count)
		}
		// Clear only sources included in this operation. The user may have
		// staged additional files while the background job was running.
		for _, item := range msg.Items {
			delete(a.state.Staged, item.src)
		}
		return a, a.reloadDir()

	case PreviewErrorMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
		// Keep preview errors silent to avoid UI noise.
		a.state.PreviewImageError = ""
		return a, nil

	case TextPreviewMsg:
		if msg.Token == a.previewSeq && a.state.PreviewDiffText == "" {
			a.state.PreviewDiffText = msg.Text
		}
		return a, nil

	case PreviewDiffMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
		a.state.PreviewDiffText = msg.Diff
		a.state.PreviewImageError = ""
		a.state.PreviewOffset = 0
		return a, nil

	case PreviewImageMsg:
		if msg.Token != a.previewSeq {
			return a, nil
		}
		a.wasImage = true
		a.state.PreviewImageError = ""
		a.state.PreviewDiffText = ""
		a.state.PreviewOffset = 0
		return a, nil

	case ShellOutputMsg:
		if task, exists := a.shellCommands[msg.Sequence]; exists {
			task.cancel()
			delete(a.shellCommands, msg.Sequence)
		}
		if msg.Sequence != a.shellSequence {
			return a, nil
		}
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
		a.state.ShellOutputOffset = 0
		a.state.Mode = models.ModeShellOutput
		return a, a.reloadDir()
	case externalToolDoneMsg:
		if msg.Err != nil {
			a.state.Message = "Error: " + msg.Program + ": " + msg.Err.Error()
		} else {
			a.state.Message = "Returned from " + msg.Program
		}
		return a, a.reloadDir()
	case interactiveShellDoneMsg:
		if msg.Err != nil {
			a.state.Message = "Shell exited: " + msg.Err.Error()
		} else {
			a.state.Message = "Returned from shell"
		}
		return a, a.reloadDir()
	case externalOpenDoneMsg:
		if msg.Err != nil {
			a.state.Message = "Error: " + msg.Err.Error()
		} else {
			a.state.Message = "Opened with " + msg.Program
		}
		return a, nil
	case permissionsChangedMsg:
		successes, undoable, undoUnavailable := 0, 0, 0
		var firstFailure *permissionChangeResult
		for _, change := range msg.Changes {
			if change.Err != nil {
				if firstFailure == nil {
					firstFailure = &change
				}
				continue
			}
			successes++
			if !change.Identity.Strong {
				undoUnavailable++
			} else {
				undoable++
			}
		}
		if successes == 0 {
			if firstFailure != nil {
				a.state.Message = fmt.Sprintf("Cannot change permissions for %s: %v", filepath.Base(firstFailure.Path), firstFailure.Err)
			} else {
				a.state.Message = "No paths to change"
			}
			return a, nil
		}
		if successes == 1 {
			for _, change := range msg.Changes {
				if change.Err == nil {
					a.state.Message = permissionsChangeFeedback(change.Path, msg.Mode, runtime.GOOS)
					break
				}
			}
		} else {
			a.state.Message = fmt.Sprintf("Changed permissions on %d items", successes)
		}
		for _, change := range msg.Changes {
			if change.Err != nil || !change.Identity.Strong {
				continue
			}
			a.appendUndo(undoRecord{
				ID: a.undoSequence + 1, Action: "change permissions", Kind: "chmod", Path: change.Path,
				PreviousMode: change.PreviousMode, AppliedMode: permissionMode(msg.Mode),
				Identities: []fileIdentity{change.Identity},
			})
		}
		if undoable > 0 {
			if undoable == 1 {
				a.state.Message += " · u/:undo"
			} else {
				a.state.Message += fmt.Sprintf(" · %d undo steps with u/:undo", undoable)
			}
		}
		if undoUnavailable > 0 {
			a.state.Message += fmt.Sprintf(" · undo unavailable for %d item(s): filesystem has no stable file identity", undoUnavailable)
		}
		if firstFailure != nil {
			a.state.Message += fmt.Sprintf(" · %d failed (e.g. %s: %v)", len(msg.Changes)-successes, filepath.Base(firstFailure.Path), firstFailure.Err)
		}
		return a, a.reloadDir()

	case tea.WindowSizeMsg:
		a.state.Width = msg.Width
		a.state.Height = msg.Height
		if a.state.Mode == models.ModeShellOutput {
			a.clampShellOutputOffset()
		}
		if len(a.state.Files) > 0 {
			pageSize := fileListPageSize(a.state)
			if a.state.Cursor < a.state.Offset {
				a.state.Offset = a.state.Cursor
			} else if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
			maxOffset := max(0, len(a.state.Files)-pageSize)
			a.state.Offset = min(a.state.Offset, maxOffset)
		}
		return a, a.triggerDebouncedPreview() // Update preview on resize

	case tea.KeyMsg:
		if a.state.Mode == models.ModeShellOutput && a.state.ShellCommand == ":reload-config" && key.Matches(msg, a.keys.ReloadConfig) {
			return a, a.reloadConfig()
		}
		if a.showKeyHelp {
			a.showKeyHelp = false
			if msg.Type == tea.KeyEsc {
				return a, nil
			}
		}
		if a.state.PlanningPaste && msg.String() == "esc" {
			a.pastePlanSequence++
			if a.pastePlanCancel != nil {
				a.pastePlanCancel()
				a.pastePlanCancel = nil
			}
			a.state.PlanningPaste = false
			a.state.Message = "Paste planning canceled"
			return a, nil
		}
		if a.state.CheckingOverwrites && msg.String() == "esc" {
			a.overwriteSequence++
			if a.overwriteCancel != nil {
				a.overwriteCancel()
				a.overwriteCancel = nil
			}
			a.state.CheckingOverwrites = false
			a.state.Message = "Overwrite check canceled"
			return a, nil
		}
		if a.state.ConfirmAction != "" {
			if len(confirmationDetailLines(a.state)) > 0 {
				switch msg.Type {
				case tea.KeyUp:
					a.state.ConfirmOffset = max(0, a.state.ConfirmOffset-1)
					return a, nil
				case tea.KeyDown:
					a.state.ConfirmOffset = min(max(0, len(confirmationDetailLines(a.state))-1), a.state.ConfirmOffset+1)
					return a, nil
				case tea.KeyHome:
					a.state.ConfirmOffset = 0
					return a, nil
				case tea.KeyEnd:
					a.state.ConfirmOffset = max(0, len(confirmationDetailLines(a.state))-confirmationDetailRows(a.state))
					return a, nil
				case tea.KeyPgUp:
					a.state.ConfirmOffset = max(0, a.state.ConfirmOffset-confirmationDetailRows(a.state))
					return a, nil
				case tea.KeyPgDown:
					a.state.ConfirmOffset = min(max(0, len(confirmationDetailLines(a.state))-confirmationDetailRows(a.state)), a.state.ConfirmOffset+confirmationDetailRows(a.state))
					return a, nil
				}
			}
			if a.state.ConfirmRequired != "" {
				switch msg.Type {
				case tea.KeyEsc:
					return a.cancelConfirmation()
				case tea.KeyBackspace:
					input := []rune(a.state.ConfirmInput)
					if len(input) > 0 {
						a.state.ConfirmInput = string(input[:len(input)-1])
					}
					return a, nil
				case tea.KeyEnter:
					if a.state.ConfirmInput != a.state.ConfirmRequired {
						a.state.Message = "Type " + a.state.ConfirmRequired + " exactly, then press Enter"
						return a, nil
					}
					return a.acceptConfirmation()
				case tea.KeyRunes:
					input := a.state.ConfirmInput + string(msg.Runes)
					if len([]rune(input)) <= len([]rune(a.state.ConfirmRequired)) {
						a.state.ConfirmInput = input
					}
					return a, nil
				default:
					return a, nil
				}
			}
			switch msg.String() {
			case "y", "Y", "enter":
				return a.acceptConfirmation()
			case "n", "N", "esc", "q":
				return a.cancelConfirmation()
			}
			return a, nil
		}
		if a.state.ShowJobQueue {
			switch {
			case key.Matches(msg, a.keys.JobQueue), key.Matches(msg, a.keys.Esc), msg.String() == "q":
				a.state.ShowJobQueue = false
			case msg.Type == tea.KeyUp || msg.String() == "k":
				if a.state.JobCursor > 0 {
					a.state.JobCursor--
				}
			case msg.Type == tea.KeyDown || msg.String() == "j":
				if a.state.JobCursor < len(a.state.Jobs)-1 {
					a.state.JobCursor++
				}
			case msg.String() == "x":
				index := len(a.state.Jobs) - 1 - a.state.JobCursor
				if index >= 0 && index < len(a.state.Jobs) {
					job := a.state.Jobs[index]
					if job.Status == models.JobStatusRunning && job.Cancel != nil {
						job.Status = models.JobStatusCanceling
						job.Cancel()
						a.state.Message = "Canceling job " + job.ID
					}
				}
			case msg.String() == "r":
				return a, a.retrySelectedJob()
			case msg.String() == "c":
				a.clearFinishedJobs()
			}
			return a, nil
		}

		if a.state.Mode == models.ModeNormal && a.state.ChooseDir && msg.Type == tea.KeyCtrlS {
			a.state.ChosenPaths = []string{a.state.Cwd}
			return a, a.requestQuit()
		}

		if handled, cmd := a.handleGlobalInput(msg); handled {
			return a, cmd
		}
		count := a.consumeCount()
		pageSize := fileListPageSize(a.state)
		previewScrollDown := key.Matches(msg, a.keys.PreviewDown)
		previewScrollUp := key.Matches(msg, a.keys.PreviewUp)
		if a.state.ShowPreview && (previewScrollDown || previewScrollUp) {
			lines := strings.Split(strings.ReplaceAll(a.state.PreviewDiffText, "\r\n", "\n"), "\n")
			viewport := previewViewportHeight(a.state)
			maxOffset := max(0, len(lines)-viewport)
			if previewScrollDown {
				a.state.PreviewOffset = min(maxOffset, a.state.PreviewOffset+count)
			} else {
				a.state.PreviewOffset = max(0, a.state.PreviewOffset-count)
			}
			return a, nil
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
			case key.Matches(msg, a.keys.Refresh):
				a.state.Message = "Refreshing folder…"
				return a, a.reloadDir()
			case key.Matches(msg, a.keys.ReloadConfig):
				return a, a.reloadConfig()
			case key.Matches(msg, a.keys.Right):
				return a.enterDir()
			case key.Matches(msg, a.keys.Enter):
				if a.state.ChooseMulti {
					if len(a.state.Staged) > 0 {
						var paths []string
						for p := range a.state.Staged {
							paths = append(paths, p)
						}
						sort.Strings(paths)
						a.state.ChosenPaths = paths
						return a, a.requestQuit()
					}
					if len(a.state.Files) > 0 {
						f := a.state.Files[a.state.Cursor]
						a.state.ChosenPaths = []string{filepath.Join(a.state.Cwd, f.Name)}
						return a, a.requestQuit()
					}
				} else if a.state.ChooseFile {
					if len(a.state.Files) > 0 {
						f := a.state.Files[a.state.Cursor]
						if !f.IsDir {
							a.state.ChosenPaths = []string{filepath.Join(a.state.Cwd, f.Name)}
							return a, a.requestQuit()
						} else {
							return a.enterDir()
						}
					}
				} else if a.state.ChooseDir {
					if len(a.state.Files) > 0 {
						f := a.state.Files[a.state.Cursor]
						if f.IsDir {
							a.state.ChosenPaths = []string{filepath.Join(a.state.Cwd, f.Name)}
							return a, a.requestQuit()
						}
					}
				}
				return a.enterDir()
			case key.Matches(msg, a.keys.Preview):
				a.state.ShowPreview = !a.state.ShowPreview
				return a, a.triggerDebouncedPreview()
			case key.Matches(msg, a.keys.ToggleSizes):
				a.state.ShowSizes = !a.state.ShowSizes
				if a.state.ShowSizes {
					a.state.Message = "File sizes shown"
				} else {
					a.state.Message = "File sizes hidden"
				}
				return a, nil
			case key.Matches(msg, a.keys.Esc):
				if a.state.Search != "" {
					a.state.Search = ""
					a.applySearch()
					return a, a.triggerDebouncedPreview()
				}
				if a.state.ShowPreview {
					a.state.ShowPreview = false
					return a, a.triggerDebouncedPreview()
				}
			case key.Matches(msg, a.keys.CommandMode):
				a.startCommandMode(":")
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
					if err := a.saveFavourites(); err != nil && a.configWritable {
						a.state.Message = "Favourite changed for this session; " + err.Error()
					}
					a.updateFavouritesFilter()
					return a, nil
				}
			case key.Matches(msg, a.keys.Quit):
				return a, a.requestQuit()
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
				a.state.JobCursor = 0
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
			case key.Matches(msg, a.keys.Up) || key.Matches(msg, a.keys.FinderUp):
				if a.state.GitConflictCursor > 0 {
					a.state.GitConflictCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down) || key.Matches(msg, a.keys.FinderDown):
				if a.state.GitConflictCursor < len(a.state.GitConflicts)-1 {
					a.state.GitConflictCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				return a, a.jumpToConflict(a.state.GitConflictCursor)
			}

		case models.ModeGitChanges:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				return a, nil
			case key.Matches(msg, a.keys.Up) || key.Matches(msg, a.keys.FinderUp):
				if a.state.GitChangeCursor > 0 {
					a.state.GitChangeCursor--
				}
				return a, nil
			case key.Matches(msg, a.keys.Down) || key.Matches(msg, a.keys.FinderDown):
				if a.state.GitChangeCursor < len(a.state.GitChanges)-1 {
					a.state.GitChangeCursor++
				}
				return a, nil
			case key.Matches(msg, a.keys.Enter):
				return a, a.jumpToGitChange(a.state.GitChangeCursor)
			}

		case models.ModeCommand:
			if isCommandCompletionMessage(a.state.Message) && !key.Matches(msg, a.keys.Tab) {
				a.state.Message = ""
			}
			switch {
			case msg.Type == tea.KeyUp:
				if len(a.state.CommandHistory) > 0 {
					start := a.state.HistoryIndex - 1
					if a.state.HistoryIndex >= len(a.state.CommandHistory) {
						a.commandHistoryDraft = a.state.Command
						a.commandHistoryPrefix = a.state.Command
						start = len(a.state.CommandHistory) - 1
					}
					if index := findCommandHistory(a.state.CommandHistory, start, -1, a.commandHistoryPrefix); index >= 0 {
						a.state.HistoryIndex = index
						a.state.Command = a.state.CommandHistory[index]
					}
				}
			case msg.Type == tea.KeyDown:
				if a.state.HistoryIndex < len(a.state.CommandHistory) {
					if index := findCommandHistory(a.state.CommandHistory, a.state.HistoryIndex+1, 1, a.commandHistoryPrefix); index >= 0 {
						a.state.HistoryIndex = index
						a.state.Command = a.state.CommandHistory[index]
					} else {
						a.state.HistoryIndex = len(a.state.CommandHistory)
						a.state.Command = a.commandHistoryDraft
					}
				}
			case key.Matches(msg, a.keys.Esc):
				a.state.Mode = models.ModeNormal
				a.state.Command = ""
				a.state.HistoryIndex = len(a.state.CommandHistory)
				a.commandHistoryDraft = ""
				a.commandHistoryPrefix = ""
			case key.Matches(msg, a.keys.Enter):
				cmd := a.state.Command
				if validCommandHistoryEntry(cmd) && (len(a.state.CommandHistory) == 0 || a.state.CommandHistory[len(a.state.CommandHistory)-1] != cmd) {
					a.state.CommandHistory = append(a.state.CommandHistory, cmd)
					if len(a.state.CommandHistory) > maxCommandHistory {
						a.state.CommandHistory = append([]string(nil), a.state.CommandHistory[len(a.state.CommandHistory)-maxCommandHistory:]...)
					}
				}
				a.persistCommandHistory()
				a.state.HistoryIndex = len(a.state.CommandHistory)
				a.commandHistoryDraft = ""
				if len(cmd) > 0 && cmd[0] == ':' {
					cmd = cmd[1:]
				}
				a.state.Mode = models.ModeNormal
				a.state.Command = ""
				return a.runCommand(cmd)
			case key.Matches(msg, a.keys.Tab):
				return a, a.autocompleteCommand()
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.Command) > 1 {
					a.state.Command = removeLastRune(a.state.Command)
				} else {
					a.state.Mode = models.ModeNormal
					a.state.Command = ""
					a.state.HistoryIndex = len(a.state.CommandHistory)
					a.commandHistoryDraft = ""
					a.commandHistoryPrefix = ""
				}
			default:
				if text, ok := typedInputText(msg); ok {
					a.state.Command += text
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
				return a, a.startCreateItemsMutation("Created items", "Creating items…", items)
			case key.Matches(msg, a.keys.Backspace):
				if a.state.NewItemInput != "" {
					a.state.NewItemInput = removeLastRune(a.state.NewItemInput)
				}
			default:
				if text, ok := typedInputText(msg); ok {
					a.state.NewItemInput += text
				}
			}

		case models.ModeSearch:
			switch {
			case msg.Type == tea.KeyRight:
				a.state.Mode = models.ModeNormal
				return a.enterDir()
			case msg.Type == tea.KeyLeft:
				a.state.Mode = models.ModeNormal
				return a.goUpDir()
			case msg.Type == tea.KeyDown:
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
			case msg.Type == tea.KeyUp:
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
					a.state.Search = removeLastRune(a.state.Search)
				} else {
					a.state.Mode = models.ModeNormal
					a.state.Search = ""
				}
				a.applySearch()
				return a, a.triggerDebouncedPreview()
			default:
				if text, ok := typedInputText(msg); ok {
					a.state.Search += text
				}
				a.applySearch()
				return a, a.triggerDebouncedPreview()
			}

		case models.ModeFavourites:
			switch {
			case key.Matches(msg, a.keys.Esc), !a.state.FavouritesSearch && key.Matches(msg, a.keys.ToggleFavs):
				a.state.Mode = models.ModeNormal
				a.state.FavouritesSearch = false
				a.state.FavouritesQuery = ""
				a.state.FavouritesFiltered = nil
				return a, nil
			case !a.state.FavouritesSearch && key.Matches(msg, a.keys.SearchMode):
				a.state.FavouritesSearch = true
				a.state.FavouritesQuery = ""
				a.state.FavCursor = 0
				a.updateFavouritesFilter()
				return a, nil
			case msg.Type == tea.KeyUp || key.Matches(msg, a.keys.FinderUp) || (!a.state.FavouritesSearch && key.Matches(msg, a.keys.Up)):
				max := len(a.favouritesView()) - 1
				for i := 0; i < count && a.state.FavCursor > 0 && max >= 0; i++ {
					a.state.FavCursor--
				}
				return a, nil
			case msg.Type == tea.KeyDown || key.Matches(msg, a.keys.FinderDown) || (!a.state.FavouritesSearch && key.Matches(msg, a.keys.Down)):
				max := len(a.favouritesView()) - 1
				for i := 0; i < count && a.state.FavCursor < max; i++ {
					a.state.FavCursor++
				}
				return a, nil
			case !a.state.FavouritesSearch && key.Matches(msg, a.keys.MarkFav):
				if len(a.favouritesView()) > 0 {
					selected := a.favouritesView()[a.state.FavCursor]
					idx := indexOfString(a.state.Favourites, selected)
					if idx >= 0 {
						a.state.Favourites = append(a.state.Favourites[:idx], a.state.Favourites[idx+1:]...)
						a.state.Message = "Removed from favourites"
						if err := a.saveFavourites(); err != nil && a.configWritable {
							a.state.Message = "Favourite changed for this session; " + err.Error()
						}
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
					return a, a.loadFavourite(target)
				}
				return a, nil
			case msg.Type == tea.KeyCtrlU:
				a.state.FavouritesQuery = ""
				a.state.FavouritesSearch = true
				a.updateFavouritesFilter()
				return a, nil
			default:
				if a.state.FavouritesSearch {
					switch {
					case key.Matches(msg, a.keys.Backspace):
						if len(a.state.FavouritesQuery) > 0 {
							a.state.FavouritesQuery = removeLastRune(a.state.FavouritesQuery)
							a.state.FavCursor = 0
							a.updateFavouritesFilter()
						} else {
							a.state.FavouritesSearch = false
						}
					case typedInputMatches(msg):
						text, _ := typedInputText(msg)
						a.state.FavouritesQuery += text
						a.state.FavCursor = 0
						a.updateFavouritesFilter()
					}
					return a, nil
				}
			}

		case models.ModeMounts:
			switch {
			case key.Matches(msg, a.keys.Esc), !a.state.MountsSearch && key.Matches(msg, a.keys.Mounts):
				a.state.Mode = models.ModeNormal
				a.state.MountsSearch = false
				a.state.MountsQuery = ""
				a.state.MountsFiltered = nil
				return a, nil
			case !a.state.MountsSearch && key.Matches(msg, a.keys.SearchMode):
				a.state.MountsSearch = true
				a.state.MountsQuery = ""
				a.state.MountCursor = 0
				a.updateMountsFilter()
				return a, nil
			case msg.Type == tea.KeyUp || key.Matches(msg, a.keys.FinderUp) || (!a.state.MountsSearch && key.Matches(msg, a.keys.Up)):
				max := len(a.mountsView()) - 1
				for i := 0; i < count && a.state.MountCursor > 0 && max >= 0; i++ {
					a.state.MountCursor--
				}
				return a, nil
			case msg.Type == tea.KeyDown || key.Matches(msg, a.keys.FinderDown) || (!a.state.MountsSearch && key.Matches(msg, a.keys.Down)):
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
				return a, a.loadDirectory(target, &directoryNavigation{Target: target, Source: a.captureHistory(), NormalMode: true, ErrorPrefix: "Cannot open mount: "})
			case msg.Type == tea.KeyCtrlU:
				a.state.MountsQuery = ""
				a.state.MountsSearch = true
				a.updateMountsFilter()
				return a, nil
			default:
				if a.state.MountsSearch {
					switch {
					case key.Matches(msg, a.keys.Backspace):
						if len(a.state.MountsQuery) > 0 {
							a.state.MountsQuery = removeLastRune(a.state.MountsQuery)
							a.state.MountCursor = 0
							a.updateMountsFilter()
						} else {
							a.state.MountsSearch = false
						}
					case typedInputMatches(msg):
						text, _ := typedInputText(msg)
						a.state.MountsQuery += text
						a.state.MountCursor = 0
						a.updateMountsFilter()
					}
					return a, nil
				}
			}

		case models.ModeFZF:
			switch {
			case key.Matches(msg, a.keys.Esc):
				a.closeFzf()
				return a, a.continueMacroPlayback()
			case key.Matches(msg, a.keys.FinderUp) || msg.Type == tea.KeyUp || msg.String() == "shift+tab":
				for i := 0; i < count && a.state.FzfCursor > 0; i++ {
					a.state.FzfCursor--
				}
			case key.Matches(msg, a.keys.FinderDown) || msg.Type == tea.KeyDown || msg.String() == "tab":
				a.moveFzfCursorDown(count)
			case key.Matches(msg, a.keys.Enter):
				if len(a.state.FzfResults) > 0 && a.state.FzfCursor < len(a.state.FzfResults) {
					target := a.state.FzfResults[a.state.FzfCursor]
					if a.state.FzfRecursive {
						return a.jumpToFoundPath(target)
					}
					a.closeFzf()
					// Resolve the name against the visible, sorted list.
					a.state.Search = ""
					if strings.HasPrefix(target, ".") {
						a.state.ShowHidden = true
					}
					a.applySearch()
					for i, f := range a.state.Files {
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
					return a, tea.Batch(a.triggerDebouncedPreview(), a.continueMacroPlayback())
				}
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.FzfQuery) > 0 {
					a.state.FzfQuery = removeLastRune(a.state.FzfQuery)
					a.state.FzfCursor = 0
					a.updateFzf()
				}
			case msg.String() == "ctrl+u":
				a.state.FzfQuery = ""
				a.state.FzfCursor = 0
				a.updateFzf()
			default:
				if text, ok := typedInputText(msg); ok {
					a.state.FzfQuery += text
					a.state.FzfCursor = 0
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
			case msg.Type == tea.KeyUp || key.Matches(msg, a.keys.FinderUp):
				if a.state.PaletteCursor > 0 {
					a.state.PaletteCursor--
				}
			case msg.Type == tea.KeyDown || key.Matches(msg, a.keys.FinderDown):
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
					if a.state.CommandUsageHistory[selectedName] < 1_000_000 {
						a.state.CommandUsageHistory[selectedName]++
					}
					a.persistCommandHistory()

					a.state.Mode = models.ModeNormal
					a.state.PaletteQuery = ""
					a.state.PaletteResults = nil
					a.state.PaletteCursor = 0
					if metadata, ok := a.commandMetadata(selectedName); ok && strings.HasPrefix(strings.TrimSpace(metadata.Args), "<") {
						a.startCommandMode(":" + selectedName + " ")
						return a, nil
					}

					// Execute the selected command
					return a.runCommand(selectedName)
				}
			case key.Matches(msg, a.keys.Backspace):
				if len(a.state.PaletteQuery) > 0 {
					a.state.PaletteQuery = removeLastRune(a.state.PaletteQuery)
				} else {
					a.state.Mode = models.ModeNormal
					a.state.PaletteQuery = ""
					a.state.PaletteResults = nil
					a.state.PaletteCursor = 0
				}
				results := a.commandPaletteCommands(a.state.PaletteQuery)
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
				if text, ok := typedInputText(msg); ok {
					a.state.PaletteQuery += text
					results := a.commandPaletteCommands(a.state.PaletteQuery)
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
			case msg.Type == tea.KeyUp:
				if a.state.MacroPlayCursor > 0 {
					a.state.MacroPlayCursor--
				}
			case msg.Type == tea.KeyDown:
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
					a.state.MacroPlayQuery = removeLastRune(a.state.MacroPlayQuery)
					a.state.MacroPlayCursor = 0
				} else {
					a.state.Mode = models.ModeNormal
					a.state.MacroPlayQuery = ""
					a.state.MacroPlayResults = nil
					a.state.MacroPlayCursor = 0
				}
				a.updateMacroPlayResults()
			default:
				if text, ok := typedInputText(msg); ok {
					a.state.MacroPlayQuery += text
					a.state.MacroPlayCursor = 0
					a.updateMacroPlayResults()
				}
			}

		case models.ModeShellOutput:
			switch {
			case key.Matches(msg, a.keys.Esc), key.Matches(msg, a.keys.Enter):
				a.state.Mode = models.ModeNormal
				a.state.ShellOutput = ""
				a.state.ShellCommand = ""
				a.state.ShellOutputOffset = 0
				return a, a.continueMacroPlayback()
			case key.Matches(msg, a.keys.CommandMode):
				a.startCommandMode(":")
				a.state.ShellOutput = ""
				a.state.ShellCommand = ""
				a.state.ShellOutputOffset = 0
				return a, nil
			case key.Matches(msg, a.keys.Up):
				a.scrollShellOutput(-1)
			case key.Matches(msg, a.keys.Down):
				a.scrollShellOutput(1)
			case msg.Type == tea.KeyPgUp:
				a.scrollShellOutput(-shellOutputGeometry(a.state).Rows)
			case msg.Type == tea.KeyPgDown:
				a.scrollShellOutput(shellOutputGeometry(a.state).Rows)
			case msg.Type == tea.KeyHome:
				a.state.ShellOutputOffset = 0
			case msg.Type == tea.KeyEnd:
				a.state.ShellOutputOffset = len(shellOutputRows(a.state))
				a.clampShellOutputOffset()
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
					a.state.MacroRecordingInput = removeLastRune(a.state.MacroRecordingInput)
					a.state.Message = fmt.Sprintf("Macro name: %s", a.state.MacroRecordingInput)
				}
			default:
				if text, ok := typedInputText(msg); ok {
					a.state.MacroRecordingInput += text
					a.state.Message = fmt.Sprintf("Macro name: %s", a.state.MacroRecordingInput)
				}
			}
		}
	}

	return a, nil
}

func permissionsChangeFeedback(path string, mode os.FileMode, goos string) string {
	if goos == "windows" {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	name := filepath.Base(path)
	if goos == "windows" {
		if mode.Perm()&0o200 == 0 {
			return "Marked " + name + " read-only"
		}
		return "Cleared read-only attribute for " + name
	}
	return fmt.Sprintf("Permissions set to %04o for %s", mode.Perm(), name)
}

func appendJobWarning(job *models.Job, warning string) {
	for _, existing := range job.Warnings {
		if existing == warning {
			return
		}
	}
	job.Warnings = append(job.Warnings, warning)
	if len(job.Warnings) > 8 {
		job.Warnings = append([]string(nil), job.Warnings[len(job.Warnings)-8:]...)
	}
}

func (a *App) applySearch() {
	selected := a.captureHistory().Selected
	if !a.allFilesSorted || a.allFilesSortMode != a.state.SortMode || a.allFilesReversed != a.state.SortReverse {
		sortFiles(a.state.AllFiles, a.state.SortMode, a.state.SortReverse)
		a.allFilesSorted = true
		a.allFilesSortMode = a.state.SortMode
		a.allFilesReversed = a.state.SortReverse
		a.allFilesSearchNames = nil
	}
	if len(a.allFilesSearchNames) != len(a.state.AllFiles) {
		a.allFilesSearchNames = make([]string, len(a.state.AllFiles))
		for i, file := range a.state.AllFiles {
			a.allFilesSearchNames[i] = strings.ToLower(file.Name)
		}
	}

	pattern := ""
	caseSensitive := false
	if len(a.state.Search) > 1 {
		pattern = a.state.Search[1:]
		caseSensitive = strings.IndexFunc(pattern, unicode.IsUpper) >= 0
		if !caseSensitive {
			pattern = strings.ToLower(pattern)
		}
	}
	capacity := len(a.state.AllFiles)
	if pattern != "" {
		capacity = min(capacity, 64)
	}
	files := make([]models.FileInfo, 0, capacity)
	showHiddenBySearch := strings.HasPrefix(pattern, ".")
	for i, file := range a.state.AllFiles {
		if !a.state.ShowHidden && strings.HasPrefix(file.Name, ".") && !showHiddenBySearch {
			continue
		}
		if pattern != "" {
			name := a.allFilesSearchNames[i]
			if caseSensitive {
				name = file.Name
			}
			if !strings.Contains(name, pattern) {
				continue
			}
		}
		files = append(files, file)
	}
	a.state.Files = files

	if len(a.state.Files) == 0 {
		a.state.Cursor = 0
	} else if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}

	selectedFound := false
	for i, file := range a.state.Files {
		if file.Name == selected {
			a.state.Cursor = i
			selectedFound = true
			break
		}
	}
	if pattern != "" && !selectedFound {
		a.state.Cursor = 0
		a.state.Offset = 0
	}

	if a.state.Cursor >= len(a.state.Files) {
		a.state.Cursor = len(a.state.Files) - 1
	}
	if a.state.Cursor < 0 {
		a.state.Cursor = 0
	}
	pageSize := fileListPageSize(a.state)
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
	if mode == "ext" {
		sortFilesByExtension(files, reverse)
		return
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		comparison := 0
		switch mode {
		case "size":
			comparison = cmp.Compare(files[j].Size, files[i].Size)
		case "time":
			comparison = files[j].ModTime.Compare(files[i].ModTime)
		case "ext":
			comparison = util.CompareFolded(filepath.Ext(files[i].Name), filepath.Ext(files[j].Name))
		}
		if comparison == 0 {
			comparison = util.NaturalCompare(files[i].Name, files[j].Name)
		}
		if comparison == 0 {
			comparison = strings.Compare(files[i].Name, files[j].Name)
		}
		if reverse {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortFilesByExtension(files []models.FileInfo, reverse bool) {
	if extensionFilesAreOrdered(files, reverse) {
		return
	}
	if extensionCardinalityIsHigh(files) {
		sortFilesByExtensionComparator(files, reverse)
		return
	}
	type groupKey struct {
		directory bool
		extension string
	}
	type extensionGroup struct {
		key   groupKey
		count int
		files []int
	}

	groups := make([]extensionGroup, 0)
	groupIndexes := make(map[groupKey]int)
	foldedExtensions := make(map[string]string)
	maxGroups := max(32, len(files)/32)
	fileGroups := make([]int, len(files))
	for i, file := range files {
		extension := filepath.Ext(file.Name)
		folded, ok := foldedExtensions[extension]
		if !ok {
			folded = strings.ToLower(extension)
			foldedExtensions[extension] = folded
		}
		key := groupKey{directory: file.IsDir, extension: folded}
		index, ok := groupIndexes[key]
		if !ok {
			index = len(groups)
			groupIndexes[key] = index
			groups = append(groups, extensionGroup{key: key})
			if len(groups) > maxGroups {
				sortFilesByExtensionComparator(files, reverse)
				return
			}
		}
		fileGroups[i] = index
		groups[index].count++
	}
	for i := range groups {
		groups[i].files = make([]int, 0, groups[i].count)
	}
	for i, groupIndex := range fileGroups {
		groups[groupIndex].files = append(groups[groupIndex].files, i)
	}

	sort.Slice(groups, func(i, j int) bool {
		left, right := groups[i].key, groups[j].key
		if left.directory != right.directory {
			return left.directory
		}
		comparison := util.CompareFolded(left.extension, right.extension)
		if reverse {
			return comparison > 0
		}
		return comparison < 0
	})

	orderedIndexes := make([]int, 0, len(files))
	for _, group := range groups {
		sort.SliceStable(group.files, func(i, j int) bool {
			left, right := files[group.files[i]].Name, files[group.files[j]].Name
			comparison := util.NaturalCompare(left, right)
			if comparison == 0 {
				comparison = strings.Compare(left, right)
			}
			if reverse {
				return comparison > 0
			}
			return comparison < 0
		})
		orderedIndexes = append(orderedIndexes, group.files...)
	}
	visited := make([]bool, len(files))
	for start, source := range orderedIndexes {
		if visited[start] {
			continue
		}
		if source == start {
			visited[start] = true
			continue
		}
		original := files[start]
		current := start
		for {
			visited[current] = true
			next := orderedIndexes[current]
			if next == start {
				files[current] = original
				break
			}
			files[current] = files[next]
			current = next
		}
	}
}

func extensionCardinalityIsHigh(files []models.FileInfo) bool {
	const sampleSize = 256
	if len(files) < sampleSize {
		return false
	}
	unique := make(map[string]struct{}, sampleSize)
	foldedExtensions := make(map[string]string)
	for sample := 0; sample < sampleSize; sample++ {
		index := sample * len(files) / sampleSize
		rawExtension := filepath.Ext(files[index].Name)
		extension, ok := foldedExtensions[rawExtension]
		if !ok {
			extension = strings.ToLower(rawExtension)
			foldedExtensions[rawExtension] = extension
		}
		unique[extension] = struct{}{}
	}
	return len(unique)*100 >= sampleSize*99
}

func extensionFilesAreOrdered(files []models.FileInfo, reverse bool) bool {
	for i := 1; i < len(files); i++ {
		left, right := files[i-1], files[i]
		if left.IsDir != right.IsDir {
			if right.IsDir {
				return false
			}
			continue
		}
		comparison := util.CompareFolded(filepath.Ext(left.Name), filepath.Ext(right.Name))
		if comparison == 0 {
			comparison = util.NaturalCompare(left.Name, right.Name)
		}
		if comparison == 0 {
			comparison = strings.Compare(left.Name, right.Name)
		}
		if reverse {
			comparison = -comparison
		}
		if comparison > 0 {
			return false
		}
	}
	return true
}

func sortFilesByExtensionComparator(files []models.FileInfo, reverse bool) {
	type extensionSortKey struct {
		index     int
		extension string
	}
	keys := make([]extensionSortKey, len(files))
	for index, file := range files {
		keys[index] = extensionSortKey{index: index, extension: strings.ToLower(filepath.Ext(file.Name))}
	}
	slices.SortFunc(keys, func(left, right extensionSortKey) int {
		leftFile, rightFile := files[left.index], files[right.index]
		if leftFile.IsDir != rightFile.IsDir {
			if leftFile.IsDir {
				return -1
			}
			return 1
		}
		comparison := strings.Compare(left.extension, right.extension)
		if comparison == 0 {
			comparison = util.NaturalCompare(leftFile.Name, rightFile.Name)
		}
		if comparison == 0 {
			comparison = strings.Compare(leftFile.Name, rightFile.Name)
		}
		if reverse {
			comparison = -comparison
		}
		if comparison == 0 {
			return cmp.Compare(left.index, right.index)
		}
		return comparison
	})

	// Apply the sorted index permutation in place, avoiding a second full-sized
	// FileInfo slice for high-cardinality directories.
	visited := make([]bool, len(files))
	for start, key := range keys {
		if visited[start] {
			continue
		}
		if key.index == start {
			visited[start] = true
			continue
		}
		original := files[start]
		current := start
		for {
			visited[current] = true
			next := keys[current].index
			if next == start {
				files[current] = original
				break
			}
			files[current] = files[next]
			current = next
		}
	}
}

func (a *App) updateFzf() {
	if a.fzfIndex == nil {
		a.state.FzfResults = nil
		a.state.FzfMatchCount = 0
		return
	}
	a.state.FzfResults, a.state.FzfMatchCount = a.fzfIndex.FindTop(a.state.FzfQuery, fzfResultPageSize)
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
		a.state.MacroPlayResults = search.FuzzyFind(names, a.state.MacroPlayQuery)
	}
	if a.state.MacroPlayCursor >= len(a.state.MacroPlayResults) {
		a.state.MacroPlayCursor = len(a.state.MacroPlayResults) - 1
		if a.state.MacroPlayCursor < 0 {
			a.state.MacroPlayCursor = 0
		}
	}
}

func filterList(items []string, query string) []string {
	query = strings.TrimSpace(query)
	if query == "" {
		return append([]string(nil), items...)
	}
	return search.FuzzyFind(items, query)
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

func (a *App) saveFavourites() error {
	if !a.configWritable || a.configPath == "" {
		return fmt.Errorf("config persistence is disabled")
	}
	return config.SaveFavourites(a.configPath, a.state.Favourites)
}

func (a *App) doPaste(action string) tea.Cmd {
	if a.state.CheckingOverwrites || a.state.PlanningPaste {
		a.state.Message = "Paste operation already in progress"
		return nil
	}
	a.state.Mode = models.ModeNormal
	cwd := a.state.Cwd
	a.setPasteAction(action)
	a.lastFileAction = func() tea.Cmd { return a.doPaste(action) }
	opts := fileOpOptionsFromConfig(a.fileOps)
	opts.FromPaste = true
	staged := make(map[string]bool, len(a.state.Staged))
	for source, selected := range a.state.Staged {
		staged[source] = selected
	}
	a.pastePlanSequence++
	sequence := a.pastePlanSequence
	ctx, cancel := context.WithCancel(context.Background())
	a.pastePlanCancel = cancel
	a.state.PlanningPaste = true
	return func() tea.Msg {
		items, renamed, err := planPasteItemsContext(ctx, action, cwd, staged)
		return pastePlanMsg{Sequence: sequence, Action: action, Cwd: cwd, Items: items, Renamed: renamed, Opts: opts, Err: err}
	}
}

func (a *App) setPasteAction(action string) {
	if action != "move" {
		action = "copy"
	}
	a.lastPasteAction = action
	a.state.StagedAction = action
}

func (a *App) startPasteItems(action, cwd string, items []jobItem, opts FileOpOptions) tea.Cmd {
	opts.FromPaste = true
	start := func() tea.Cmd {
		if a.extensions != nil {
			payload := map[string]any{"event": "before-copy", "cwd": cwd, "action": action, "item_count": len(items)}
			return a.extensions.requestBeforeCopy(action, items, opts, payload)
		}
		job, cmd := startJobWithTargets(action, items, opts)
		if job == nil || cmd == nil {
			a.state.Message = "Nothing to paste"
			return nil
		}
		job.StagedSources = stagedSourcesForJob(a, items)
		captureJobPathState(job, a)
		a.state.Jobs = append(a.state.Jobs, job)
		for _, item := range items {
			delete(a.state.Staged, item.src)
		}
		return cmd
	}
	return a.confirmOverwrite(action, items, opts, start)
}

func (a *App) confirmOverwrite(action string, items []jobItem, opts FileOpOptions, start func() tea.Cmd) tea.Cmd {
	a.overwriteSequence++
	sequence := a.overwriteSequence
	if a.overwriteCancel != nil {
		a.overwriteCancel()
		a.overwriteCancel = nil
	}
	if opts.DryRun || opts.ConflictPolicy != fs.ConflictOverwrite {
		a.state.CheckingOverwrites = false
		return start()
	}
	a.state.CheckingOverwrites = true
	ctx, cancel := context.WithCancel(context.Background())
	a.overwriteCancel = cancel
	return func() tea.Msg {
		existing, states, err := existingTargets(ctx, items)
		return overwriteCheckMsg{Sequence: sequence, Action: action, Existing: existing, States: states, Items: items, Opts: opts, Err: err, Start: start}
	}
}

func existingTargets(ctx context.Context, items []jobItem) ([]string, map[string]os.FileInfo, error) {
	conflicts := make([]string, 0)
	states := make(map[string]os.FileInfo, len(items))
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if item.dst == "" {
			continue
		}
		if info, err := os.Lstat(item.dst); err == nil {
			conflicts = append(conflicts, item.dst)
			states[item.dst] = info
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("inspect %q: %w", item.dst, err)
		}
	}
	return conflicts, states, nil
}

func overwriteTargetsChanged(items []jobItem, expected map[string]os.FileInfo) (bool, error) {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.dst == "" || seen[item.dst] {
			continue
		}
		seen[item.dst] = true
		current, err := os.Lstat(item.dst)
		previous, existed := expected[item.dst]
		if errors.Is(err, os.ErrNotExist) {
			if existed {
				return true, nil
			}
			continue
		}
		if err != nil {
			return false, fmt.Errorf("inspect %q: %w", item.dst, err)
		}
		if !existed || !os.SameFile(previous, current) || previous.Size() != current.Size() || !previous.ModTime().Equal(current.ModTime()) || previous.Mode() != current.Mode() {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) deleteSelectedToTrash() tea.Cmd {
	if len(a.state.Files) == 0 || a.state.Cursor >= len(a.state.Files) {
		return nil
	}
	f := a.state.Files[a.state.Cursor]
	target := filepath.Join(a.state.Cwd, f.Name)
	a.setAsyncTrashConfirmation(fmt.Sprintf("Move %s to trash?", filepath.Base(target)), []string{target}, "Moved to trash", "Moving to trash…")
	return nil
}

func (a *App) startPreviewUpdate() tea.Cmd {
	if a.previewCtxCancel != nil {
		a.previewCtxCancel()
	}

	a.previewSeq++
	ctx, cancel := context.WithCancel(context.Background())
	a.previewCtx = ctx
	a.previewCtxCancel = cancel

	return a.updatePreview(ctx, a.previewSeq)
}

func (a *App) View() string {
	var rendered string
	if a.showKeyHelp {
		rendered = renderKeyHelpOverlay(a.state, a.hints, a.leaderAction)
	} else if a.state.ConfirmAction != "" {
		rendered = renderConfirmationPopup(a.state)
	} else {
		// Render mode-specific overlays.
		switch a.state.Mode {
		case models.ModeCommandPalette:
			popup := renderCommandPaletteWithMetadata(a.state, a.hints, a.commandMetadata)
			rendered = lipgloss.Place(a.state.Width, a.state.Height, lipgloss.Center, lipgloss.Center, popup)
		case models.ModeMacroRecord:
			popup := renderMacroRecordingPrompt(a.state)
			rendered = lipgloss.Place(a.state.Width, a.state.Height, lipgloss.Center, lipgloss.Center, popup)
		case models.ModeMacroPlay:
			popup := renderMacroPlayOverlay(a.state, a.hints)
			rendered = lipgloss.Place(a.state.Width, a.state.Height, lipgloss.Center, lipgloss.Center, popup)
		default:
			rendered = renderMillerLayout(a.state, a.hints)
		}
	}
	return applyConfiguredBackground(rendered, a.state.Width, a.state.Height)
}

func (a *App) goUpDir() (tea.Model, tea.Cmd) {
	parent := filepath.Dir(a.state.Cwd)
	if parent == a.state.Cwd {
		return a, nil // Already at root
	}

	currentDirName := filepath.Base(a.state.Cwd)
	return a, a.loadDirectory(parent, &directoryNavigation{Target: parent, Source: a.captureHistory(), Select: currentDirName})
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
	return a, a.loadDirectory(newPath, &directoryNavigation{Target: newPath, Source: a.captureHistory(), EnterName: selected.Name})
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
	cmds = append(cmds, fetchGitStatusCmd(ctx, a.state.Cwd, selectedFile, a.state.GitStatus, token))

	geometry := calculateMillerGeometry(a.state)

	if !geometry.PreviewVisible || len(a.state.Files) == 0 || a.state.Cursor >= len(a.state.Files) {
		return tea.Batch(cmds...)
	}

	file := a.state.Files[a.state.Cursor]
	if file.IsDir {
		return tea.Batch(cmds...)
	}
	ext := strings.ToLower(filepath.Ext(file.Name))
	isImage := false
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".svg":
		isImage = true
	}
	if a.extensions != nil {
		if providerCmd := a.extensions.previewCmd(ctx, a.state.Cwd, file.Name, token, a.state.ShowPreviewText); providerCmd != nil {
			cmds = append(cmds, providerCmd)
			return tea.Batch(cmds...)
		}
	}

	if !isImage {
		if !a.state.ShowPreviewText {
			return tea.Batch(cmds...)
		}
		previewPath := filepath.Join(a.state.Cwd, file.Name)
		if supportsArchivePreview(file.Name) {
			cmds = append(cmds, archivePreviewCmd(ctx, previewPath, token))
		} else {
			cmds = append(cmds, textPreviewCmd(ctx, previewPath, token))
		}
		return tea.Batch(cmds...)
	}

	previewPath := filepath.Join(a.state.Cwd, file.Name)
	cmds = append(cmds, func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}

		kittenPath := getKittenPath()
		if kittenPath != "" {
			// Use the same layout geometry as the renderer so Kitty respects Lua
			// column ratios, hidden chrome, and stacked narrow-terminal previews.
			x, y := geometry.PreviewX, geometry.PreviewY
			w, h := geometry.PreviewContentWidth, geometry.PreviewContentHeight
			if w > 0 && h > 0 {
				placeArg := fmt.Sprintf("%dx%d@%dx%d", w, h, x, y)
				kittenCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				previewCmd := exec.CommandContext(kittenCtx, kittenPath, "icat", "--transfer-mode=memory", "--place", placeArg, previewPath)
				previewCmd.Stdout = os.Stdout
				if err := previewCmd.Run(); err == nil {
					return PreviewImageMsg{Token: token}
				}
				if ctx.Err() != nil {
					return nil
				}
			}
		}

		infoText, err := renderImagePreviewText(ctx, previewPath, geometry.PreviewWidth, geometry.PreviewBoxHeight)
		if err != nil {
			return PreviewErrorMsg{Token: token, Err: err}
		}
		return PreviewDiffMsg{Token: token, Diff: infoText}
	})

	return tea.Batch(cmds...)
}

func renderImagePreviewText(ctx context.Context, path string, width int, height int) (string, error) {
	if chafaPath, err := exec.LookPath("chafa"); err == nil && chafaPath != "" {
		sizeArg := fmt.Sprintf("%dx%d", width, height)
		chafaCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		cmd := exec.CommandContext(chafaCtx, chafaPath, "-s", sizeArg, path)
		out, _, stdoutExceeded, _, runErr := runCommandBounded(cmd, maxExternalStdout, maxExternalStderr)
		cancel()
		if runErr == nil && !stdoutExceeded && out != "" {
			return out, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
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
				a.state.Message = "Finding Git root…"
				return a, findGitRootCmd(a.state.Cwd)
			case "f":
				return a, a.openRecursiveFinder(false, true)
			}
			return a, nil
		case "y":
			switch keyStr {
			case "y":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					absPath := filepath.Join(a.state.Cwd, f.Name)
					a.state.Staged[absPath] = true
					a.setPasteAction("copy")
					a.state.Message = "Yanked (staged) " + f.Name
				}
			case "m":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					absPath := filepath.Join(a.state.Cwd, f.Name)
					a.state.Staged[absPath] = true
					a.setPasteAction("move")
					a.state.Message = "Staged for move (all staged items): " + f.Name
				}
			case "p":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					path := filepath.Join(a.state.Cwd, f.Name)
					return a, a.copyToClipboard("path", path)
				}
			case "n":
				if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
					f := a.state.Files[a.state.Cursor]
					return a, a.copyToClipboard("filename", f.Name)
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
					a.setAsyncFileConfirmationWithStaging(fmt.Sprintf("Permanently delete %s?", filepath.Base(target)), models.ConfirmTierHigh, "DELETE", "Permanently deleted", "Deleting permanently…", []string{target}, func() error {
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
			case "z":
				a.state.ShowSizes = !a.state.ShowSizes
				if a.state.ShowSizes {
					a.state.Message = "File sizes shown"
				} else {
					a.state.Message = "File sizes hidden"
				}
			}
			return a, a.triggerDebouncedPreview()
		}
	}

	switch keyStr {
	case "g":
		a.state.PendingKey = "g"
		a.state.Message = "[g] g:top h:home r:root R:git-root f:project-find"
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
		a.state.Message = "[s] n:name s:size m:time e:ext r:reverse z:file-size-column"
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
		if len(a.state.Files) == 0 {
			a.state.Message = "No items to select"
			return a, nil
		}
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
	case "n":
		if len(a.state.Search) > 1 {
			return a, a.cycleFilteredSelection(count, pageSize)
		}
	case "N":
		if len(a.state.Search) > 1 {
			return a, a.cycleFilteredSelection(-count, pageSize)
		}
	}

	return nil, nil
}

func (a *App) cycleFilteredSelection(steps, pageSize int) tea.Cmd {
	if len(a.state.Files) == 0 {
		return nil
	}
	length := len(a.state.Files)
	a.state.Cursor = (a.state.Cursor + steps%length + length) % length
	if a.state.Cursor < a.state.Offset {
		a.state.Offset = a.state.Cursor
	} else if a.state.Cursor >= a.state.Offset+pageSize {
		a.state.Offset = a.state.Cursor - pageSize + 1
	}
	return a.triggerDebouncedPreview()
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
		a.setPasteAction("copy")
		a.state.Mode = models.ModeNormal
		a.state.Message = fmt.Sprintf("Yanked (staged) %d items", end-start+1)
		return a, nil

	case "m":
		start := min(a.state.VisualAnchor, a.state.Cursor)
		end := max(a.state.VisualAnchor, a.state.Cursor)
		for i := start; i <= end && i < len(a.state.Files); i++ {
			absPath := filepath.Join(a.state.Cwd, a.state.Files[i].Name)
			a.state.Staged[absPath] = true
		}
		a.setPasteAction("move")
		a.state.Mode = models.ModeNormal
		a.state.Message = fmt.Sprintf("Staged %d items for move; p moves all staged items", end-start+1)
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
			a.setAsyncTrashConfirmation(fmt.Sprintf("Move %d visual selection items to trash?", len(targets)), targets, "Moved selection to trash", "Moving selection to trash…")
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
		a.state.PendingSelect = ""
		return a, nil

	case "enter":
		if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
			oldName := a.state.Files[a.state.Cursor].Name
			newName := a.state.RenameInput
			if newName != "" && newName != oldName {
				cwd := a.state.Cwd
				src := filepath.Join(cwd, oldName)
				a.state.Mode = models.ModeNormal
				a.state.RenameInput = ""
				a.state.PendingSelect = newName
				a.state.Message = "Renaming…"
				return a, func() tea.Msg {
					return fileMutationMsg{
						Action:             fmt.Sprintf("Renamed %s to %s", oldName, newName),
						Cwd:                cwd,
						Err:                fs.Rename(src, newName),
						RestoreRenameInput: newName,
						StagedFrom:         src,
						StagedTo:           filepath.Join(cwd, newName),
					}
				}
			}
		}
		a.state.Mode = models.ModeNormal
		return a, nil

	case "backspace":
		if len(a.state.RenameInput) > 0 {
			a.state.RenameInput = removeLastRune(a.state.RenameInput)
		}
		return a, nil

	default:
		if text, ok := typedInputText(msg); ok {
			a.state.RenameInput += text
		}
		return a, nil
	}
}

func (a *App) changeDirTo(target string) (tea.Model, tea.Cmd) {
	cleanTarget := filepath.Clean(target)
	return a, a.loadDirectory(cleanTarget, &directoryNavigation{Target: cleanTarget, Source: a.captureHistory()})
}

func (a *App) resetGitState() {
	a.state.IsGitRepo = false
	a.state.GitStatus = nil
	a.state.GitBranch = ""
	a.state.GitConflicts = nil
	a.state.GitIgnored = nil
	a.state.GitRepoRoot = ""
	a.state.GitChanges = nil
	a.state.GitChangeCursor = 0
}
