//go:build windows

package fs

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func listPlatformMounts() ([]string, error) {
	drives, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	mounts := make([]string, 0, 4)
	for index := 0; index < 26; index++ {
		if drives&(1<<index) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+rune(index))
		driveType := windows.GetDriveType(windows.StringToUTF16Ptr(root))
		if driveType == windows.DRIVE_NO_ROOT_DIR || driveType == windows.DRIVE_UNKNOWN {
			continue
		}
		mounts = append(mounts, root)
	}
	return mounts, nil
}
