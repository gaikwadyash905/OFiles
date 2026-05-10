package fs

import (
	"bufio"
	"os"
	"sort"
	"strings"
)

// ListMounts returns a filtered list of mount points for navigation.
func ListMounts() ([]string, error) {
	file, err := os.Open("/proc/mounts")
	if err != nil {
		return nil, err
	}
	defer file.Close()

	skipFs := map[string]bool{
		"autofs":     true,
		"cgroup":     true,
		"cgroup2":    true,
		"configfs":   true,
		"debugfs":    true,
		"devpts":     true,
		"devtmpfs":   true,
		"efivarfs":   true,
		"fusectl":    true,
		"hugetlbfs":  true,
		"mqueue":     true,
		"overlay":    true,
		"proc":       true,
		"pstore":     true,
		"ramfs":      true,
		"securityfs": true,
		"sysfs":      true,
		"tmpfs":      true,
		"tracefs":    true,
	}

	mountsMap := make(map[string]bool)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		mountPoint := strings.ReplaceAll(fields[1], "\\040", " ")
		fsType := fields[2]
		if skipFs[fsType] {
			continue
		}
		if strings.HasPrefix(mountPoint, "/proc") || strings.HasPrefix(mountPoint, "/sys") || strings.HasPrefix(mountPoint, "/dev") {
			continue
		}
		if strings.HasPrefix(mountPoint, "/run") && !strings.HasPrefix(mountPoint, "/run/media") {
			continue
		}
		if strings.HasPrefix(mountPoint, "/var/lib/docker") || strings.HasPrefix(mountPoint, "/var/lib/containers") {
			continue
		}
		if strings.HasPrefix(mountPoint, "/snap") {
			continue
		}
		mountsMap[mountPoint] = true
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	mounts := make([]string, 0, len(mountsMap))
	for m := range mountsMap {
		mounts = append(mounts, m)
	}
	sort.Slice(mounts, func(i, j int) bool {
		if len(mounts[i]) == len(mounts[j]) {
			return mounts[i] < mounts[j]
		}
		return len(mounts[i]) < len(mounts[j])
	})

	return mounts, nil
}
