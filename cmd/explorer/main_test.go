package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunVersionAndInvalidArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("version exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "OFiles ") || stderr.Len() != 0 {
		t.Fatalf("version output = %q, stderr = %q", stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--choose-dir", "--choose-file"}, &stdout, &stderr); code != 2 {
		t.Fatalf("invalid arguments exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "mutually exclusive") {
		t.Fatalf("invalid-argument output = %q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--unknown"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown-flag exit code = %d, want 2", code)
	}
	if got := strings.Count(stderr.String(), "flag provided but not defined"); got != 1 {
		t.Fatalf("unknown-flag diagnostic count = %d, stderr = %q", got, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("help exit code = %d, want 0", code)
	}
	if !strings.Contains(stderr.String(), "Usage of ofiles:") || !strings.Contains(stderr.String(), "no-config") {
		t.Fatalf("help output is incomplete: %q", stderr.String())
	}
}

func TestRunHeadlessJSONLList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello world.txt"), []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--jsonl", "--list", "--no-config", "--cwd", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("headless list exit code = %d, stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("headless list wrote stderr: %q", stderr.String())
	}

	type listEvent struct {
		Event   string `json:"event"`
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	var sawStart, sawList, sawDone bool
	for _, line := range bytes.Split(bytes.TrimSpace(stdout.Bytes()), []byte("\n")) {
		var event listEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid JSONL event %q: %v", line, err)
		}
		switch event.Event {
		case "command_start":
			sawStart = true
		case "list":
			sawList = true
			if len(event.Entries) != 1 || event.Entries[0].Name != "hello world.txt" {
				t.Fatalf("listed entries = %+v", event.Entries)
			}
		case "command_done":
			sawDone = true
		}
	}
	if !sawStart || !sawList || !sawDone {
		t.Fatalf("missing expected JSONL events: start=%t list=%t done=%t; output=%q", sawStart, sawList, sawDone, stdout.String())
	}
}

func TestCLIValidation(t *testing.T) {
	for _, args := range [][]string{
		{"--choose-file", "--choose-dir"},
		{"--choose-multi", "--jsonl"},
		{"--choose-dir", "--exec", "pwd"},
		{"--print0"},
		{"--choose-dir", "--choose-multi", "--print0"},
		{"first", "second"},
		{"--cwd", "first", "second"},
	} {
		if _, err := parseCLI(args); err == nil {
			t.Fatalf("accepted conflicting arguments %v", args)
		}
	}
}

func TestVersionOutputDoesNotPresentSourceCommitTimeAsBuildTime(t *testing.T) {
	if buildDate != "" {
		t.Skip("build metadata explicitly supplies a build time")
	}
	if got := versionOutput(); strings.Contains(got, " · built ") {
		t.Fatalf("version output reports a build time that was not supplied: %q", got)
	}
}

func TestCLIHelpVersionAndPaths(t *testing.T) {
	if _, err := parseCLIWithOutput([]string{"--help"}, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help: %v", err)
	}
	opts, err := parseCLI([]string{"--version"})
	if err != nil || !opts.version {
		t.Fatalf("version: %+v, %v", opts, err)
	}
	opts, err = parseCLI([]string{"--no-config", "--", "a path"})
	if err != nil || opts.cwd != "a path" || !opts.noConfig {
		t.Fatalf("path: %+v, %v", opts, err)
	}
	opts, err = parseCLI([]string{"--jsonl", "--exec", "pwd", "--exec", "ls"})
	if err != nil || !opts.headless || len(opts.exec) != 2 {
		t.Fatalf("commands: %+v, %v", opts, err)
	}
	opts, err = parseCLI([]string{"--choose-dir", "--print0"})
	if err != nil || !opts.chooseDir || !opts.print0 {
		t.Fatalf("NUL-delimited directory chooser: %+v, %v", opts, err)
	}
}

func TestFormatVersionOutputIncludesBuildMetadata(t *testing.T) {
	got := formatVersionOutput("v1.2.3", "0123456789abcdef", "2026-09-30T10:00:00Z", true)
	want := "OFiles v1.2.3 · commit 0123456789ab · built 2026-09-30T10:00:00Z · modified"
	if got != want {
		t.Fatalf("version output = %q; want %q", got, want)
	}
	if got := formatVersionOutput("", "", "", false); got != "OFiles devel" {
		t.Fatalf("default version output = %q; want OFiles devel", got)
	}
}

func TestStartupDirectorySelectsPassedFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a file.txt")
	if err := os.WriteFile(file, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotDir, selected := startupDirectory(file)
	if gotDir != dir || selected != "a file.txt" {
		t.Fatalf("file startup: dir=%q selected=%q", gotDir, selected)
	}
	gotDir, selected = startupDirectory(dir)
	if gotDir != dir || selected != "" {
		t.Fatalf("directory startup: dir=%q selected=%q", gotDir, selected)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	gotDir, selected = startupDirectory(".")
	if gotDir != cwd || selected != "" {
		t.Fatalf("relative directory startup: dir=%q selected=%q", gotDir, selected)
	}
	broken := filepath.Join(dir, "broken-link")
	if err := os.Symlink("missing", broken); err != nil {
		t.Fatal(err)
	}
	gotDir, selected = startupDirectory(broken)
	if gotDir != dir || selected != "broken-link" {
		t.Fatalf("broken link startup: dir=%q selected=%q", gotDir, selected)
	}
	dirLink := filepath.Join(dir, "directory-link")
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Fatal(err)
	}
	gotDir, selected = startupDirectory(dirLink)
	if gotDir != dirLink || selected != "" {
		t.Fatalf("directory link startup: dir=%q selected=%q", gotDir, selected)
	}
}
