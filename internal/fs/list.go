package fs

import (
	"os"
	"sort"
	"strings"

	"github.com/gaikwadyash905/file_explorer/internal/models"
)

func ListDir(path string) ([]models.FileInfo, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	files := make([]models.FileInfo, 0, len(entries))

	for _, e := range entries {
		files = append(files, models.FileInfo{
			Name:  e.Name(),
			IsDir: e.IsDir(),
		})
	}

	// Sort directories first, then alphabetically
	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDir && !files[j].IsDir {
			return true
		}
		if !files[i].IsDir && files[j].IsDir {
			return false
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})

	return files, nil
}
