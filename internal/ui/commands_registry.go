package ui

import (
	"sort"

	"github.com/gaikwadyash905/OFiles/internal/search"
)

// CommandMetadata defines a single command with its help text and argument spec.
type CommandMetadata struct {
	Name          string   // e.g., "cd", "cp", "macro"
	Aliases       []string // Alternative names (e.g., {"q", "quit"})
	Description   string   // Short help text
	Args          string   // Argument description (e.g., "<source> <dest>")
	Category      string   // "navigation", "file-ops", "macro", "view", etc.
	Advanced      bool     // Available by search, omitted from the default palette
	IsHidden      bool     // Don't show in palette
	IsDestructive bool     // Mark destructive actions
}

// CommandRegistry holds all available commands.
var CommandRegistry = map[string]CommandMetadata{
	// Navigation
	"pin":     {Name: "pin", Description: "Pin the current folder as a numbered favourite", Category: "navigation"},
	"jump":    {Name: "jump", Description: "Jump to a numbered favourite, or browse favourites", Args: "[1-9]", Category: "navigation"},
	"lazygit": {Name: "lazygit", Description: "Open Lazygit here; return to OFiles on exit", Category: "app"},
	"cd": {
		Name:        "cd",
		Description: "Change directory",
		Args:        "<path>",
		Category:    "navigation",
	},
	"refresh": {
		Name: "refresh", Description: "Reload the current folder", Category: "navigation",
	},
	"reload-config": {
		Name: "reload-config", Description: "Reload configuration; keep current settings if invalid", Category: "app",
	},
	"profile": {
		Name: "profile", Description: "List or apply an installed Lua profile for this session", Args: "[name]", Category: "app",
	},
	"theme": {
		Name: "theme", Description: "List or apply an installed Lua palette for this session", Args: "[name]", Category: "app",
	},
	"config": {
		Name: "config", Description: "Open your Lua configuration in the editor", Category: "app",
	},
	"history-clear": {
		Name: "history-clear", Description: "Clear saved command history", Category: "app",
	},
	"copy-diagnostics": {
		Name: "copy-diagnostics", Description: "Copy terminal and active UI details for troubleshooting", Category: "app",
	},
	"shell": {
		Name: "shell", Description: "Open an interactive shell in the current directory", Category: "app",
	},
	"trash": {
		Name: "trash", Description: "Open Trash for the current or given volume", Args: "[directory]", Category: "navigation",
	},
	"back": {
		Name:        "back",
		Description: "Go back in history",
		Args:        "",
		Category:    "navigation",
		IsHidden:    true, // Use keybind instead
	},
	"forward": {
		Name:        "forward",
		Description: "Go forward in history",
		Args:        "",
		Category:    "navigation",
		IsHidden:    true, // Use keybind instead
	},
	"gs": {
		Name: "gs", Aliases: []string{"git-status"}, Description: "Show Git status and refresh the diff preview", Category: "git",
	},
	"ga": {
		Name: "ga", Advanced: true, Aliases: []string{"git-add"}, Description: "Stage all changes to the selected file", Category: "git",
	},
	"ghs": {
		Name: "ghs", Advanced: true, Aliases: []string{"git-stage-hunk"}, Description: "Stage a selected diff hunk", Args: "[hunk-number]", Category: "git",
	},
	"gu": {
		Name: "gu", Advanced: true, Aliases: []string{"git-unstage"}, Description: "Unstage all changes to the selected file", Category: "git",
	},
	"ghu": {
		Name: "ghu", Advanced: true, Aliases: []string{"git-unstage-hunk"}, Description: "Unstage a selected diff hunk", Args: "[hunk-number]", Category: "git",
	},
	"gopen": {
		Name: "gopen", Advanced: true, Aliases: []string{"git-open"}, Description: "Open the selected Git diff in a difftool", Category: "git",
	},
	"gconflicts": {
		Name: "gconflicts", Advanced: true, Aliases: []string{"git-conflicts"}, Description: "Browse merge conflicts", Category: "git",
	},
	"gfiles": {
		Name: "gfiles", Aliases: []string{"git-files"}, Description: "Browse changed files across the Git worktree", Category: "git",
	},
	"gbr": {
		Name: "gbr", Advanced: true, Aliases: []string{"git-branch"}, Description: "List Git branches", Category: "git",
	},
	"gco": {
		Name: "gco", Advanced: true, Aliases: []string{"git-switch"}, Description: "Switch Git branches", Args: "<branch>", Category: "git",
	},
	"gcb": {
		Name: "gcb", Advanced: true, Aliases: []string{"git-create"}, Description: "Create and switch to a Git branch", Args: "<branch> [start-point]", Category: "git",
	},
	"gd": {
		Name: "gd", Advanced: true, Aliases: []string{"git-difftool"}, Description: "Open the selected Git diff in a difftool", Category: "git",
	},

	// File Operations
	"cp": {
		Name:        "cp",
		Description: "Copy file or directory",
		Args:        "<source> <dest>",
		Category:    "file-ops",
	},
	"mv": {
		Name:        "mv",
		Description: "Move or rename",
		Args:        "<source> <dest>",
		Category:    "file-ops",
	},
	"del": {
		Name:          "del",
		Description:   "Move to trash",
		Args:          "<path>",
		Category:      "file-ops",
		IsDestructive: true,
	},
	"restore": {
		Name:        "restore",
		Description: "Restore an item from trash to its original path",
		Args:        "[trashed-path]",
		Category:    "file-ops",
	},
	"pdel": {
		Name:          "pdel",
		Description:   "Permanently delete",
		Args:          "<path>",
		Category:      "file-ops",
		IsDestructive: true,
	},
	"rename": {
		Name:        "rename",
		Description: "Rename file",
		Args:        "<old> <new>",
		Category:    "file-ops",
	},
	"chmod": {
		Name:          "chmod",
		Description:   "Set octal permissions on selected, staged, or named paths",
		Args:          "<mode> [path...]",
		Category:      "file-ops",
		IsDestructive: true,
	},
	"undo": {
		Name:        "undo",
		Description: "Undo permission changes, rename, Trash, eligible moves, and backed-up file overwrites (repeat for earlier operations)",
		Category:    "file-ops",
	},
	"stage-all": {
		Name: "stage-all", Description: "Stage every visible item in the current list", Category: "file-ops",
	},
	"unstage-all": {
		Name: "unstage-all", Description: "Unstage every visible item in the current list", Category: "file-ops",
	},
	"rename-regex": {
		Name:        "rename-regex",
		Description: "Regex-rename staged files in the current directory",
		Args:        "<pattern> <replacement>",
		Category:    "file-ops",
	},
	"mkdir": {
		Name:        "mkdir",
		Description: "Create directory",
		Args:        "<path>...",
		Category:    "file-ops",
	},
	"touch": {
		Name:        "touch",
		Description: "Create file",
		Args:        "<path>...",
		Category:    "file-ops",
	},
	"ln": {
		Name: "ln", Aliases: []string{"symlink"}, Description: "Create a symbolic link", Args: "<target> [link-path]", Category: "file-ops",
	},
	"N": {
		Name:        "N",
		Aliases:     []string{"n"},
		Description: "Create file/dir (n for file, dir/ for directory)",
		Args:        "<path>...",
		Category:    "file-ops",
	},

	// View/Preview
	"view": {
		Name:        "view",
		Description: "Toggle preview or open file",
		Args:        "[path]",
		Category:    "view",
	},
	"fzf": {
		Name:        "fzf",
		Description: "Fuzzy search files",
		Args:        "",
		Category:    "view",
	},
	"find": {
		Name:        "find",
		Description: "Fuzzy search paths under the current directory",
		Args:        "[--project] [--all]",
		Category:    "navigation",
	},
	"mounts": {
		Name:        "mounts",
		Aliases:     []string{"drives"},
		Description: "Browse mounted drives",
		Args:        "",
		Category:    "view",
	},
	"set": {
		Name: "set", Description: "Change a runtime display or sort option", Args: "hidden|nohidden|icons|noicons|sizes|nosizes|previewtext|nopreviewtext|sort=<name|size|time|ext>", Category: "view",
	},
	"help": {
		Name: "help", Aliases: []string{"h"}, Description: "Toggle key help", Category: "app",
	},
	"write": {
		Name: "write", Aliases: []string{"w"}, Description: "Save runtime settings", Category: "app",
	},
	"wq": {
		Name: "wq", Aliases: []string{"x"}, Description: "Save runtime settings and quit", Category: "app",
	},
	"edit": {
		Name: "edit", Aliases: []string{"e"}, Description: "Open the selected file externally", Args: "[path]", Category: "app",
	},
	"open-with": {
		Name: "open-with", Description: "Open the selected file with a one-off command", Args: "<program> [args...]", Category: "app",
	},
	"preview": {
		Name: "preview", Aliases: []string{"vs", "sp"}, Description: "Toggle the preview panel", Category: "view",
	},

	// Macros & Workflows
	"macro": {
		Name:        "macro",
		Advanced:    true,
		Description: "record|play|list|delete <name> [commands...]",
		Args:        "<action> <name> [args...]",
		Category:    "macro",
	},
	"workflow": {
		Name:        "workflow",
		Advanced:    true,
		Description: "Compose and run named workflows from macros",
		Args:        "run|list|define|delete <name> [macro...]",
		Category:    "macro",
	},

	// Quit
	"q": {
		Name:        "q",
		Description: "Quit",
		Args:        "",
		Category:    "app",
		Aliases:     []string{"quit", "q!"},
	},
}

// GetCommandMetadata returns a command definition by name or alias.
func GetCommandMetadata(name string) (CommandMetadata, bool) {
	if cmd, ok := CommandRegistry[name]; ok {
		return cmd, true
	}

	for _, cmd := range CommandRegistry {
		for _, alias := range cmd.Aliases {
			if alias == name {
				aliasCmd := cmd
				aliasCmd.Name = alias
				aliasCmd.Aliases = nil
				return aliasCmd, true
			}
		}
	}

	return CommandMetadata{}, false
}

// SortCommandNamesByUsage promotes frequently used commands while preserving
// the incoming relevance order for commands with equal usage.
func SortCommandNamesByUsage(names []string, usage map[string]int) {
	sort.SliceStable(names, func(i, j int) bool {
		return usage[names[i]] > usage[names[j]]
	})
}

// GetAllCommands returns canonical commands. Aliases are resolved during search.
func GetAllCommands() []CommandMetadata {
	var result []CommandMetadata

	for _, cmd := range CommandRegistry {
		if !cmd.IsHidden {
			result = append(result, cmd)
		}
	}

	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })

	return result
}

// FuzzyMatchCommands returns commands matching the query, sorted by relevance.
func FuzzyMatchCommands(query string) []CommandMetadata {
	if query == "" {
		commands := GetAllCommands()
		visible := commands[:0]
		for _, command := range commands {
			if !command.Advanced {
				visible = append(visible, command)
			}
		}
		return visible
	}
	commands := GetAllCommands()
	names := make([]string, 0, len(commands))
	descriptions := make([]string, 0, len(commands))
	byName := make(map[string]CommandMetadata, len(commands))
	byDescription := make(map[string][]CommandMetadata, len(commands))
	for _, cmd := range commands {
		names = append(names, cmd.Name)
		byName[cmd.Name] = cmd
		for _, alias := range cmd.Aliases {
			names = append(names, alias)
			if _, exists := byName[alias]; !exists {
				byName[alias] = cmd
			}
		}
		descriptions = append(descriptions, cmd.Description)
		byDescription[cmd.Description] = append(byDescription[cmd.Description], cmd)
	}

	var results []CommandMetadata
	matched := make(map[string]bool)
	for _, name := range search.FuzzyFind(names, query) {
		if command, ok := byName[name]; ok {
			if !matched[command.Name] {
				results = append(results, command)
				matched[command.Name] = true
			}
		}
	}
	seenDescriptions := make(map[string]bool)
	for _, description := range search.FuzzyFind(descriptions, query) {
		if seenDescriptions[description] {
			continue
		}
		seenDescriptions[description] = true
		for _, command := range byDescription[description] {
			if !matched[command.Name] {
				results = append(results, command)
				matched[command.Name] = true
			}
		}
	}
	return results
}
