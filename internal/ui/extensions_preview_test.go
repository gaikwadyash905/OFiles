package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
)

func TestBuiltinTextPreviewIsBoundedAndSanitized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.txt")
	content := strings.Repeat("row\n", 2_000) + strings.Repeat("x", textPreviewLimit*4)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, err := builtinTextPreview(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) > textPreviewLimit+100 || !strings.Contains(preview, "preview truncated to 120 lines") {
		t.Fatalf("preview was not bounded by bytes and lines: len=%d tail=%q", len(preview), preview[max(0, len(preview)-80):])
	}

	if err := os.WriteFile(path, []byte("hello\x1b[2J\x07"), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, err = builtinTextPreview(path)
	if err != nil || strings.ContainsAny(preview, "\x1b\x07") {
		t.Fatalf("unsafe preview %q, %v", preview, err)
	}
}

func TestExternalCommandOutputIsBounded(t *testing.T) {
	helper := shellTestHelper(t, "large-output")
	stdout, stderr, err := runExternalPayload(context.Background(), helper, nil)
	if !errors.Is(err, errExternalOutputLimit) {
		t.Fatalf("oversized command error = %v (stdout %d bytes, stderr %d bytes)", err, len(stdout), len(stderr))
	}
	if len(stdout) != maxExternalStdout || len(stderr) > maxExternalStderr {
		t.Fatalf("captured output lengths = stdout:%d stderr:%d", len(stdout), len(stderr))
	}
}

func TestLargeExtensionPayloadUsesStdinWithoutInflatingEnvironment(t *testing.T) {
	helper := shellTestHelper(t, "payload-stdin")
	t.Setenv("OFILES_PAYLOAD", "stale inherited value")
	payload := map[string]any{"event": "before-copy", "items": strings.Repeat("x", maxInlinePayloadEnv)}
	stdout, _, err := runExternalPayload(context.Background(), helper, payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout, "unset\n") || !strings.Contains(stdout, `"event":"before-copy"`) {
		t.Fatalf("large payload env/stdin contract: prefix=%q output length=%d", stdout[:min(len(stdout), 32)], len(stdout))
	}

	small := map[string]any{"event": "after-job"}
	t.Setenv(shellHelperModeEnv, "payload-env")
	stdout, _, err = runExternalPayload(context.Background(), helper, small)
	want := `{"event":"after-job"}`
	if err != nil || stdout != want {
		t.Fatalf("small payload env compatibility: output=%q err=%v", stdout, err)
	}
}

func TestCommandEnvironmentUsesPlatformKeyComparison(t *testing.T) {
	environment := []string{"OFILES_PAYLOAD=old", "ofiles_payload=lowercase", "OFILES_PAYLOAD_EXTRA=keep", "OTHER=value"}
	want := []string{"OFILES_PAYLOAD_EXTRA=keep", "OTHER=value"}
	if runtime.GOOS != "windows" {
		want = append([]string{"ofiles_payload=lowercase"}, want...)
	}
	if got := unsetCommandEnv(environment, "OFILES_PAYLOAD"); !reflect.DeepEqual(got, want) {
		t.Fatalf("removing payload left stale environment entries: got %q, want %q", got, want)
	}
	want = append(want, "OFILES_PAYLOAD=new")
	if got := setCommandEnv(environment, "OFILES_PAYLOAD", "new"); !reflect.DeepEqual(got, want) {
		t.Fatalf("setting payload did not replace every matching key: got %q, want %q", got, want)
	}
}

func TestHookWorkingDirResolvesRelativeToEventDirectory(t *testing.T) {
	helper := shellTestHelper(t, "cwd")
	root := t.TempDir()
	want := filepath.Join(root, "nested")
	if err := os.Mkdir(want, 0o755); err != nil {
		t.Fatal(err)
	}
	surface := newExtensionSurface(nil)
	response, err := surface.runHook("before-copy", config.HookConfig{
		Command:    helper,
		WorkingDir: "nested",
	}, map[string]any{"cwd": root})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(response.Message); got != want {
		t.Fatalf("hook ran in %q; want %q", got, want)
	}
}

func TestHookWorkingDirRejectsNULPath(t *testing.T) {
	surface := newExtensionSurface(nil)
	_, err := surface.runHook("before-copy", config.HookConfig{
		Command:    "pwd",
		WorkingDir: "bad\x00path",
	}, map[string]any{"cwd": t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "NUL") {
		t.Fatalf("hook working directory error = %v; want NUL path rejection", err)
	}
}

func TestBuiltinTextPreviewRecognizesCommonProjectFiles(t *testing.T) {
	for _, name := range []string{
		".gitignore", ".env.local", ".bashrc", ".editorconfig", ".dockerignore",
		"Cargo.lock", "go.sum", "Dockerfile", "main.rs", "query.sql", "schema.graphql",
	} {
		if !isPreviewableTextName(name) {
			t.Errorf("%q was not recognized as a text preview", name)
		}
	}
	for _, name := range []string{"archive.zip", "image.png", "program.exe"} {
		if isPreviewableTextName(name) {
			t.Errorf("%q was incorrectly recognized as a text preview", name)
		}
	}
}

func TestPreviewProviderStopsWhenSelectionChanges(t *testing.T) {
	helper := shellTestHelper(t, "wait")
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("OFILES_TEST_SHELL_STARTED", started)
	surface := &extensionSurface{
		previewProviders: []config.PreviewProviderConfig{{
			Extensions: []string{"*"},
			Command:    helper,
		}},
		previewTimeout: 30 * time.Second,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := surface.previewCmd(ctx, t.TempDir(), "file.txt", 1)
	result := make(chan tea.Msg, 1)
	go func() { result <- cmd() }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("preview provider did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case msg := <-result:
		if msg != nil {
			t.Fatalf("canceled preview delivered a message: %#v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("preview provider kept running after cancellation")
	}
}

func TestPreviewTextSettingOnlyDisablesBuiltinTextProvider(t *testing.T) {
	ctx := context.Background()
	cwd := t.TempDir()
	builtin := newExtensionSurface(nil)
	if cmd := builtin.previewCmd(ctx, cwd, "notes.txt", 1, false); cmd != nil {
		t.Fatal("disabled built-in text preview returned a command")
	}
	if cmd := builtin.previewCmd(ctx, cwd, "notes.txt", 1, true); cmd == nil {
		t.Fatal("enabled built-in text preview returned no command")
	}
	custom := &extensionSurface{previewProviders: []config.PreviewProviderConfig{{
		Extensions: []string{"pdf"},
		Command:    "printf preview",
	}}}
	if cmd := custom.previewCmd(ctx, cwd, "manual.pdf", 2, false); cmd == nil {
		t.Fatal("disabled text preview suppressed configured PDF provider")
	}
}

func TestFailedCustomTextPreviewFallsBackToBuiltin(t *testing.T) {
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "main.go"), []byte("package demo\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	surface := &extensionSurface{previewProviders: []config.PreviewProviderConfig{{
		Name:       "optional-bat",
		Extensions: []string{"go"},
		Command:    "ofiles-test-command-that-does-not-exist-8d4fa3",
	}}}
	cmd := surface.previewCmd(context.Background(), cwd, "main.go", 7, true)
	if cmd == nil {
		t.Fatal("custom text preview provider was not selected")
	}
	msg, ok := cmd().(PreviewDiffMsg)
	if !ok || !strings.Contains(msg.Diff, "package demo") {
		t.Fatalf("failed custom provider did not fall back to built-in text: %#v", msg)
	}

	cmd = surface.previewCmd(context.Background(), cwd, "main.go", 8, false)
	if _, ok := cmd().(PreviewErrorMsg); !ok {
		t.Fatal("disabled built-in fallback hid the custom provider error")
	}
}

func TestConfiguredBatPreviewReceivesQuotedPathAndKeepsColor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake shell executable test requires a Unix shell")
	}
	binDir := t.TempDir()
	bat := filepath.Join(binDir, "bat")
	script := "#!/bin/sh\nfor arg do file=$arg; done\nprintf '\\033[32m'\ncat \"$file\"\nprintf '\\033[0m'\n"
	if err := os.WriteFile(bat, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cwd := t.TempDir()
	path := filepath.Join(cwd, "main file.go")
	if err := os.WriteFile(path, []byte("package demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	surface := &extensionSurface{previewProviders: []config.PreviewProviderConfig{{
		Name:       "bat",
		Extensions: []string{"go"},
		Command:    `bat --color=always --style=numbers --paging=never --line-range 1:120 "$OFILES_PATH"`,
	}}, previewTimeout: 2 * time.Second}
	cmd := surface.previewCmd(context.Background(), cwd, filepath.Base(path), 3, true)
	msg, ok := cmd().(PreviewDiffMsg)
	if !ok || !strings.Contains(msg.Diff, "package demo") || !strings.Contains(msg.Diff, "\x1b[32m") {
		t.Fatalf("configured provider output was not preserved: %#v", msg)
	}
}

func TestCanceledExternalCommandStopsBackgroundChildren(t *testing.T) {
	helper := shellTestHelper(t, "spawn-child")
	dir := t.TempDir()
	started := filepath.Join(dir, "child-started")
	finished := filepath.Join(dir, "child-finished")
	probe := filepath.Join(dir, "child-probe")
	t.Setenv("OFILES_TEST_SHELL_STARTED", started)
	t.Setenv("OFILES_TEST_SHELL_FINISHED", finished)
	t.Setenv("OFILES_TEST_SHELL_CONTINUE", probe)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		err error
	}
	done := make(chan result, 1)
	go func() {
		_, _, err := runExternalPayload(ctx, helper, nil)
		done <- result{err: err}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background child did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case result := <-done:
		if result.err == nil {
			t.Fatal("canceled command returned without an error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled command waited for its background child")
	}
	// Probe only after cancellation completes. A fixed child-action delay can
	// expire during Windows taskkill startup, before cancellation has returned.
	if err := os.WriteFile(probe, []byte("probe"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(600 * time.Millisecond)
	if _, err := os.Stat(finished); !os.IsNotExist(err) {
		t.Fatalf("background child survived cancellation: stat error = %v", err)
	}
}
