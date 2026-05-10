package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestUISnapshotTransitions(t *testing.T) {
	base := models.UIState{
		Cwd:       "/tmp/work",
		Files:     []models.FileInfo{{Name: "alpha.txt", IsDir: false}, {Name: "dir", IsDir: true}},
		AllFiles:  []models.FileInfo{{Name: "alpha.txt", IsDir: false}, {Name: "dir", IsDir: true}},
		Cursor:    0,
		Width:     120,
		Height:    30,
		ShowIcons: false,
		Staged:    map[string]bool{},
	}

	cases := []struct {
		name  string
		state models.UIState
	}{
		{name: "normal", state: base},
		{name: "command", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeCommand
			s.Command = ":cp a b"
		})},
		{name: "search", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeSearch
			s.Search = "/alp"
		})},
		{name: "paste-prompt", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModePastePrompt
			s.Staged = map[string]bool{"/tmp/work/alpha.txt": true}
		})},
		{name: "git-conflict", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeGitConflict
			s.GitConflicts = []string{"alpha.txt", "dir/conflict.txt"}
			s.GitConflictCursor = 1
		})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderMillerLayout(tc.state, DefaultKeyHints())
			snapshotPath := filepath.Join("testdata", "snapshots", tc.name+".snap")
			if os.Getenv("UPDATE_SNAPSHOTS") == "1" {
				if err := os.WriteFile(snapshotPath, []byte(rendered), 0o644); err != nil {
					t.Fatalf("update snapshot %s: %v", snapshotPath, err)
				}
			}
			expected, err := os.ReadFile(snapshotPath)
			if err != nil {
				t.Fatalf("read snapshot %s: %v (run with UPDATE_SNAPSHOTS=1 once)", snapshotPath, err)
			}
			if rendered != string(expected) {
				t.Fatalf("snapshot mismatch for %s", tc.name)
			}
		})
	}
}

func with(base models.UIState, mutate func(*models.UIState)) models.UIState {
	clone := base
	clone.Files = append([]models.FileInfo(nil), base.Files...)
	clone.AllFiles = append([]models.FileInfo(nil), base.AllFiles...)
	clone.Staged = map[string]bool{}
	for k, v := range base.Staged {
		clone.Staged[k] = v
	}
	mutate(&clone)
	return clone
}
