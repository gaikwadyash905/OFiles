//go:build linux

package fs

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestEnsureTrashForPathUsesCurrentVolumeTrash(t *testing.T) {
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	volume := t.TempDir()
	work := filepath.Join(volume, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	workLink := filepath.Join(home, "external-work-link")
	if err := os.Symlink(work, workLink); err != nil {
		t.Fatal(err)
	}
	original := trashMountRootFunc
	trashMountRootFunc = func(path string) (string, error) {
		clean := filepath.Clean(path)
		if clean == volume || strings.HasPrefix(clean, volume+string(filepath.Separator)) {
			return volume, nil
		}
		return home, nil
	}
	t.Cleanup(func() { trashMountRootFunc = original })

	want := filepath.Join(volume, ".Trash-"+strconv.Itoa(os.Getuid()), "files")
	for _, current := range []string{work, volume, workLink} {
		got, err := EnsureTrashForPath(current)
		if err != nil || got != want {
			t.Fatalf("EnsureTrashForPath(%q) = %q, %v; want %q", current, got, err, want)
		}
	}
	for _, dir := range []string{filepath.Dir(want), want, filepath.Join(filepath.Dir(want), "info")} {
		info, err := os.Stat(dir)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("volume Trash directory %q = %#v, %v; want private directory", dir, info, err)
		}
	}

	got, err := EnsureTrashForPath(home)
	if err != nil || got != filepath.Join(dataHome, "Trash", "files") {
		t.Fatalf("home-volume Trash = %q, %v", got, err)
	}
}

func TestTrashFallsBackToPerVolumeTrashOnCrossDeviceMove(t *testing.T) {
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	volume := t.TempDir()
	oldMountRoot := trashMountRootFunc
	trashMountRootFunc = func(string) (string, error) { return volume, nil }
	t.Cleanup(func() { trashMountRootFunc = oldMountRoot })

	source := filepath.Join(t.TempDir(), "mounted-drive-file.txt")
	if err := os.WriteFile(source, []byte("volume contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	homeFiles := filepath.Join(dataHome, "Trash", "files")
	homeMove := true
	renameFileNoReplace = func(src, dst string) error {
		if homeMove && filepath.Dir(dst) == homeFiles {
			homeMove = false
			return syscall.EXDEV
		}
		return original(src, dst)
	}

	entry, err := TrashWithResult(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source remains after trash: %v", err)
	}
	base := filepath.Join(volume, ".Trash-"+strconv.Itoa(os.Getuid()))
	trashed := filepath.Join(base, "files", filepath.Base(source))
	if entry.TrashedPath != trashed || entry.InfoPath != filepath.Join(base, "info", filepath.Base(source)+".trashinfo") {
		t.Fatalf("per-volume TrashWithResult = %#v, want paths under %q", entry, base)
	}
	if got, err := os.ReadFile(trashed); err != nil || string(got) != "volume contents" {
		t.Fatalf("per-volume trash content = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(base, "info", filepath.Base(source)+".trashinfo")); err != nil {
		t.Fatalf("per-volume trash metadata missing: %v", err)
	}
}
