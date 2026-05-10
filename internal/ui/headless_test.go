package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRunHeadlessListJSONL(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "zeta"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("a"), 0o644); err != nil {
		t.Fatalf("create file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "beta.txt"), []byte("b"), 0o644); err != nil {
		t.Fatalf("create file: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := RunHeadless(HeadlessOptions{
		Cwd:       dir,
		UseConfig: false,
		JSONL:     true,
		List:      true,
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d: %s", exitCode, stderr.String())
	}

	lines := bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte("\n"))
	if len(lines) < 3 {
		t.Fatalf("expected multiple jsonl events, got %d: %s", len(lines), stdout.String())
	}

	var listEvent struct {
		Event   string `json:"event"`
		Entries []struct {
			Name  string `json:"name"`
			IsDir bool   `json:"is_dir"`
		} `json:"entries"`
	}
	found := false
	for _, line := range lines {
		if err := json.Unmarshal(line, &listEvent); err != nil {
			t.Fatalf("decode jsonl event: %v\n%s", err, string(line))
		}
		if listEvent.Event == "list" {
			found = true
			if len(listEvent.Entries) != 3 {
				t.Fatalf("expected 3 entries, got %d", len(listEvent.Entries))
			}
			if listEvent.Entries[0].Name != "zeta" || !listEvent.Entries[0].IsDir {
				t.Fatalf("expected directory first, got %#v", listEvent.Entries[0])
			}
		}
	}
	if !found {
		t.Fatalf("list event not found in output: %s", stdout.String())
	}
}
