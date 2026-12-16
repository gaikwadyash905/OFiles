//go:build linux

package fs

import (
	"bufio"
	"io"
	"os"
	"strings"
)

var hiddenLinuxMountTypes = map[string]struct{}{
	"autofs": {}, "cgroup": {}, "cgroup2": {}, "configfs": {}, "debugfs": {},
	"devpts": {}, "devtmpfs": {}, "efivarfs": {}, "fusectl": {}, "hugetlbfs": {},
	"mqueue": {}, "overlay": {}, "proc": {}, "pstore": {}, "ramfs": {},
	"securityfs": {}, "sysfs": {}, "tmpfs": {}, "tracefs": {},
}

func listPlatformMounts() ([]string, error) {
	file, err := os.Open("/proc/mounts")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return parseLinuxMounts(file)
}

func parseLinuxMounts(reader io.Reader) ([]string, error) {
	mounts := make([]string, 0)
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		mountPoint := decodeMountField(fields[1])
		fsType := fields[2]
		if _, hidden := hiddenLinuxMountTypes[fsType]; hidden || hiddenLinuxMountPath(mountPoint) {
			continue
		}
		mounts = append(mounts, mountPoint)
	}
	return mounts, scanner.Err()
}

func decodeMountField(value string) string {
	replacer := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return replacer.Replace(value)
}

func hiddenLinuxMountPath(path string) bool {
	for _, root := range []string{"/proc", "/sys", "/dev", "/snap", "/var/lib/docker", "/var/lib/containers"} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return strings.HasPrefix(path, "/run/") && !strings.HasPrefix(path, "/run/media/")
}
