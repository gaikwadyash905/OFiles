package fs

import (
	"os"
	"path/filepath"
	"testing"
)

// This test intentionally calls the build-tagged platform implementation. The
// native macOS and Windows CI jobs then exercise volume discovery on the OS
// APIs and filesystem layout used by the installed application.
func TestListMountsReturnsExistingAbsolutePaths(t *testing.T) {
	mounts, err := ListMounts()
	if err != nil {
		t.Fatalf("ListMounts() error = %v", err)
	}
	if len(mounts) == 0 {
		t.Fatal("ListMounts() returned no mounts")
	}

	for _, mount := range mounts {
		if !filepath.IsAbs(mount) {
			t.Errorf("mount %q is not absolute", mount)
		}
		info, err := os.Stat(mount)
		if err != nil {
			t.Errorf("mount %q cannot be accessed: %v", mount, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("mount %q is not a directory", mount)
		}
	}
}
