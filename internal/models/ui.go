package models

type ConfirmTier int

const (
	ConfirmTierLow ConfirmTier = iota
	ConfirmTierMedium
	ConfirmTierHigh
)

type Mode int

const (
	ModeNormal Mode = iota
	ModeCommand
	ModeNewItem
	ModeSearch
	ModeFZF
	ModeFavourites
	ModeMounts
	ModeGitConflict
	ModeCommandPalette
	ModeMacroRecord
	ModeMacroPlay
	ModeShellOutput
	ModeRename
	ModeVisual
)

type JobStatus int

const (
	JobStatusRunning JobStatus = iota
	JobStatusPaused
	JobStatusCompleted
	JobStatusFailed
)

type Job struct {
	ID               string
	Action           string // "copy", "move"
	Total            int
	Completed        int
	Status           JobStatus
	Error            string
	TotalBytes       int64 // Total bytes to process
	BytesProcessed   int64 // Bytes processed so far
	SpeedBytesPerSec float64
	ETASeconds       int64
	CurrentFile      string
	StartedAt        int64 // Unix timestamp when job started
	UpdatedAt        int64 // Unix timestamp of latest progress
	DryRun           bool
	ConflictPolicy   string
	BufferSize       int
	Workers          int
	RetryLimit       int
	Resume           bool
	Warnings         []string
}

type NavMark struct {
	Cwd    string
	Cursor int
}

type UIState struct {
	Cwd               string
	AllFiles          []FileInfo
	Files             []FileInfo
	ParentFiles       []FileInfo
	ChildFiles        []FileInfo
	Cursor            int
	Mode              Mode
	Command           string
	NewItemInput      string
	CommandHistory    []string
	HistoryIndex      int
	Search            string
	FzfQuery          string
	FzfCursor         int
	FzfResults        []string
	Staged            map[string]bool // Absolute paths
	ConfirmAction     string
	ConfirmDestructor func() error
	ConfirmInput      string
	ConfirmRequired   string
	ConfirmTier       ConfirmTier
	GitStatus         map[string]string // File relative path -> git status code
	GitIgnored        map[string]bool
	IsGitRepo         bool
	Favourites        []string
	FavCursor         int
	FavouritesQuery   string
	FavouritesFiltered []string
	FavouritesSearch  bool
	Mounts            []string
	MountCursor       int
	MountsQuery       string
	MountsFiltered    []string
	MountsSearch      bool
	GitBranch         string
	GitConflicts      []string
	GitConflictCursor int
	PendingSelect     string
	Jobs              []*Job
	ShowJobQueue      bool
	Width             int
	Height            int
	Message           string // Status bar message/error
	QuietMode         bool
	NoNoiseMode       bool
	MinimalChrome     bool
	Offset            int    // Scroll offset
	ShowPreview       bool   // Toggle preview modal
	ShowPreviewText   bool   // Toggle preview text in footer
	ShowIcons         bool   // Toggle file icons in lists
	PreviewImageError string // Error message for image preview
	PreviewDiffText   string
	ShellOutput       string
	ShellCommand      string

	// Command Palette
	PaletteQuery        string         // Search query in palette
	PaletteResults      []string       // Filtered command names
	PaletteCursor       int            // Current selection in palette
	CommandUsageHistory map[string]int // Track command usage frequency

	// Macro Recording
	IsMacroRecording      bool
	MacroRecordingName    string
	MacroRecordedCommands []string
	MacroRecordingInput   string // Input for macro name/description

	// Macro Play
	MacroPlayResults []string
	MacroPlayCursor  int
	MacroPlayQuery   string

	// Vim UX fields
	RenameInput  string
	VisualAnchor int
	ShowHidden   bool
	PendingKey   string
	SortMode     string // "name", "size", "time", "ext"
	SortReverse  bool

	// File chooser modes
	ChooseFile  bool
	ChooseDir   bool
	ChooseMulti bool
	ChosenPaths []string
}
