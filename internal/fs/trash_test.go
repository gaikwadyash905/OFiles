package fs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setTrashTestHome(t *testing.T, home string) string {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("OFILES_TRASH_MODE", "managed")
	dataHome := filepath.Join(home, ".local", "share")
	t.Setenv("XDG_DATA_HOME", dataHome)
	return dataHome
}

func TestTrashRejectsSymlinkedUserTrashDirectoriesWithoutChangingTargets(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("user Trash directory ownership checks are platform-specific")
	}
	for _, level := range []string{"Trash", "files", "info"} {
		t.Run(level, func(t *testing.T) {
			home := t.TempDir()
			dataHome := setTrashTestHome(t, home)
			if err := os.MkdirAll(dataHome, 0o700); err != nil {
				t.Fatal(err)
			}
			trashBase := filepath.Join(dataHome, "Trash")
			linkPath := trashBase
			if level != "Trash" {
				if err := os.Mkdir(trashBase, 0o700); err != nil {
					t.Fatal(err)
				}
				linkPath = filepath.Join(trashBase, level)
				if level == "info" {
					if err := os.Mkdir(filepath.Join(trashBase, "files"), 0o700); err != nil {
						t.Fatal(err)
					}
				}
			}
			target := filepath.Join(t.TempDir(), "redirected-trash")
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, linkPath); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(t.TempDir(), "keep.txt")
			if err := os.WriteFile(source, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}

			if err := Trash(source); err == nil || !strings.Contains(err.Error(), "not a real directory") {
				t.Fatalf("trash through a symlink returned %v, want a clear rejection", err)
			}
			if got, err := os.ReadFile(source); err != nil || string(got) != "keep" {
				t.Fatalf("source changed after rejected trash: %q, %v", got, err)
			}
			if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o755 {
				t.Fatalf("symlink target permissions changed: info=%v err=%v", info, err)
			}
			if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
				t.Fatalf("created entries through the symlink: entries=%v err=%v", entries, err)
			}
		})
	}
}

func TestTrashPreservesLateCollisionsAndWritesFreedesktopPath(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("atomic no-replace trash move is currently implemented on Linux")
	}
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	trashFiles := filepath.Join(dataHome, "Trash", "files")
	trashInfo := filepath.Join(dataHome, "Trash", "info")
	if err := os.MkdirAll(trashFiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(trashInfo, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "report + notes.txt")
	if err := os.WriteFile(source, []byte("source contents"), 0o644); err != nil {
		t.Fatal(err)
	}

	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	first := true
	renameFileNoReplace = func(src, dst string) error {
		if first && dst == filepath.Join(trashFiles, filepath.Base(source)) {
			first = false
			if err := os.WriteFile(dst, []byte("late arrival"), 0o644); err != nil {
				return err
			}
		}
		return original(src, dst)
	}
	entry, err := TrashWithResult(source)
	if err != nil {
		t.Fatal(err)
	}
	if entry.OriginalPath != source || entry.TrashedPath == "" || entry.InfoPath == "" {
		t.Fatalf("TrashWithResult returned incomplete paths: %#v", entry)
	}
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source remains after trash: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(trashFiles, filepath.Base(source))); err != nil || string(got) != "late arrival" {
		t.Fatalf("late item was replaced: %q, %v", got, err)
	}
	matches, err := filepath.Glob(filepath.Join(trashInfo, "*.trashinfo"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("trash metadata files=%v err=%v", matches, err)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	wantPath := strings.Replace(source, "report + notes.txt", "report%20+%20notes.txt", 1)
	if !strings.Contains(string(data), "Path="+wantPath) {
		t.Fatalf("invalid freedesktop trash path: %q", data)
	}
	trashedName := strings.TrimSuffix(filepath.Base(matches[0]), ".trashinfo")
	if entry.TrashedPath != filepath.Join(trashFiles, trashedName) || entry.InfoPath != matches[0] {
		t.Fatalf("TrashWithResult = %#v, want trashed item %q and metadata %q", entry, filepath.Join(trashFiles, trashedName), matches[0])
	}
	if got, err := os.ReadFile(filepath.Join(trashFiles, trashedName)); err != nil || string(got) != "source contents" {
		t.Fatalf("trashed source = %q, %v", got, err)
	}
}

func TestTrashMoveFailureLeavesSourceAndRemovesReservedMetadata(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("atomic no-replace trash move is currently implemented on Linux")
	}
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	source := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(source, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	renameFileNoReplace = func(string, string) error { return errors.New("injected move failure") }
	if err := Trash(source); err == nil {
		t.Fatal("trash unexpectedly succeeded")
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "keep" {
		t.Fatalf("source changed after failure: %q, %v", got, err)
	}
	infoDir := filepath.Join(dataHome, "Trash", "info")
	matches, err := filepath.Glob(filepath.Join(infoDir, "*.trashinfo"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("orphaned metadata files=%v err=%v", matches, err)
	}
}

func TestTrashReportsMetadataCleanupFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("atomic no-replace trash move is currently implemented on Linux")
	}
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	source := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(source, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	infoDir := filepath.Join(dataHome, "Trash", "info")
	renameFileNoReplace = func(_, dst string) error {
		infoPath := filepath.Join(infoDir, filepath.Base(dst)+".trashinfo")
		if err := os.Remove(infoPath); err != nil {
			return err
		}
		if err := os.Mkdir(infoPath, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(infoPath, "keep"), nil, 0o600); err != nil {
			return err
		}
		return errors.New("injected move failure")
	}
	err := Trash(source)
	if err == nil || !strings.Contains(err.Error(), "cannot remove incomplete trash metadata") {
		t.Fatalf("trash error = %v; want visible metadata cleanup failure", err)
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "keep" {
		t.Fatalf("source changed after failure: %q, %v", got, err)
	}
}

func TestTrashHonorsXDGDataHome(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("freedesktop trash integration is Linux-specific")
	}
	home := t.TempDir()
	setTrashTestHome(t, home)
	dataHome := filepath.Join(t.TempDir(), "custom-data")
	t.Setenv("XDG_DATA_HOME", dataHome)
	source := filepath.Join(t.TempDir(), "xdg-trash.txt")
	if err := os.WriteFile(source, []byte("trash me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Trash(source); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", filepath.Base(source))); err != nil || string(got) != "trash me" {
		t.Fatalf("XDG trash content = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "Trash", "files", filepath.Base(source))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trash was also written to the fallback path: %v", err)
	}
}

func TestTrashIgnoresRelativeXDGDataHome(t *testing.T) {
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	t.Setenv("XDG_DATA_HOME", "relative-data")
	if !filepath.IsAbs(dataHome) {
		t.Fatalf("test fallback path is not absolute: %q", dataHome)
	}
	// Trash resolves the invalid relative value by using the standard home path.
	source := filepath.Join(t.TempDir(), "fallback-trash.txt")
	if err := os.WriteFile(source, []byte("fallback"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" {
		t.Skip("freedesktop trash integration is Linux-specific")
	}
	if err := Trash(source); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dataHome, "Trash", "files", filepath.Base(source))); err != nil || string(got) != "fallback" {
		t.Fatalf("fallback trash content = %q, %v", got, err)
	}
}

func TestRestoreTrashEntryRoundTripsEscapedOriginalPath(t *testing.T) {
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	source := filepath.Join(t.TempDir(), "report + notes.txt")
	if err := os.WriteFile(source, []byte("recoverable contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Trash(source); err != nil {
		t.Fatal(err)
	}
	trashed := filepath.Join(dataHome, "Trash", "files", filepath.Base(source))
	if err := RestoreTrashEntry(trashed); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "recoverable contents" {
		t.Fatalf("restored contents = %q, %v", got, err)
	}
	if _, err := os.Lstat(trashed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trashed file remains after restore: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dataHome, "Trash", "info", filepath.Base(source)+".trashinfo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trash metadata remains after restore: %v", err)
	}
}

func TestRestoreTrashEntryNeverOverwritesOriginal(t *testing.T) {
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	source := filepath.Join(t.TempDir(), "existing.txt")
	if err := os.WriteFile(source, []byte("trashed contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Trash(source); err != nil {
		t.Fatal(err)
	}
	trashed := filepath.Join(dataHome, "Trash", "files", filepath.Base(source))
	if err := os.WriteFile(source, []byte("new contents"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreTrashEntry(trashed); err == nil {
		t.Fatal("restore overwrote a newer file at the original path")
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "new contents" {
		t.Fatalf("original destination changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(trashed); err != nil || string(got) != "trashed contents" {
		t.Fatalf("trash entry was lost after conflict: %q, %v", got, err)
	}
}

func TestSystemTrashMetadataRestoresAndRemovesItsSidecar(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	originalDir := filepath.Join(root, "original")
	trashedDir := filepath.Join(root, ".Trash")
	if err := os.MkdirAll(originalDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(trashedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(originalDir, "space # and % name.txt")
	trashed := filepath.Join(trashedDir, filepath.Base(original))
	if err := os.WriteFile(trashed, []byte("recover me"), 0o600); err != nil {
		t.Fatal(err)
	}
	infoPath, err := writeSystemTrashMetadata(original, trashed)
	if err != nil {
		t.Fatal(err)
	}
	if err := RestoreTrashEntry(trashed); err != nil {
		t.Fatalf("restore system Trash item: %v", err)
	}
	if contents, err := os.ReadFile(original); err != nil || string(contents) != "recover me" {
		t.Fatalf("restored contents = %q, err=%v", contents, err)
	}
	if _, err := os.Lstat(infoPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("system Trash sidecar remains after restore: %v", err)
	}
}

func TestSystemTrashRestoreNeverOverwritesOriginal(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	originalDir := filepath.Join(root, "original")
	trashedDir := filepath.Join(root, ".Trash")
	if err := os.MkdirAll(originalDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(trashedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(originalDir, "collision.txt")
	trashed := filepath.Join(trashedDir, "collision.txt")
	if err := os.WriteFile(original, []byte("keep current"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(trashed, []byte("trashed original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := writeSystemTrashMetadata(original, trashed); err != nil {
		t.Fatal(err)
	}
	if err := RestoreTrashEntry(trashed); !errors.Is(err, os.ErrExist) {
		t.Fatalf("restore over existing original error = %v, want os.ErrExist", err)
	}
	if contents, err := os.ReadFile(original); err != nil || string(contents) != "keep current" {
		t.Fatalf("existing original changed: contents=%q err=%v", contents, err)
	}
}

func TestEnsureUserTrashCreatesPrivateDirectories(t *testing.T) {
	home := t.TempDir()
	dataHome := setTrashTestHome(t, home)
	files, err := EnsureUserTrash()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dataHome, "Trash", "files")
	if files != want {
		t.Fatalf("Trash files directory = %q, want %q", files, want)
	}
	for _, dir := range []string{filepath.Join(dataHome, "Trash"), files, filepath.Join(dataHome, "Trash", "info")} {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Fatalf("Trash directory %q: %v", dir, err)
		}
		if runtime.GOOS == "linux" && info.Mode().Perm() != 0o700 {
			t.Errorf("Trash directory %q permissions = %o, want 700", dir, info.Mode().Perm())
		}
	}
}
