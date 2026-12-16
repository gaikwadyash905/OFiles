package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func stagedFiles(t *testing.T, root string) string {
	t.Helper()
	cmd := exec.Command("git", "diff", "--cached", "--name-only")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(output))
}

func selectTestFile(app *App, name string) {
	for i, file := range app.state.Files {
		if file.Name == name {
			app.state.Cursor = i
			return
		}
	}
}

func TestGitStageAndUnstageRunAsynchronously(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	selectTestFile(app, "alpha.txt")

	_, stageCmd := app.runCommand(":ga")
	if stageCmd == nil || app.state.Message != "Staging alpha.txt…" {
		t.Fatal("staging did not start in the background")
	}
	if got := stagedFiles(t, root); got != "" {
		t.Fatalf("file was staged before worker command ran: %q", got)
	}
	stageResult, ok := stageCmd().(fileMutationMsg)
	if !ok || stageResult.Err != nil {
		t.Fatalf("stage result: %#v", stageResult)
	}
	_, refreshCmd := app.Update(stageResult)
	if refreshCmd != nil {
		app.Update(refreshCmd())
	}
	if got := stagedFiles(t, root); got != "alpha.txt" {
		t.Fatalf("staged paths = %q", got)
	}

	_, unstageCmd := app.runCommand(":gu")
	if unstageCmd == nil || app.state.Message != "Unstaging alpha.txt…" {
		t.Fatal("unstaging did not start in the background")
	}
	unstageResult, ok := unstageCmd().(fileMutationMsg)
	if !ok || unstageResult.Err != nil {
		t.Fatalf("unstage result: %#v", unstageResult)
	}
	_, refreshCmd = app.Update(unstageResult)
	if refreshCmd != nil {
		app.Update(refreshCmd())
	}
	if got := stagedFiles(t, root); got != "" {
		t.Fatalf("unstaged paths = %q", got)
	}
}

func TestGitStageUsesRepositoryRelativePathFromNestedDirectory(t *testing.T) {
	app, root := createTestApp(t)
	initTestGitRepo(t, root)
	nested := filepath.Join(root, "subdir")
	if err := os.WriteFile(filepath.Join(nested, "nested.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Cwd = nested
	app.state.Files = []models.FileInfo{{Name: "nested.txt"}}
	app.state.AllFiles = app.state.Files
	_, cmd := app.runCommand(":ga")
	if cmd == nil {
		t.Fatal("nested staging did not return a worker command")
	}
	result, ok := cmd().(fileMutationMsg)
	if !ok || result.Err != nil {
		t.Fatalf("nested stage result: %#v", result)
	}
	if got := stagedFiles(t, root); got != filepath.Join("subdir", "nested.txt") {
		t.Fatalf("nested staged paths = %q", got)
	}
}
