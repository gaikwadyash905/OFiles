//go:build windows

package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformSymlinkDetectsWindowsDirectoryLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	if isPlatformSymlink(target) {
		t.Fatal("ordinary directory detected as a symlink")
	}
	if !isPlatformSymlink(link) {
		t.Fatal("directory symlink was not detected from its reparse tag")
	}
}
