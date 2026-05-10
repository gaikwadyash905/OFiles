package fs

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// Move to trash (use freedesktop trash spec)
func Trash(path string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	trashBase := filepath.Join(home, ".local", "share", "Trash")
	trashDir := filepath.Join(trashBase, "files")
	trashInfo := filepath.Join(trashBase, "info")
	if err := os.MkdirAll(trashDir, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(trashInfo, 0755); err != nil {
		return err
	}

	filename := filepath.Base(path)
	trashName := filename
	for {
		filePath := filepath.Join(trashDir, trashName)
		infoPath := filepath.Join(trashInfo, trashName+".trashinfo")
		if _, err := os.Stat(filePath); err == nil {
			trashName = fmt.Sprintf("%s_%d", filename, time.Now().UnixNano())
			continue
		}
		if _, err := os.Stat(infoPath); err == nil {
			trashName = fmt.Sprintf("%s_%d", filename, time.Now().UnixNano())
			continue
		}
		break
	}

	dst := filepath.Join(trashDir, trashName)
	if err := os.Rename(path, dst); err != nil {
		return err
	}
	InvalidateDirCache(filepath.Dir(path))

	infoPath := filepath.Join(trashInfo, trashName+".trashinfo")
	info := fmt.Sprintf(
		"[Trash Info]\nPath=%s\nDeletionDate=%s\n",
		url.PathEscape(path),
		time.Now().Format("2006-01-02T15:04:05"),
	)
	return os.WriteFile(infoPath, []byte(info), 0644)
}
