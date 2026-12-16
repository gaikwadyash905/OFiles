package fs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGitStatusPreservesPathsAndPorcelainCodes(t *testing.T) {
	root := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	runGit("init", "-q")
	runGit("config", "user.name", "OFiles Test")
	runGit("config", "user.email", "ofiles@example.invalid")
	for path, data := range map[string]string{
		"one/shared.txt":     "one",
		"two/shared.txt":     "two",
		"odd name\nfile.txt": "odd",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	runGit("add", ".")
	runGit("commit", "-qm", "baseline")
	if err := os.WriteFile(filepath.Join(root, "one/shared.txt"), []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "odd name\nfile.txt"), []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "two/shared.txt")); err != nil {
		t.Fatal(err)
	}
	snapshot := scanGitStatus(root, true)
	if got := snapshot.Status["one/shared.txt"]; got != " M" {
		t.Fatalf("one status = %q", got)
	}
	if got := snapshot.Status["two/shared.txt"]; got != " D" {
		t.Fatalf("two status = %q", got)
	}
	if got := snapshot.Status["odd name\nfile.txt"]; got != " M" {
		t.Fatalf("odd filename status = %q", got)
	}
	if isConflictCode(" D") {
		t.Fatal("ordinary deletion classified as conflict")
	}
}

func TestGitStatusCacheRejectsOlderScanPublication(t *testing.T) {
	root := t.TempDir()
	gitStatusCacheMu.Lock()
	gitStatusCache[root] = gitStatusCacheEntry{generation: 2}
	gitStatusCacheMu.Unlock()
	t.Cleanup(func() {
		gitStatusCacheMu.Lock()
		delete(gitStatusCache, root)
		gitStatusCacheMu.Unlock()
	})

	stale := GitStatusSnapshot{RepoRoot: root, Status: map[string]string{"old.txt": " M"}}
	if publishGitStatusSnapshot(root, 1, stale) {
		t.Fatal("older Git scan replaced a newer refresh")
	}
	gitStatusCacheMu.Lock()
	if got := gitStatusCache[root].snapshot.Status; got != nil {
		t.Fatalf("stale status was cached: %#v", got)
	}
	gitStatusCacheMu.Unlock()

	current := GitStatusSnapshot{RepoRoot: root, Status: map[string]string{"new.txt": " M"}}
	if !publishGitStatusSnapshot(root, 2, current) {
		t.Fatal("current Git scan was rejected")
	}
	gitStatusCacheMu.Lock()
	defer gitStatusCacheMu.Unlock()
	if got := gitStatusCache[root].snapshot.Status["new.txt"]; got != " M" {
		t.Fatalf("current Git status was not cached: %#v", gitStatusCache[root].snapshot.Status)
	}
}
