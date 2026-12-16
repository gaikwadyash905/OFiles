//go:build linux

package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func TestResumedMoveCheckpointProvidesVerifiedUndoEvidence(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, tc := range []struct {
		name        string
		crossDevice bool
		overwritten bool
		backup      bool
		wantKind    string
	}{
		{name: "same filesystem", wantKind: "rename"},
		{name: "cross device", crossDevice: true, wantKind: "move"},
		{name: "overwrote prior destination", overwritten: true},
		{name: "overwrote destination with verified backup", backup: true, wantKind: "overwrite-move"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "source.txt")
			destination := filepath.Join(root, "destination.txt")
			var backup *fs.TrashEntry
			if tc.backup {
				setOperationHistoryTrashHome(t)
				if err := os.WriteFile(destination, []byte("previous destination"), 0o600); err != nil {
					t.Fatal(err)
				}
				entry, err := fs.TrashWithResult(destination)
				if err != nil {
					t.Fatal(err)
				}
				backup = &entry
			}
			if err := os.WriteFile(destination, []byte("completed move"), 0o600); err != nil {
				t.Fatal(err)
			}
			item := jobItem{src: source, dst: destination}
			opts := defaultFileOpOptions()
			opts.Resume = true
			entry, err := completedItemEvidence(context.Background(), item, fs.OperationOutcome{
				ResolvedDestination: destination, Overwritten: tc.overwritten, CrossDeviceFallback: tc.crossDevice,
			}, int64(len("completed move")), backup)
			if err != nil {
				t.Fatal(err)
			}
			if !entry.Identity.Strong {
				t.Skip("platform does not expose stable filesystem identities")
			}
			signature := jobSignature("move", []jobItem{item}, opts)
			if err := persistCheckpoint(signature, jobCheckpoint{Completed: map[string]completedJobItem{jobKey(item): entry}}); err != nil {
				t.Fatal(err)
			}

			job, cmd := startJobWithTargets("move", []jobItem{item}, opts)
			if job == nil || cmd == nil {
				t.Fatal("resumed move job did not start")
			}
			done := collectJobDone(t, cmd)
			if done.Err != nil || len(done.MovedPaths) != 1 {
				t.Fatalf("resumed move result: err=%v moved=%v", done.Err, done.MovedPaths)
			}
			if tc.wantKind == "" {
				if len(done.UndoMoves) != 0 {
					t.Fatalf("overwritten move unexpectedly undoable: %v", done.UndoMoves)
				}
				return
			}
			if len(done.UndoMoves) != 1 || len(done.UndoSources) != 1 || len(done.UndoKinds) != 1 || done.UndoKinds[0] != tc.wantKind {
				t.Fatalf("resumed undo evidence: moves=%v sources=%d kinds=%v; want %q", done.UndoMoves, len(done.UndoSources), done.UndoKinds, tc.wantKind)
			}
			if tc.backup && (len(done.UndoBackups) != 1 || done.UndoBackups[0] == nil) {
				t.Fatalf("resumed overwrite undo lost its backup: %v", done.UndoBackups)
			}
		})
	}
}
