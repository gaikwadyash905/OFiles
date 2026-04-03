package models

type Mode int

const (
	ModeNormal Mode = iota
	ModeCommand
	ModeSearch
	ModeFZF
	ModeFavourites
	ModeMounts
	ModePastePrompt
)

type JobStatus int

const (
	JobStatusRunning JobStatus = iota
	JobStatusPaused
	JobStatusCompleted
	JobStatusFailed
)

type Job struct {
	ID        string
	Action    string // "copy", "move"
	Total     int
	Completed int
	Status    JobStatus
	Error     string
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
	CommandHistory    []string
	HistoryIndex      int
	Search            string
	FzfQuery          string
	FzfCursor         int
	FzfResults        []string
	Staged            map[string]bool // Absolute paths
	ConfirmAction     string
	ConfirmDestructor func() error
	GitStatus         map[string]string // File relative path -> git status code
	IsGitRepo         bool
	Favourites        []string
	FavCursor         int
	Mounts            []string
	MountCursor       int
	PendingSelect     string
	Jobs              []*Job
	ShowJobQueue      bool
	Width             int
	Height            int
	Message           string // Status bar message/error
	Offset            int    // Scroll offset
	ShowPreview       bool   // Toggle preview modal
	ShowPreviewText   bool   // Toggle preview text in footer
	PreviewImageError string // Error message for image preview
	PreviewDiffText   string
}
