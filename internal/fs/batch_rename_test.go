package fs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchRenamePlanAndApply(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "old-one.txt")
	second := filepath.Join(dir, "old-two.txt")
	unchanged := filepath.Join(dir, "notes.md")
	for path, contents := range map[string]string{first: "one", second: "two", unchanged: "notes"} {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := PlanBatchRename([]string{first, second, unchanged}, `^old-`, "new-")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0].Destination != filepath.Join(dir, "new-one.txt") || plan[1].Destination != filepath.Join(dir, "new-two.txt") {
		t.Fatalf("rename plan = %#v", plan)
	}
	if err := ApplyBatchRename(plan); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"new-one.txt": "one", "new-two.txt": "two", "notes.md": "notes"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestBatchRenamePlanRejectsInvalidNamesAndCollisions(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for _, path := range []string{first, second, filepath.Join(dir, "taken.txt")} {
		if err := os.WriteFile(path, []byte(path), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, pattern, replacement string
		paths                      []string
	}{
		{name: "duplicate target", pattern: `[ab]`, replacement: "c", paths: []string{first, second}},
		{name: "existing target", pattern: `^a`, replacement: "taken", paths: []string{first}},
		{name: "path separator", pattern: `^a`, replacement: "../escape", paths: []string{first}},
		{name: "invalid expression", pattern: "[", replacement: "x", paths: []string{first}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := PlanBatchRename(tc.paths, tc.pattern, tc.replacement); err == nil {
				t.Fatal("invalid batch rename plan was accepted")
			}
		})
	}
}

func TestBatchRenamePlanRejectsDestinationOwnedByUnchangedSelection(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, []byte(path), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := PlanBatchRename([]string{a, b}, `^a`, "b"); err == nil {
		t.Fatal("accepted a destination occupied by a selected item that would not move")
	}
}

func TestBatchRenameSupportsCycles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	if err := os.WriteFile(a, []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ApplyBatchRename([]RenamePlan{{Source: a, Destination: b}, {Source: b, Destination: a}}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(a); err != nil || string(got) != "B" {
		t.Fatalf("a.txt = %q, %v", got, err)
	}
	if got, err := os.ReadFile(b); err != nil || string(got) != "A" {
		t.Fatalf("b.txt = %q, %v", got, err)
	}
}

func TestBatchRenameRollsBackWhenCommitFails(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for path, contents := range map[string]string{a: "A", b: "B"} {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	call := 0
	renameFileNoReplace = func(source, destination string) error {
		call++
		if call == 4 {
			return errors.New("injected commit failure")
		}
		return original(source, destination)
	}
	err := ApplyBatchRename([]RenamePlan{{Source: a, Destination: filepath.Join(dir, "x.txt")}, {Source: b, Destination: filepath.Join(dir, "y.txt")}})
	if err == nil || !strings.Contains(err.Error(), "injected commit failure") {
		t.Fatalf("batch rename error = %v", err)
	}
	for path, want := range map[string]string{a: "A", b: "B"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("rollback %s = %q, %v; want %q", filepath.Base(path), got, err, want)
		}
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".ofiles-rename-*")); len(matches) != 0 {
		t.Errorf("rollback left temporary directories: %v", matches)
	}
}
