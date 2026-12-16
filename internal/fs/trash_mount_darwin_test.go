//go:build darwin

package fs

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

func TestDarwinTrashUsesFinderAndRestoresWithSidecar(t *testing.T) {
	home := t.TempDir()
	dataHome := filepath.Join(home, "data")
	configHome := filepath.Join(home, "config")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("OFILES_TRASH_MODE", "")

	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "finder item.txt")
	if err := os.WriteFile(source, []byte("Finder Trash contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	trashDir := filepath.Join(home, ".Trash")
	oldRunner := moveToNativeTrash
	moveToNativeTrash = func(path string) (string, error) {
		if path != source {
			t.Fatalf("Finder source path = %q, want %q", path, source)
		}
		if err := os.MkdirAll(trashDir, 0o700); err != nil {
			return "", err
		}
		trashed := filepath.Join(trashDir, filepath.Base(path))
		if err := os.Rename(path, trashed); err != nil {
			return "", err
		}
		return trashed, nil
	}
	t.Cleanup(func() { moveToNativeTrash = oldRunner })

	entry, err := TrashWithResult(source)
	if err != nil {
		t.Fatal(err)
	}
	if entry.TrashedPath != filepath.Join(trashDir, filepath.Base(source)) || entry.InfoPath == "" {
		t.Fatalf("native Trash entry = %#v", entry)
	}
	if err := RestoreTrashEntry(entry.TrashedPath); err != nil {
		t.Fatalf("restore from Finder Trash: %v", err)
	}
	if contents, err := os.ReadFile(source); err != nil || string(contents) != "Finder Trash contents" {
		t.Fatalf("restored contents = %q, err=%v", contents, err)
	}
	if _, err := os.Stat(entry.InfoPath); !os.IsNotExist(err) {
		t.Fatalf("native Trash sidecar remains after restore: %v", err)
	}
}

func TestDarwinTrashDirectoryFollowsCurrentVolume(t *testing.T) {
	home := t.TempDir()
	volume := t.TempDir()
	work := filepath.Join(volume, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("OFILES_TRASH_MODE", "")
	volumeTrash := filepath.Join(volume, "Finder Trash")
	homeTrash := filepath.Join(home, ".Trash")
	for _, path := range []string{volumeTrash, homeTrash} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	original := finderTrashDirectory
	finderTrashDirectory = func(path string) (string, error) {
		if path == work {
			return volumeTrash, nil
		}
		if path == home {
			return homeTrash, nil
		}
		t.Fatalf("native Trash directory requested for unexpected path %q", path)
		return "", nil
	}
	t.Cleanup(func() { finderTrashDirectory = original })

	got, err := EnsureTrashForPath(work)
	if err != nil || got != volumeTrash {
		t.Fatalf("EnsureTrashForPath(%q) = %q, %v; want %q", work, got, err, volumeTrash)
	}

	got, err = EnsureTrashForPath(home)
	if err != nil || got != homeTrash {
		t.Fatalf("EnsureTrashForPath(home) = %q, %v; want %q", got, err, homeTrash)
	}
}

func TestDarwinTrashDirectoryRejectsSymlinkedVolumeTrash(t *testing.T) {
	outside := t.TempDir()
	link := filepath.Join(t.TempDir(), "Finder Trash")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	original := finderTrashDirectory
	finderTrashDirectory = func(string) (string, error) { return link, nil }
	t.Cleanup(func() { finderTrashDirectory = original })
	t.Setenv("OFILES_TRASH_MODE", "")
	if _, handled, err := platformTrashDirectoryForPath(t.TempDir()); !handled || err == nil {
		t.Fatalf("symlinked Finder Trash accepted: handled=%t err=%v", handled, err)
	}
}

func TestDarwinPerVolumeTrashDirectoriesArePrivate(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "source.txt")
	if err := os.WriteFile(path, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := trashMountRootFunc
	trashMountRootFunc = func(string) (string, error) { return root, nil }
	t.Cleanup(func() { trashMountRootFunc = original })

	files, info, err := volumeTrashDirectories(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Dir(files), files, info} {
		stat, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := stat.Mode().Perm(); got != 0o700 {
			t.Errorf("trash directory %q mode = %o, want 700", dir, got)
		}
	}
}

func TestDarwinTrashFallsBackToPerVolumeAndRestores(t *testing.T) {
	home := t.TempDir()
	dataHome := filepath.Join(home, "data")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("OFILES_TRASH_MODE", "managed")
	volume := t.TempDir()
	originalMountRoot := trashMountRootFunc
	trashMountRootFunc = func(string) (string, error) { return volume, nil }
	t.Cleanup(func() { trashMountRootFunc = originalMountRoot })

	source := filepath.Join(t.TempDir(), "external-drive-file.txt")
	if err := os.WriteFile(source, []byte("volume contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	originalRename := renameFileNoReplace
	firstMove := true
	renameFileNoReplace = func(src, dst string) error {
		if firstMove && filepath.Dir(dst) == filepath.Join(dataHome, "Trash", "files") {
			firstMove = false
			return syscall.EXDEV
		}
		return originalRename(src, dst)
	}
	t.Cleanup(func() { renameFileNoReplace = originalRename })

	entry, err := TrashWithResult(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source remains after per-volume trash: %v", err)
	}
	if !filepath.IsAbs(entry.TrashedPath) || filepath.Dir(filepath.Dir(entry.TrashedPath)) != filepath.Join(volume, ".OFiles-Trash-"+strconv.Itoa(os.Getuid())) {
		t.Fatalf("per-volume trash path = %q", entry.TrashedPath)
	}
	if err := RestoreTrashEntry(entry.TrashedPath); err != nil {
		t.Fatalf("restore per-volume trash entry: %v", err)
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "volume contents" {
		t.Fatalf("restored source content = %q, %v", got, err)
	}
	if _, err := os.Lstat(entry.InfoPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trash metadata remains after restore: %v", err)
	}
}

func TestDarwinMountedFilesystemRootDetection(t *testing.T) {
	root := t.TempDir()
	original := trashMountRootFunc
	trashMountRootFunc = func(string) (string, error) { return root, nil }
	t.Cleanup(func() { trashMountRootFunc = original })

	isRoot, err := isMountedFilesystemRoot(root)
	if err != nil || !isRoot {
		t.Fatalf("mounted root detection = %v, %v; want true", isRoot, err)
	}
	isRoot, err = isMountedFilesystemRoot(filepath.Join(root, "child"))
	if err != nil || isRoot {
		t.Fatalf("child root detection = %v, %v; want false", isRoot, err)
	}
}

func TestDarwinNestedMountedFilesystemDetection(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "mounted volume")
	unrelated := filepath.Join(filepath.Dir(root), "unrelated volume")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	original := mountedVolumePaths
	mountedVolumePaths = func() ([]string, error) {
		return []string{"/", root, nested, unrelated}, nil
	}
	t.Cleanup(func() { mountedVolumePaths = original })

	contains, err := containsNestedMountedFilesystem(root)
	if err != nil {
		t.Fatal(err)
	}
	if !contains {
		t.Fatal("expected nested mounted volume to be detected")
	}
	mountedVolumePaths = func() ([]string, error) { return []string{"/", root, unrelated}, nil }
	contains, err = containsNestedMountedFilesystem(root)
	if err != nil {
		t.Fatal(err)
	}
	if contains {
		t.Fatal("unrelated mounted volume was treated as nested")
	}
}
