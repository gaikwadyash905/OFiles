package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestListDirRefreshesAfterMutation(t *testing.T) {
	dir := t.TempDir()
	firstFile := filepath.Join(dir, "alpha.txt")
	secondFile := filepath.Join(dir, "beta.txt")

	if err := os.WriteFile(firstFile, []byte("a"), 0o644); err != nil {
		t.Fatalf("write first file: %v", err)
	}

	files, err := ListDir(dir)
	if err != nil {
		t.Fatalf("first list: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file before mutation, got %d", len(files))
	}

	if err := os.WriteFile(secondFile, []byte("b"), 0o644); err != nil {
		t.Fatalf("write second file: %v", err)
	}

	InvalidateDirCache(dir)

	files, err = ListDir(dir)
	if err != nil {
		t.Fatalf("second list: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files after mutation, got %d", len(files))
	}
}

func TestListDirUsesNaturalNameOrdering(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"file10", "file2", "file1", "folder2", "folder10"} {
		path := filepath.Join(dir, name)
		if strings.HasPrefix(name, "folder") {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := ListDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(files))
	for i, file := range files {
		got[i] = file.Name
	}
	want := []string{"folder2", "folder10", "file1", "file2", "file10"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListDir order = %v, want %v", got, want)
	}
}

func TestListDirCachedResultIsIsolatedFromCallerMutation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "original.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	first, err := ListDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	first[0].Name = "caller-mutation.txt"
	first[0].Size = 99

	second, err := ListDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].Name != "original.txt" || second[0].Size != 1 {
		t.Fatalf("caller mutation leaked into cached listing: %+v", second)
	}
}

func TestDirectoryInvalidationRejectsAnInFlightStaleListing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "before.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	staleFiles, err := ListDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	dirCacheMu.RLock()
	staleGeneration := dirCacheGeneration
	staleModTime := dirCache[dir].modTime
	dirCacheMu.RUnlock()
	if err := os.WriteFile(filepath.Join(dir, "after.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	InvalidateDirCache(dir)

	// Simulate a scan that began before the mutation and finished afterward.
	cacheDirectoryListing(dir, staleFiles, staleModTime, staleGeneration)
	dirCacheMu.RLock()
	_, staleListingWasPublished := dirCache[dir]
	dirCacheMu.RUnlock()
	if staleListingWasPublished {
		t.Fatal("in-flight pre-mutation listing was republished after invalidation")
	}

	refreshed, err := ListDir(dir)
	if err != nil || len(refreshed) != 2 {
		t.Fatalf("listing after invalidation = %+v, %v", refreshed, err)
	}
}

func TestListDirTreatsDirectoryLinksAsNavigable(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "inside"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "broken")); err != nil {
		t.Fatal(err)
	}
	files, err := ListDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		switch file.Name {
		case "link":
			if !file.IsDir || !file.IsSymlink || file.LinkTarget != "target" {
				t.Fatalf("directory link = %+v", file)
			}
		case "broken":
			if file.IsDir || !file.IsSymlink || file.LinkTarget != "missing" {
				t.Fatalf("broken link = %+v", file)
			}
		}
	}
	children, err := ListDir(filepath.Join(root, "link"))
	if err != nil || len(children) != 1 || children[0].Name != "inside" {
		t.Fatalf("linked directory = %+v, %v", children, err)
	}
}

func TestExpiredListingRefreshesFileMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ListDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("larger content"), 0644); err != nil {
		t.Fatal(err)
	}
	dirCacheMu.Lock()
	cached := dirCache[dir]
	cached.cachedAt = time.Now().Add(-2 * directoryCacheTTL)
	dirCache[dir] = cached
	dirCacheMu.Unlock()
	files, err := ListDir(dir)
	if err != nil || len(files) != 1 || files[0].Size != 14 {
		t.Fatalf("stale metadata: %+v, %v", files, err)
	}
}

func TestDirectoryCacheIsBounded(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < directoryCacheLimit+5; i++ {
		dir := filepath.Join(root, fmt.Sprint(i))
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if _, err := ListDir(dir); err != nil {
			t.Fatal(err)
		}
	}
	dirCacheMu.RLock()
	count := len(dirCache)
	dirCacheMu.RUnlock()
	if count > directoryCacheLimit {
		t.Fatalf("cache grew to %d", count)
	}
}

func TestCopyDirectoryInvalidatesCachedListingForNewEmptyDirectories(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	if err := os.MkdirAll(filepath.Join(src, "new-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if files, err := ListDir(dst); err != nil || len(files) != 0 {
		t.Fatalf("initial destination listing = %+v, %v", files, err)
	}
	if _, err := CopyDirWithOptions(src, dst, DefaultCopyOptions()); err != nil {
		t.Fatal(err)
	}
	files, err := ListDir(dst)
	if err != nil || len(files) != 1 || files[0].Name != "new-empty" || !files[0].IsDir {
		t.Fatalf("destination listing after copy = %+v, %v", files, err)
	}
}
