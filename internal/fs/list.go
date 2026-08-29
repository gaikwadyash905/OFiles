package fs

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

type cachedDirListing struct {
	modTime time.Time
	files   []models.FileInfo
}

var (
	dirCacheMu sync.RWMutex
	dirCache   = make(map[string]cachedDirListing)
)

func ListDir(path string) ([]models.FileInfo, error) {
	cleanPath := filepath.Clean(path)
	if err := util.EnsureNoSymlinkLoop(cleanPath); err != nil {
		return nil, err
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, os.ErrInvalid
	}

	dirCacheMu.RLock()
	if cached, ok := dirCache[cleanPath]; ok && !info.ModTime().After(cached.modTime) {
		files := copyFileInfos(cached.files)
		dirCacheMu.RUnlock()
		return files, nil
	}
	dirCacheMu.RUnlock()

	entries, err := os.ReadDir(cleanPath)
	if err != nil {
		return nil, err
	}

	files := make([]models.FileInfo, 0, len(entries))

	for _, e := range entries {
		entryType := e.Type()
		var size int64
		var modTime time.Time
		if info, err := e.Info(); err == nil {
			size = info.Size()
			modTime = info.ModTime()
		}
		files = append(files, models.FileInfo{
			Name:      e.Name(),
			IsDir:     e.IsDir(),
			IsSymlink: entryType&os.ModeSymlink != 0,
			Mode:      entryType.String(),
			Size:      size,
			ModTime:   modTime,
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

	dirCacheMu.Lock()
	dirCache[cleanPath] = cachedDirListing{
		modTime: info.ModTime(),
		files:   copyFileInfos(files),
	}
	dirCacheMu.Unlock()

	return files, nil
}

func InvalidateDirCache(paths ...string) {
	if len(paths) == 0 {
		return
	}

	dirCacheMu.Lock()
	defer dirCacheMu.Unlock()

	for _, path := range paths {
		if path == "" {
			continue
		}
		cleanPath := filepath.Clean(path)
		delete(dirCache, cleanPath)
		delete(dirCache, filepath.Dir(cleanPath))
	}
}

func copyFileInfos(files []models.FileInfo) []models.FileInfo {
	if len(files) == 0 {
		return nil
	}
	out := make([]models.FileInfo, len(files))
	copy(out, files)
	return out
}
