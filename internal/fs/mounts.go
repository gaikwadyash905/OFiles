package fs

import (
	"path/filepath"
	"sort"
)

// ListMounts returns mounted volumes in a stable order for the drive picker.
func ListMounts() ([]string, error) {
	mounts, err := listPlatformMounts()
	if err != nil {
		return nil, err
	}
	unique := make(map[string]struct{}, len(mounts))
	result := make([]string, 0, len(mounts))
	for _, mount := range mounts {
		mount = filepath.Clean(mount)
		if mount == "." || mount == "" {
			continue
		}
		if _, exists := unique[mount]; exists {
			continue
		}
		unique[mount] = struct{}{}
		result = append(result, mount)
	}
	sort.Slice(result, func(i, j int) bool {
		if len(result[i]) == len(result[j]) {
			return result[i] < result[j]
		}
		return len(result[i]) < len(result[j])
	})
	return result, nil
}
