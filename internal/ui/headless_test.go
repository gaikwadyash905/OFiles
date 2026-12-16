package ui

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/fs"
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

func TestRunHeadlessListJSONLPreservesInvalidUTF8PathBytes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows paths are represented as Unicode")
	}
	root := t.TempDir()
	cwd := filepath.Join(root, string([]byte{'d', 0xff, 'r'}))
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	name := string([]byte{'f', 0xfe, '.', 't', 'x', 't'})
	if err := os.WriteFile(filepath.Join(cwd, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkTarget := string([]byte{'t', 0xfd, 'g', 't'})
	linkName := "broken-link"
	if err := os.Symlink(linkTarget, filepath.Join(cwd, linkName)); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	var stdout, stderr bytes.Buffer
	if code := RunHeadless(HeadlessOptions{Cwd: cwd, JSONL: true, List: true}, &stdout, &stderr); code != 0 {
		t.Fatalf("headless list failed: %s", stderr.String())
	}
	var event struct {
		Event     string `json:"event"`
		CwdBase64 string `json:"cwd_base64"`
		Entries   []struct {
			Name             string `json:"name"`
			NameBase64       string `json:"name_base64"`
			LinkTargetBase64 string `json:"link_target_base64"`
		} `json:"entries"`
	}
	for _, line := range bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte("\n")) {
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("decode JSONL event: %v\n%s", err, line)
		}
		if event.Event != "list" {
			continue
		}
		if got, err := base64.StdEncoding.DecodeString(event.CwdBase64); err != nil || string(got) != cwd {
			t.Fatalf("cwd_base64 = %q (decoded %q, %v), want raw cwd %q", event.CwdBase64, got, err, cwd)
		}
		foundName, foundLink := false, false
		for _, entry := range event.Entries {
			if got, err := base64.StdEncoding.DecodeString(entry.NameBase64); err == nil && string(got) == name {
				foundName = true
			}
			if entry.Name == linkName {
				got, err := base64.StdEncoding.DecodeString(entry.LinkTargetBase64)
				foundLink = err == nil && string(got) == linkTarget
			}
		}
		if !foundName || !foundLink {
			t.Fatalf("JSONL list lost raw filename or symlink target bytes: %+v", event.Entries)
		}
		return
	}
	t.Fatal("JSONL list event missing")
}

func TestRunHeadlessListIncludesSymlinkTarget(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "target"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(dir, "shortcut")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if code := RunHeadless(HeadlessOptions{Cwd: dir, JSONL: true, List: true}, &stdout, &stderr); code != 0 {
		t.Fatalf("headless list failed: %s", stderr.String())
	}
	var event struct {
		Event   string `json:"event"`
		Entries []struct {
			Name       string `json:"name"`
			IsSymlink  bool   `json:"is_symlink"`
			LinkTarget string `json:"link_target"`
		} `json:"entries"`
	}
	for _, line := range bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte("\n")) {
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		if event.Event != "list" {
			continue
		}
		for _, entry := range event.Entries {
			if entry.Name == "shortcut" {
				if !entry.IsSymlink || entry.LinkTarget != "target" {
					t.Fatalf("headless symlink entry = %+v", entry)
				}
				return
			}
		}
	}
	t.Fatal("headless list omitted the symlink")
}

func TestFileOperationArgsRejectTyposAndAllowDashNamedPaths(t *testing.T) {
	base := defaultFileOpOptions()
	if _, _, err := parseFileOpArgs([]string{"--conflict=skpi", "source", "destination"}, base); err == nil {
		t.Fatal("accepted misspelled conflict policy")
	}
	if _, _, err := parseFileOpArgs([]string{"--confict=skip", "source", "destination"}, base); err == nil {
		t.Fatal("accepted unknown long option")
	}
	if _, _, err := parseFileOpArgs([]string{"-bogus", "source", "destination"}, base); err == nil {
		t.Fatal("accepted unknown short option as a path")
	}
	opts, operands, err := parseFileOpArgs([]string{"--conflict=skip", "--", "--source", "--destination"}, base)
	if err != nil || opts.ConflictPolicy != fs.ConflictSkip || len(operands) != 2 || operands[0] != "--source" || operands[1] != "--destination" {
		t.Fatalf("options %+v, operands %v, error %v", opts, operands, err)
	}
}

func TestHeadlessCopyWithInvalidConflictPolicyPreservesDestination(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"source": "new", "destination": "keep"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	exitCode := RunHeadless(HeadlessOptions{Cwd: dir, UseConfig: false, JSONL: true, Exec: []string{"cp --conflict=skpi source destination"}}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("invalid policy succeeded: %s", stdout.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "destination"))
	if err != nil || string(got) != "keep" {
		t.Fatalf("destination = %q, %v", got, err)
	}
}

func TestHeadlessCopyParsesQuotedPathsWithSpaces(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source file.txt")
	destination := filepath.Join(dir, "destination file.txt")
	if err := os.WriteFile(source, []byte("copied content"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := RunHeadless(HeadlessOptions{
		Cwd:       dir,
		UseConfig: false,
		JSONL:     true,
		Exec:      []string{`cp "source file.txt" "destination file.txt"`},
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("copy failed with exit code %d: %s", exitCode, stderr.String())
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "copied content" {
		t.Fatalf("destination content = %q, %v", got, err)
	}

	var sawCopyDone bool
	for _, line := range bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte("\n")) {
		var event headlessEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("decode event: %v\n%s", err, line)
		}
		if event.Event == "copy_done" {
			sawCopyDone = true
		}
	}
	if !sawCopyDone {
		t.Fatalf("copy_done event missing: %s", stdout.String())
	}
}

func TestHeadlessCopyMoveDryRunJSONUsesStableNamesAndPreservesFiles(t *testing.T) {
	for _, fixture := range []struct{ command, event string }{{"cp", "copy_done"}, {"mv", "move_done"}} {
		t.Run(fixture.command, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source file.txt")
			destination := filepath.Join(dir, "destination file.txt")
			if err := os.WriteFile(source, []byte("new payload"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(destination, []byte("old payload"), 0o600); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			command := fixture.command + ` --dry-run "source file.txt" "destination file.txt"`
			if code := RunHeadless(HeadlessOptions{Cwd: dir, JSONL: true, Exec: []string{command}}, &stdout, &stderr); code != 0 {
				t.Fatalf("dry-run failed: %s", stderr.String())
			}

			var operation map[string]json.RawMessage
			for _, line := range bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte("\n")) {
				var event struct {
					Event     string                     `json:"event"`
					Operation map[string]json.RawMessage `json:"operation"`
				}
				if err := json.Unmarshal(line, &event); err != nil {
					t.Fatalf("decode event: %v\n%s", err, line)
				}
				if event.Event == fixture.event {
					operation = event.Operation
					break
				}
			}
			if operation == nil {
				t.Fatalf("%s operation missing: %s", fixture.event, stdout.String())
			}
			for _, name := range []string{"source", "destination", "resolved_destination", "skipped", "renamed", "overwritten", "created_destination", "dry_run", "cross_device_fallback", "bytes_transferred", "reason"} {
				if _, exists := operation[name]; !exists {
					t.Fatalf("operation field %q missing from %s", name, stdout.String())
				}
			}
			var dryRun bool
			if err := json.Unmarshal(operation["dry_run"], &dryRun); err != nil || !dryRun {
				t.Fatalf("dry_run field = %s, error %v", operation["dry_run"], err)
			}
			if _, exists := operation["DryRun"]; exists {
				t.Fatalf("operation uses Go field name instead of stable JSON name: %s", stdout.String())
			}
			var resolvedDestination string
			if err := json.Unmarshal(operation["resolved_destination"], &resolvedDestination); err != nil || resolvedDestination != destination {
				t.Fatalf("resolved_destination = %q, error %v", resolvedDestination, err)
			}
			for path, want := range map[string]string{source: "new payload", destination: "old payload"} {
				got, err := os.ReadFile(path)
				if err != nil || string(got) != want {
					t.Fatalf("dry-run changed %q: got %q, error %v", path, got, err)
				}
			}
		})
	}
}

func TestHeadlessCopyRejectsInteractiveOnlyJobOptions(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{"--workers=4", "--resume", "--no-resume"} {
		t.Run(option, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exitCode := RunHeadless(HeadlessOptions{
				Cwd:       dir,
				UseConfig: false,
				JSONL:     true,
				Exec:      []string{"cp " + option + " source destination"},
			}, &stdout, &stderr)
			if exitCode == 0 || !strings.Contains(stdout.String(), "available only for interactive background jobs") {
				t.Fatalf("headless copy did not explain unsupported option: exit=%d stdout=%s stderr=%s", exitCode, stdout.String(), stderr.String())
			}
			if _, err := os.Lstat(filepath.Join(dir, "destination")); !os.IsNotExist(err) {
				t.Fatalf("unsupported option still created destination: %v", err)
			}
		})
	}
}

func TestHeadlessCopyAllowsDashNamedDestinationAfterTerminator(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source"), []byte("copied"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	exitCode := RunHeadless(HeadlessOptions{
		Cwd:       dir,
		UseConfig: false,
		JSONL:     true,
		Exec:      []string{"cp source -- --workers"},
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("copy failed: %s %s", stdout.String(), stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "--workers"))
	if err != nil || string(got) != "copied" {
		t.Fatalf("dash-named destination = %q, %v", got, err)
	}
}

func TestHeadlessPermanentDeleteRequiresExplicitConfirmation(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "keep unless confirmed.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		`pdel "keep unless confirmed.txt"`,
		`pdel --confirm=WRONG "keep unless confirmed.txt"`,
		"pdel --confirm=DELETE",
	} {
		var stdout, stderr bytes.Buffer
		exitCode := RunHeadless(HeadlessOptions{
			Cwd: dir, UseConfig: false, JSONL: true, Exec: []string{command},
		}, &stdout, &stderr)
		if exitCode == 0 || !strings.Contains(stdout.String(), "usage: pdel --confirm=DELETE") {
			t.Fatalf("unconfirmed pdel was accepted: %q exit=%d stdout=%s stderr=%s", command, exitCode, stdout.String(), stderr.String())
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "keep" {
			t.Fatalf("unconfirmed pdel changed target: %q, %v", got, err)
		}
	}
	var stdout, stderr bytes.Buffer
	exitCode := RunHeadless(HeadlessOptions{
		Cwd: dir, UseConfig: false, JSONL: true, Exec: []string{`pdel --confirm=DELETE "keep unless confirmed.txt"`},
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("explicitly confirmed pdel failed: exit=%d stdout=%s stderr=%s", exitCode, stdout.String(), stderr.String())
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("confirmed pdel left target behind: %v", err)
	}
}
