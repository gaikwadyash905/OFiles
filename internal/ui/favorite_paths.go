package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"path/filepath"
	"strings"
)

func (a *App) updateFavoritePaths(moves []MovedPath, removed []string) error {
	if len(moves) == 0 && len(removed) == 0 {
		return nil
	}

	changed := false
	updated := make([]string, 0, len(a.state.Favourites))
	seen := make(map[string]bool, len(a.state.Favourites))
	for _, favorite := range a.state.Favourites {
		if pathWithinAny(favorite, removed) {
			changed = true
			continue
		}
		path, remapped := remapFavoritePath(favorite, moves)
		changed = changed || remapped
		if !seen[path] {
			seen[path] = true
			updated = append(updated, path)
		} else {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	a.state.Favourites = updated
	a.updateFavouritesFilter()
	if a.configWritable {
		if err := a.saveFavourites(); err != nil {
			return err
		}
	}
	return nil
}

func remapFavoritePath(path string, moves []MovedPath) (string, bool) {
	best := -1
	bestDestination := ""
	bestRelative := ""
	for _, move := range moves {
		source := filepath.Clean(move.Source)
		destination := filepath.Clean(move.Destination)
		if source == "." || destination == "." {
			continue
		}
		relative, err := filepath.Rel(source, filepath.Clean(path))
		if err != nil || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		if len(source) > best {
			best = len(source)
			bestDestination = destination
			bestRelative = relative
		}
	}
	if best < 0 {
		return path, false
	}
	return filepath.Join(bestDestination, bestRelative), true
}

func pathWithinAny(path string, roots []string) bool {
	for _, root := range roots {
		relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
		if err == nil && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// Favourites are ordered persistent destinations; marks retain a cursor position.
func (a *App) jumpToFavourite(index int) tea.Cmd {
	if index < 0 || index >= len(a.state.Favourites) {
		a.state.Message = fmt.Sprintf("No favourite in slot %d; press %s to pin the current item", index+1, a.hints.MarkFav)
		return nil
	}
	return a.loadFavourite(a.state.Favourites[index])
}
