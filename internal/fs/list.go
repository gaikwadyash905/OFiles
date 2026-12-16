package fs

import (
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

type cachedDirListing struct {
	modTime  time.Time
	cachedAt time.Time
	files    []models.FileInfo
}

var (
	dirCacheMu         sync.RWMutex
	dirCache           = make(map[string]cachedDirListing)
	dirCacheGeneration uint64
)

const directoryCacheTTL = time.Second
const directoryCacheLimit = 128

func ListDir(path string) ([]models.FileInfo, error) {
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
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
	cached, ok := dirCache[cleanPath]
	generation := dirCacheGeneration
	dirCacheMu.RUnlock()
	if ok && info.ModTime().Equal(cached.modTime) && time.Since(cached.cachedAt) < directoryCacheTTL {
		// Cache entries are immutable after publication. Copy after releasing the
		// map lock so a large directory does not block invalidation or refreshes
		// for unrelated paths while callers receive their private slice.
		return copyFileInfos(cached.files), nil
	}

	entries, err := os.ReadDir(cleanPath)
	if err != nil {
		return nil, err
	}

	files := make([]models.FileInfo, 0, len(entries))

	for _, e := range entries {
		entryType := e.Type()
		entryInfo, entryInfoErr := e.Info()
		entryPath := filepath.Join(cleanPath, e.Name())
		isSymlink := entryType&os.ModeSymlink != 0
		if entryInfoErr == nil && entryInfo.Mode()&os.ModeSymlink != 0 {
			// Some filesystems provide the type only through Info rather than
			// DirEntry.Type; retain link identity for navigation and deletion.
			isSymlink = true
		}
		if !isSymlink && entryType&os.ModeIrregular != 0 && isPlatformSymlink(entryPath) {
			isSymlink = true
		}
		linkTarget := ""
		if isSymlink {
			linkTarget, _ = os.Readlink(entryPath)
		}
		isDir := e.IsDir()
		var size int64
		var modTime time.Time
		mode := entryType.String()
		if entryInfoErr == nil {
			size = entryInfo.Size()
			modTime = entryInfo.ModTime()
			mode = entryInfo.Mode().String()
		}
		if isSymlink {
			// DirEntry.Info reports the link itself. Follow directory links only
			// for navigation; keep link metadata and identity for display/ops.
			if target, err := os.Stat(entryPath); err == nil {
				isDir = target.IsDir()
				if !isDir {
					size = target.Size()
					modTime = target.ModTime()
				}
			}
		}
		files = append(files, models.FileInfo{
			Name:       e.Name(),
			IsDir:      isDir,
			IsSymlink:  isSymlink,
			LinkTarget: linkTarget,
			Mode:       mode,
			Size:       size,
			ModTime:    modTime,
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
		if comparison := util.NaturalCompare(files[i].Name, files[j].Name); comparison != 0 {
			return comparison < 0
		}
		if files[i].Name != files[j].Name {
			return files[i].Name < files[j].Name
		}
		return false
	})

	cacheDirectoryListing(cleanPath, files, info.ModTime(), generation)

	return files, nil
}

func cacheDirectoryListing(path string, files []models.FileInfo, modTime time.Time, generation uint64) {
	// Prepare the immutable cache snapshot before taking the map lock. If an
	// operation invalidates any listing during the scan or copy, the generation
	// check prevents this older snapshot from being published afterward.
	cachedFiles := copyFileInfos(files)
	dirCacheMu.Lock()
	defer dirCacheMu.Unlock()
	if generation != dirCacheGeneration {
		return
	}
	if len(dirCache) >= directoryCacheLimit {
		oldestPath := ""
		var oldest time.Time
		for path, cached := range dirCache {
			if oldestPath == "" || cached.cachedAt.Before(oldest) {
				oldestPath, oldest = path, cached.cachedAt
			}
		}
		delete(dirCache, oldestPath)
	}
	dirCache[path] = cachedDirListing{cachedAt: time.Now(), modTime: modTime, files: cachedFiles}
}

func InvalidateDirCache(paths ...string) {
	if len(paths) == 0 {
		return
	}

	dirCacheMu.Lock()
	defer dirCacheMu.Unlock()
	invalidated := false

	for _, path := range paths {
		if path == "" {
			continue
		}
		cleanPath, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		delete(dirCache, cleanPath)
		delete(dirCache, filepath.Dir(cleanPath))
		invalidated = true
	}
	if invalidated {
		dirCacheGeneration++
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
