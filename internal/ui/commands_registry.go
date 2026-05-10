package ui

import (
	"fmt"
	"sort"
)

// CommandMetadata defines a single command with its help text and argument spec.
type CommandMetadata struct {
	Name          string   // e.g., "cd", "cp", "macro"
	Aliases       []string // Alternative names (e.g., {"q", "quit"})
	Description   string   // Short help text
	Args          string   // Argument description (e.g., "<source> <dest>")
	Category      string   // "navigation", "file-ops", "macro", "view", etc.
	IsHidden      bool     // Don't show in palette
	IsDestructive bool     // Mark destructive actions
}

// CommandRegistry holds all available commands.
var CommandRegistry = map[string]CommandMetadata{
	// Navigation
	"cd": {
		Name:        "cd",
		Description: "Change directory",
		Args:        "<path>",
		Category:    "navigation",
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
	"N": {
		Name:        "N",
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
	"mounts": {
		Name:        "mounts",
		Aliases:     []string{"drives"},
		Description: "Browse mounted drives",
		Args:        "",
		Category:    "view",
	},

	// Macros & Workflows
	"macro": {
		Name:        "macro",
		Description: "record|play|list|delete <name> [commands...]",
		Args:        "<action> <name> [args...]",
		Category:    "macro",
	},
	"workflow": {
		Name:        "workflow",
		Description: "run|list|define <name> [commands...]",
		Args:        "<action> <name> [args...]",
		Category:    "macro",
	},

	// Quit
	"q": {
		Name:        "q",
		Description: "Quit",
		Args:        "",
		Category:    "app",
		Aliases:     []string{"quit"},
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

// SortCommandNamesByUsage orders command names by frequency and then alphabetically.
func SortCommandNamesByUsage(names []string, usage map[string]int) {
	sort.SliceStable(names, func(i, j int) bool {
		left := usage[names[i]]
		right := usage[names[j]]
		if left != right {
			return left > right
		}
		return names[i] < names[j]
	})
}

// GetAllCommands returns a flat list of all available commands with their aliases expanded.
func GetAllCommands() []CommandMetadata {
	var result []CommandMetadata
	seen := make(map[string]bool)

	for _, cmd := range CommandRegistry {
		if !cmd.IsHidden {
			result = append(result, cmd)
		}
	}

	// Add aliases as separate entries for discoverability
	for _, cmd := range CommandRegistry {
		for _, alias := range cmd.Aliases {
			if !seen[alias] {
				seen[alias] = true
				aliasCmd := cmd
				aliasCmd.Name = alias
				aliasCmd.Aliases = nil
				if !aliasCmd.IsHidden {
					result = append(result, aliasCmd)
				}
			}
		}
	}

	return result
}

// FuzzyMatchCommands returns commands matching the query, sorted by relevance.
func FuzzyMatchCommands(query string) []CommandMetadata {
	if query == "" {
		return GetAllCommands()
	}

	var results []CommandMetadata
	for _, cmd := range GetAllCommands() {
		if fuzzyMatch(query, cmd.Name) || fuzzyMatch(query, cmd.Description) {
			results = append(results, cmd)
		}
	}
	return results
}

// fuzzyMatch returns true if query is a fuzzy match for text.
func fuzzyMatch(query, text string) bool {
	query = toLower(query)
	text = toLower(text)
	var j int
	for i := 0; i < len(query); i++ {
		for j < len(text) && text[j] != query[i] {
			j++
		}
		if j == len(text) {
			return false
		}
		j++
	}
	return true
}

func toLower(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= 'A' && b <= 'Z' {
			result[i] = b + 32
		} else {
			result[i] = b
		}
	}
	return string(result)
}

// CommandUsageStats tracks command popularity for palette sorting.
type CommandUsageStats struct {
	Name     string
	Count    int
	LastUsed int64 // Unix timestamp
}

// GetUsageScore returns a popularity score for sorting (higher = more popular).
func (s CommandUsageStats) GetUsageScore() float64 {
	// Combine count and recency
	if s.Count == 0 {
		return 0
	}
	return float64(s.Count)
}

// ShellSafeArgs wraps arguments for shell safety.
type ShellSafeArgs struct {
	Args []string
}

// ToShellString converts args to a safe shell command string.
func (s ShellSafeArgs) ToShellString() string {
	var parts []string
	for _, arg := range s.Args {
		// Wrap in single quotes and escape any single quotes
		escaped := "'" + escapeForShell(arg) + "'"
		parts = append(parts, escaped)
	}
	return fmt.Sprintf("(%s)", join(parts, " "))
}

func escapeForShell(s string) string {
	// In single-quoted strings, only need to handle the single quote itself
	result := ""
	for _, r := range s {
		if r == '\'' {
			result += "'\\''"
		} else {
			result += string(r)
		}
	}
	return result
}

func join(parts []string, sep string) string {
	result := ""
	for i, part := range parts {
		if i > 0 {
			result += sep
		}
		result += part
	}
	return result
}
