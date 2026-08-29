package ui

import (
	"strings"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func visibleStatusMessage(state models.UIState) string {
	msg := strings.TrimSpace(state.Message)
	if msg == "" {
		return ""
	}
	if state.ConfirmAction != "" {
		return msg
	}
	if isCriticalStatusMessage(msg) {
		return msg
	}
	if state.NoNoiseMode {
		return ""
	}
	if state.QuietMode && isTransientStatusMessage(msg) {
		return ""
	}
	return msg
}

func isCriticalStatusMessage(msg string) bool {
	return strings.HasPrefix(msg, "Error:") || strings.HasPrefix(msg, "Failed:") || strings.HasPrefix(msg, "PERMANENTLY")
}

func isTransientStatusMessage(msg string) bool {
	switch {
	case strings.HasPrefix(msg, "Directory loaded"):
		return true
	case strings.HasPrefix(msg, "Done:"):
		return true
	case strings.HasPrefix(msg, "Started "):
		return true
	case strings.HasPrefix(msg, "Added "):
		return true
	case strings.HasPrefix(msg, "Removed "):
		return true
	case strings.HasPrefix(msg, "Opened"):
		return true
	case strings.HasPrefix(msg, "Saved "):
		return true
	case strings.HasPrefix(msg, "Jumped "):
		return true
	case strings.HasPrefix(msg, "Moved"):
		return true
	case strings.HasPrefix(msg, "Playing "):
		return true
	case strings.HasPrefix(msg, "Running "):
		return true
	case strings.HasPrefix(msg, "No files staged"):
		return true
	case strings.HasPrefix(msg, "Nothing to "):
		return true
	case strings.HasPrefix(msg, "No macros"):
		return true
	case strings.HasPrefix(msg, "No mounts"):
		return true
	case strings.HasPrefix(msg, "Mounts:"):
		return true
	case strings.HasPrefix(msg, "Branch:"):
		return true
	default:
		return false
	}
}

func statusHintForState(state models.UIState, hints KeyHints) string {
	switch state.Mode {
	case models.ModeCommand:
		return hints.Enter + " run • " + hints.Tab + " complete • " + hints.Esc + " cancel"
	case models.ModeSearch:
		return hints.Enter + " keep • " + hints.Esc + " clear"

	case models.ModeGitConflict:
		return hints.Enter + " jump • " + hints.Esc + " close"
	case models.ModeFZF:
		return hints.Enter + " jump • " + hints.Esc + " close"
	case models.ModeFavourites:
		return hints.Enter + " open • m remove • / search • " + hints.Esc + " close"
	case models.ModeMounts:
		return hints.Enter + " open • / search • " + hints.Esc + " close"
	case models.ModeMacroRecord:
		return hints.Enter + " save • " + hints.Esc + " cancel"
	case models.ModeShellOutput:
		return hints.Enter + " close • " + hints.CommandMode + " command • " + hints.Esc + " close"
	case models.ModeRename:
		return hints.Enter + " rename • " + hints.Esc + " cancel"
	case models.ModeVisual:
		return hints.Stage + " stage range • y copy range • d trash range • " + hints.Esc + " cancel"
	default:
		parts := []string{}
		if state.IsGitRepo {
			parts = append(parts, hints.Stage+" stage")
			parts = append(parts, ":gs status")
		}
		parts = append(parts, hints.OpenExternal+" open")
		parts = append(parts, hints.Paste+" paste")
		parts = append(parts, hints.CommandMode+" commands")
		parts = append(parts, "ctrl+p palette")
		parts = append(parts, ":fzf fzf")
		return strings.Join(parts, " • ")
	}
}

func statusContextLabel(state models.UIState) string {
	switch state.Mode {
	case models.ModeCommand:
		return "COMMAND"
	case models.ModeSearch:
		return "SEARCH"
	case models.ModeGitConflict:
		return "GIT"
	case models.ModeFZF:
		return "FZF"
	case models.ModeFavourites:
		return "FAVS"
	case models.ModeMounts:
		return "MOUNTS"
	case models.ModeMacroRecord:
		return "MACRO"
	case models.ModeShellOutput:
		return "SHELL"
	case models.ModeRename:
		return "RENAME"
	case models.ModeVisual:
		return "VISUAL"
	default:
		return "NORMAL"
	}
}

func confirmationHelp(tier models.ConfirmTier, required string) string {
	return "y/enter: confirm • n/esc: cancel"
}
