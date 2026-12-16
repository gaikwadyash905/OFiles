package fs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestCopyOutcomeReportsActualConflictDecision(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source")
	dst := filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}

	created, err := CopyWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || created.Overwritten || created.Skipped || created.BytesTransferred != 6 {
		t.Fatalf("new destination: outcome %+v, error %v", created, err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	overwritten, err := CopyWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || !overwritten.Overwritten || overwritten.Reason != "overwrite" {
		t.Fatalf("existing destination: outcome %+v, error %v", overwritten, err)
	}

	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictRename
	renamed, err := CopyWithOptions(src, dst, opts)
	if err != nil || !renamed.Renamed || renamed.Overwritten || renamed.ResolvedDestination == dst {
		t.Fatalf("renamed destination: outcome %+v, error %v", renamed, err)
	}

	opts.ConflictPolicy = ConflictSkip
	skipped, err := CopyWithOptions(src, dst, opts)
	if err != nil || !skipped.Skipped || skipped.Overwritten || skipped.BytesTransferred != 0 {
		t.Fatalf("skipped destination: outcome %+v, error %v", skipped, err)
	}
}

func TestCopyRenameKeepsDotfileNameIntact(t *testing.T) {
	root := t.TempDir()
	srcDir, dstDir := filepath.Join(root, "source"), filepath.Join(root, "destination")
	for _, dir := range []string{srcDir, dstDir} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	src, dst := filepath.Join(srcDir, ".env"), filepath.Join(dstDir, ".env")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictRename
	outcome, err := CopyWithOptions(src, dst, opts)
	want := filepath.Join(dstDir, ".env (copy 1)")
	if err != nil || !outcome.Renamed || outcome.ResolvedDestination != want {
		t.Fatalf("outcome %+v, error %v; want destination %q", outcome, err, want)
	}
	if got, err := os.ReadFile(want); err != nil || string(got) != "new" {
		t.Fatalf("renamed dotfile = %q, %v", got, err)
	}
}

func TestCopyPreservesFileModeAndModificationTime(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("script"), 0o751); err != nil {
		t.Fatal(err)
	}
	wantTime := time.Unix(1_700_000_000, 123_000_000)
	if err := os.Chtimes(src, wantTime, wantTime); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyWithOptions(src, dst, DefaultCopyOptions()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); !filePermissionsMatchPlatform(got, 0o751) {
		t.Fatalf("copied mode = %04o, want 0751", got)
	}
	if !info.ModTime().Equal(wantTime) {
		t.Fatalf("copied modification time = %v, want %v", info.ModTime(), wantTime)
	}
}

func TestCopyDirectoryPreservesNestedDirectoryMetadata(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	nested := filepath.Join(src, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "file"), []byte("data"), 0o640); err != nil {
		t.Fatal(err)
	}
	wantTime := time.Unix(1_700_000_000, 0)
	for path, mode := range map[string]os.FileMode{src: 0o750, nested: 0o710} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, wantTime, wantTime); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := CopyDirWithOptions(src, dst, DefaultCopyOptions()); err != nil {
		t.Fatal(err)
	}
	for path, mode := range map[string]os.FileMode{dst: 0o750, filepath.Join(dst, "nested"): 0o710} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !filePermissionsMatchPlatform(info.Mode().Perm(), mode) || !info.ModTime().Equal(wantTime) {
			t.Errorf("copied directory %q: mode %04o, mtime %v; want mode %04o, mtime %v", path, info.Mode().Perm(), info.ModTime(), mode, wantTime)
		}
	}
}

func TestCopyPreservesReadOnlyFileMode(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	if err := os.WriteFile(src, []byte("read only data"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o400); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyWithOptions(src, dst, DefaultCopyOptions()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "read only data" {
		t.Fatalf("copied contents %q, error %v", got, err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !filePermissionsMatchPlatform(info.Mode().Perm(), 0o400) {
		t.Fatalf("copied mode %04o; want 0400", info.Mode().Perm())
	}
}

func TestCopyDirectoryPreservesRestrictiveModes(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	nested := filepath.Join(src, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "file"), []byte("nested data"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(nested, "file"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(nested, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o500); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyDirWithOptions(src, dst, DefaultCopyOptions()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(filepath.Join(dst, "nested"), 0o700)
		_ = os.Chmod(dst, 0o700)
		_ = os.Chmod(filepath.Join(src, "nested"), 0o700)
		_ = os.Chmod(src, 0o700)
	})
	got, err := os.ReadFile(filepath.Join(dst, "nested", "file"))
	if err != nil || string(got) != "nested data" {
		t.Fatalf("copied contents %q, error %v", got, err)
	}
	for path, want := range map[string]os.FileMode{dst: 0o500, filepath.Join(dst, "nested"): 0o500, filepath.Join(dst, "nested", "file"): 0o400} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat copied path %q: %v", path, err)
		}
		if runtime.GOOS == "windows" && info.IsDir() {
			// Windows does not expose POSIX directory permission bits through
			// os.Chmod; the read-only file entry remains checked by this test.
			continue
		}
		if !filePermissionsMatchPlatform(info.Mode().Perm(), want) {
			t.Fatalf("copied path %q mode %04o; want %04o", path, info.Mode().Perm(), want)
		}
	}
}

func filePermissionsMatchPlatform(got, want os.FileMode) bool {
	if runtime.GOOS == "windows" {
		// Windows exposes a read-only attribute rather than POSIX permission
		// bits, so only the writable/read-only distinction is portable there.
		return (got&0o222 == 0) == (want&0o222 == 0)
	}
	return got.Perm() == want.Perm()
}

func TestCopyToSameFileReportsSkip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source")
	dst := filepath.Join(dir, "hardlink")
	if err := os.WriteFile(src, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(src, dst); err != nil {
		t.Fatal(err)
	}
	outcome, err := CopyWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || !outcome.Skipped || outcome.Overwritten || outcome.Reason != "same-file" {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
}

func TestMoveDirectoryToItselfReportsSkip(t *testing.T) {
	dir := t.TempDir()
	outcome, err := MoveWithOptions(dir, dir, DefaultCopyOptions())
	if err != nil || !outcome.Skipped || outcome.Overwritten || outcome.Reason != "same-file" {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("source directory changed: %v", err)
	}
}

func TestCopyDirectoryReportsChildOverwrite(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		filepath.Join(src, "file"): "new",
		filepath.Join(dst, "file"): "old",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outcome, err := CopyDirWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || !outcome.Overwritten || outcome.BytesTransferred != 3 {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
}

func TestMoveOutcomeAndLateCollision(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	created, err := MoveWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || created.Overwritten || created.Skipped {
		t.Fatalf("new destination: outcome %+v, error %v", created, err)
	}
	if err := os.WriteFile(src, []byte("replacement"), 0o644); err != nil {
		t.Fatal(err)
	}
	overwritten, err := MoveWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || !overwritten.Overwritten {
		t.Fatalf("existing destination: outcome %+v, error %v", overwritten, err)
	}
	if err := os.WriteFile(src, []byte("source again"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "late")
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	renameFileNoReplace = func(source, destination string) error {
		if err := os.WriteFile(destination, []byte("late arrival"), 0o644); err != nil {
			return err
		}
		return original(source, destination)
	}
	_, err = MoveWithOptions(src, other, DefaultCopyOptions())
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("late collision: error %v", err)
	}
	for path, want := range map[string]string{src: "source again", other: "late arrival"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestMoveOverwritesNonEmptyDirectoryByMergingSafely(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		filepath.Join(src, "replace.txt"): "new source",
		filepath.Join(dst, "replace.txt"): "old destination",
		filepath.Join(dst, "keep.txt"):    "keep destination",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	original := renameFile
	t.Cleanup(func() { renameFile = original })
	renameFile = func(string, string) error { return syscall.ENOTEMPTY }
	outcome, err := MoveWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || !outcome.Overwritten || outcome.CrossDeviceFallback {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
	for path, want := range map[string]string{
		filepath.Join(dst, "replace.txt"): "new source",
		filepath.Join(dst, "keep.txt"):    "keep destination",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", path, got, err, want)
		}
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Fatalf("source directory remains after successful merge: %v", err)
	}
}

func TestMoveNewerDirectoryComparesChildrenNotRootTimestamps(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	srcFile, dstFile := filepath.Join(src, "file.txt"), filepath.Join(dst, "file.txt")
	if err := os.WriteFile(srcFile, []byte("newer source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dstFile, []byte("older destination"), 0o644); err != nil {
		t.Fatal(err)
	}
	olderFile, newerFile := time.Unix(1000, 0), time.Unix(2000, 0)
	if err := os.Chtimes(srcFile, newerFile, newerFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dstFile, olderFile, olderFile); err != nil {
		t.Fatal(err)
	}
	olderDir, newerDir := time.Unix(3000, 0), time.Unix(4000, 0)
	if err := os.Chtimes(src, olderDir, olderDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dst, newerDir, newerDir); err != nil {
		t.Fatal(err)
	}

	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	renameFileNoReplace = func(string, string) error { return syscall.ENOTEMPTY }
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictNewer
	outcome, err := MoveWithOptions(src, dst, opts)
	if err != nil || outcome.Skipped {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
	got, err := os.ReadFile(dstFile)
	if err != nil || string(got) != "newer source" {
		t.Fatalf("destination file = %q, %v", got, err)
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Fatalf("source directory remains after newer merge: %v", err)
	}
}

func TestCopyPublishDoesNotReplaceLateDestination(t *testing.T) {
	dir := t.TempDir()
	temporary, dst := filepath.Join(dir, "staged"), filepath.Join(dir, "destination")
	if err := os.WriteFile(temporary, []byte("copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("late arrival"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := publishCopiedFile(temporary, dst, false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected collision, got %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "late arrival" {
		t.Fatalf("destination = %q, %v", got, err)
	}
}

func TestCopyRenameRetriesLateDestinationCollision(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.txt"), filepath.Join(dir, "copy.txt")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := publishNoReplace
	t.Cleanup(func() { publishNoReplace = original })
	first := true
	publishNoReplace = func(source, destination string) error {
		if first && destination == dst {
			first = false
			if err := os.WriteFile(destination, []byte("late arrival"), 0o644); err != nil {
				return err
			}
		}
		return original(source, destination)
	}
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictRename
	outcome, err := CopyWithOptions(src, dst, opts)
	want := filepath.Join(dir, "copy (copy 1).txt")
	if err != nil || !outcome.Renamed || outcome.ResolvedDestination != want {
		t.Fatalf("outcome %+v, error %v; want %q", outcome, err, want)
	}
	for path, expected := range map[string]string{dst: "late arrival", want: "source"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != expected {
			t.Fatalf("%s = %q, %v; want %q", path, got, err, expected)
		}
	}
}

func TestMoveRenameRetriesLateDestinationCollision(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.txt"), filepath.Join(dir, "move.txt")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	first := true
	renameFileNoReplace = func(source, destination string) error {
		if first && destination == dst {
			first = false
			if err := os.WriteFile(destination, []byte("late arrival"), 0o644); err != nil {
				return err
			}
		}
		return original(source, destination)
	}
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictRename
	outcome, err := MoveWithOptions(src, dst, opts)
	want := filepath.Join(dir, "move (copy 1).txt")
	if err != nil || !outcome.Renamed || outcome.ResolvedDestination != want {
		t.Fatalf("outcome %+v, error %v; want %q", outcome, err, want)
	}
	for path, expected := range map[string]string{dst: "late arrival", want: "source"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != expected {
			t.Fatalf("%s = %q, %v; want %q", path, got, err, expected)
		}
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source remains after successful move: %v", err)
	}
}

func TestCopyDirectoryCreationRejectsLateSymlink(t *testing.T) {
	dir := t.TempDir()
	outside, dst := filepath.Join(dir, "outside"), filepath.Join(dir, "destination")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dst); err != nil {
		t.Fatal(err)
	}
	if err := prepareCopyDirectory(dst, 0o755, false, false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected late collision, got %v", err)
	}
	if err := prepareCopyDirectory(dst, 0o755, true, false); err == nil {
		t.Fatal("followed destination symlink")
	}
}

func TestMoveSourceSnapshotDetectsChangedFileAndDirectoryChild(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	child := filepath.Join(dir, "folder", "child")
	if err := os.Mkdir(filepath.Dir(child), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, child} {
		if err := os.WriteFile(path, []byte("before"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fileSnapshot, err := captureMoveSource(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	dirSnapshot, err := captureMoveSource(context.Background(), filepath.Dir(child))
	if err != nil {
		t.Fatal(err)
	}
	if err := fileSnapshot.verify(context.Background(), file); err != nil {
		t.Fatalf("unchanged file rejected: %v", err)
	}
	if err := dirSnapshot.verify(context.Background(), filepath.Dir(child)); err != nil {
		t.Fatalf("unchanged directory rejected: %v", err)
	}
	for _, path := range []string{file, child} {
		if err := os.WriteFile(path, []byte("after!"), 0o644); err != nil {
			t.Fatal(err)
		}
		stamp := time.Now().Add(time.Hour)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if err := fileSnapshot.verify(context.Background(), file); err == nil {
		t.Fatal("missed changed source file")
	}
	if err := dirSnapshot.verify(context.Background(), filepath.Dir(child)); err == nil {
		t.Fatal("missed changed directory child")
	}
}

func TestInvalidConflictPolicyCannotOverwrite(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	for path, content := range map[string]string{src: "source", dst: "keep"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = "skpi"
	for name, operation := range map[string]func(string, string, CopyOptions) (OperationOutcome, error){
		"copy": CopyWithOptions,
		"move": MoveWithOptions,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := operation(src, dst, opts); err == nil {
				t.Fatal("accepted invalid conflict policy")
			}
			got, err := os.ReadFile(dst)
			if err != nil || string(got) != "keep" {
				t.Fatalf("destination = %q, %v", got, err)
			}
			if _, err := os.Stat(src); err != nil {
				t.Fatalf("source changed: %v", err)
			}
		})
	}
	srcDir, dstDir := filepath.Join(dir, "source-dir"), filepath.Join(dir, "destination-dir")
	for _, path := range []string{srcDir, dstDir} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := CopyDirWithOptions(srcDir, dstDir, opts); err == nil {
		t.Fatal("directory copy accepted invalid conflict policy")
	}
}

func TestCopyOutcomeIdentifiesNewlyCreatedDestinations(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.txt")
	newFile := filepath.Join(dir, "new.txt")
	if err := os.WriteFile(source, []byte("new content"), 0o600); err != nil {
		t.Fatal(err)
	}
	outcome, err := CopyWithOptions(source, newFile, DefaultCopyOptions())
	if err != nil || !outcome.CreatedDestination || outcome.Overwritten {
		t.Fatalf("new file copy outcome = %+v, err=%v", outcome, err)
	}
	outcome, err = CopyWithOptions(source, newFile, DefaultCopyOptions())
	if err != nil || outcome.CreatedDestination || !outcome.Overwritten {
		t.Fatalf("overwriting copy outcome = %+v, err=%v", outcome, err)
	}

	sourceDir := filepath.Join(dir, "source-dir")
	newDir := filepath.Join(dir, "new-dir")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "inside.txt"), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	outcome, err = CopyDirWithOptions(sourceDir, newDir, DefaultCopyOptions())
	if err != nil || !outcome.CreatedDestination || outcome.Overwritten {
		t.Fatalf("new directory copy outcome = %+v, err=%v", outcome, err)
	}
	if err := os.Mkdir(filepath.Join(dir, "existing-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	outcome, err = CopyDirWithOptions(sourceDir, filepath.Join(dir, "existing-dir"), DefaultCopyOptions())
	if err != nil || outcome.CreatedDestination {
		t.Fatalf("merged directory copy outcome = %+v, err=%v", outcome, err)
	}
}

func TestCrossDeviceMoveVerifiesThenRemovesStableSource(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	renameFileNoReplace = func(string, string) error { return syscall.EXDEV }
	outcome, err := MoveWithOptions(src, dst, DefaultCopyOptions())
	if err != nil || !outcome.CrossDeviceFallback || outcome.Skipped || outcome.Overwritten || outcome.BytesTransferred != 6 {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still exists: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "source" {
		t.Fatalf("destination = %q, %v", got, err)
	}
}

func TestMoveSourceSnapshotStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := captureMoveSource(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestCopyReportsBytesWhileTransferring(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("abcdefgh"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultCopyOptions()
	opts.BufferSize = 3
	var updates []int64
	opts.Progress = func(delta int64) { updates = append(updates, delta) }
	outcome, err := CopyWithOptions(src, dst, opts)
	if err != nil || outcome.BytesTransferred != 8 || len(updates) < 2 {
		t.Fatalf("outcome %+v, updates %v, error %v", outcome, updates, err)
	}
	var reported int64
	for _, delta := range updates {
		reported += delta
	}
	if reported != outcome.BytesTransferred {
		t.Fatalf("reported %d bytes, transferred %d", reported, outcome.BytesTransferred)
	}
}
