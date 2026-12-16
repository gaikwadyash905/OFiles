package ui

import (
	"path/filepath"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func TestGitStatusProjectsOnlyVisiblePaths(t *testing.T) {
	root := t.TempDir()
	snapshot := fs.GitStatusSnapshot{
		RepoRoot: root,
		Status: map[string]string{
			"one/shared.txt":      " M",
			"two/shared.txt":      " D",
			"one/nested/file.txt": "??",
		},
		Conflicts: []string{"one/nested/conflict.txt"},
	}
	status, conflicts, _ := projectGitSnapshot(snapshot, filepath.Join(root, "one"))
	if status["shared.txt"] != " M" || status["nested"] != "??" || len(status) != 2 {
		t.Fatalf("incorrect one directory status: %v", status)
	}
	if len(conflicts) != 1 || conflicts[0] != "nested/conflict.txt" {
		t.Fatalf("conflicts: %v", conflicts)
	}
	status, _, _ = projectGitSnapshot(snapshot, filepath.Join(root, "two"))
	if status["shared.txt"] != " D" || len(status) != 1 {
		t.Fatalf("incorrect two directory status: %v", status)
	}
}
