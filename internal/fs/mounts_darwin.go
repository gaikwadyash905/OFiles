//go:build darwin

package fs

import "os"

func listPlatformMounts() ([]string, error) {
	mounts := []string{"/"}
	volumes, err := os.ReadDir("/Volumes")
	if err != nil {
		if os.IsNotExist(err) || os.IsPermission(err) {
			return mounts, nil
		}
		return nil, err
	}
	for _, volume := range volumes {
		path := "/Volumes/" + volume.Name()
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			mounts = append(mounts, path)
		}
	}
	return mounts, nil
}
