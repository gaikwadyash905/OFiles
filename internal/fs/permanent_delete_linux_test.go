//go:build linux

package fs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPermanentDeleteRefusesMountedFilesystemRoot(t *testing.T) {
	root := t.TempDir()
	protected := filepath.Join(root, "keep.txt")
	if err := os.WriteFile(protected, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := trashMountRootFunc
	trashMountRootFunc = func(string) (string, error) { return root, nil }
	t.Cleanup(func() { trashMountRootFunc = original })

	err := PermanentDelete(root)
	if err == nil || !strings.Contains(err.Error(), "mounted filesystem root") {
		t.Fatalf("delete error = %v; want mounted-root refusal", err)
	}
	if got, err := os.ReadFile(protected); err != nil || string(got) != "keep" {
		t.Fatalf("protected item changed: %q, %v", got, err)
	}
}

func TestPermanentDeleteRefusesParentContainingNestedMount(t *testing.T) {
	root := t.TempDir()
	nestedMount := filepath.Join(root, "volume")
	if err := os.Mkdir(nestedMount, 0o755); err != nil {
		t.Fatal(err)
	}
	protected := filepath.Join(nestedMount, "keep.txt")
	if err := os.WriteFile(protected, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	originalRoot := trashMountRootFunc
	originalReadMountInfo := readMountInfo
	trashMountRootFunc = func(string) (string, error) { return string(filepath.Separator), nil }
	readMountInfo = func() ([]byte, error) {
		mountpoint := strings.ReplaceAll(filepath.ToSlash(nestedMount), " ", `\040`)
		return []byte("36 25 0:32 / " + mountpoint + " rw,relatime - ext4 /dev/test rw\n"), nil
	}
	t.Cleanup(func() {
		trashMountRootFunc = originalRoot
		readMountInfo = originalReadMountInfo
	})

	err := PermanentDelete(root)
	if err == nil || !strings.Contains(err.Error(), "contains a mounted filesystem") {
		t.Fatalf("delete error = %v; want nested-mount refusal", err)
	}
	if got, err := os.ReadFile(protected); err != nil || string(got) != "keep" {
		t.Fatalf("nested mount contents changed: %q, %v", got, err)
	}
}

func TestNestedMountParserUnescapesMountpointSpaces(t *testing.T) {
	root := filepath.Join(t.TempDir(), "parent directory")
	nested := filepath.Join(root, "mounted volume")
	line := "36 25 0:32 / " + strings.ReplaceAll(filepath.ToSlash(nested), " ", `\040`) + " rw,relatime - ext4 /dev/test rw\n"
	if !containsNestedMountpoint(root, []byte(line)) {
		t.Fatalf("did not detect escaped nested mountpoint in %q", line)
	}
	if containsNestedMountpoint(root, []byte("36 25 0:32 / /other/path rw - ext4 /dev/test rw\n")) {
		t.Fatal("treated an unrelated mountpoint as nested")
	}
}
