package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func waitForPasteJob(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		switch msg := cmd().(type) {
		case JobCheckMsg:
			cmd = waitForJob(msg.Sub)
		case JobWrapperMsg:
			if done, ok := msg.Msg.(JobDoneMsg); ok {
				if done.Err != nil {
					t.Fatal(done.Err)
				}
				return
			}
			cmd = waitForJob(msg.Sub)
		default:
			t.Fatalf("unexpected job message %T", msg)
		}
	}
	t.Fatal("paste job timed out")
}

func completeOverwriteCheck(t *testing.T, app *App, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("missing overwrite check command")
	}
	message, ok := cmd().(overwriteCheckMsg)
	if !ok {
		t.Fatalf("expected overwrite check, got %T", message)
	}
	_, next := app.Update(message)
	return next
}

func completePastePlan(t *testing.T, app *App, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("missing paste planning command")
	}
	message, ok := cmd().(pastePlanMsg)
	if !ok {
		t.Fatalf("expected paste plan, got %T", message)
	}
	_, checkCmd := app.Update(message)
	return completeOverwriteCheck(t, app, checkCmd)
}

func TestPasteIntoSameDirectoryCreatesCopy(t *testing.T) {
	app, dir := createTestApp(t)
	source := filepath.Join(dir, "alpha.txt")
	firstCopy := filepath.Join(dir, "alpha (copy 1).txt")
	if err := os.WriteFile(firstCopy, []byte("keep existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	cmd := completePastePlan(t, app, app.doPaste("copy"))
	if cmd == nil || len(app.state.Jobs) != 1 || app.state.ConfirmAction != "" {
		t.Fatal("same-folder copy did not start a job")
	}
	waitForPasteJob(t, cmd)
	for path, want := range map[string]string{
		source:                                   "alpha content",
		firstCopy:                                "keep existing",
		filepath.Join(dir, "alpha (copy 2).txt"): "alpha content",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v", path, got, err)
		}
	}
}

func TestMovePlannerDoesNotOverwriteStagedSource(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "report.txt")
	other := filepath.Join(dir, "other", "report.txt")
	items, renamed, err := planPasteItems("move", dir, map[string]bool{self: true, other: true})
	if err != nil || renamed != 1 || len(items) != 1 || items[0].src != other || items[0].dst != filepath.Join(dir, "report (copy 1).txt") {
		t.Fatalf("unsafe move plan: items=%v renamed=%d err=%v", items, renamed, err)
	}
}

func TestPasteCollisionPreservesBothSources(t *testing.T) {
	app, dir := createTestApp(t)
	for name, content := range map[string]string{"A": "first", "B": "second"} {
		folder := filepath.Join(dir, name)
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(folder, "report.txt")
		if err := os.WriteFile(source, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		app.state.Staged[source] = true
	}
	cmd := completePastePlan(t, app, app.doPaste("copy"))
	if cmd == nil || app.state.ConfirmAction != "" {
		t.Fatal("colliding paste did not start safely")
	}
	waitForPasteJob(t, cmd)
	for path, want := range map[string]string{
		filepath.Join(dir, "report.txt"):          "first",
		filepath.Join(dir, "report (copy 1).txt"): "second",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v", path, got, err)
		}
	}
}

func TestPastePlannerProtectsStagedSourcesAndDotfiles(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, ".env")
	other := filepath.Join(dir, "other", ".env")
	if err := os.Mkdir(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{self, other} {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items, renamed, err := planPasteItems("copy", dir, map[string]bool{self: true, other: true})
	if err != nil || renamed != 2 || len(items) != 2 {
		t.Fatalf("plan: items=%v renamed=%d err=%v", items, renamed, err)
	}
	seen := map[string]bool{}
	for _, item := range items {
		if item.dst == self || seen[item.dst] || filepath.Base(item.dst) == " (copy 1).env" {
			t.Fatalf("unsafe destination %q", item.dst)
		}
		seen[item.dst] = true
	}
	if !seen[filepath.Join(dir, ".env (copy 1)")] || !seen[filepath.Join(dir, ".env (copy 2)")] {
		t.Fatalf("unexpected copy names: %v", seen)
	}
}

func TestPastePlannerAvoidsCaseFoldedDestinationCollisions(t *testing.T) {
	dir := t.TempDir()
	upper := filepath.Join(dir, "source-a", "Report.txt")
	lower := filepath.Join(dir, "source-b", "report.txt")
	for _, source := range []string{upper, lower} {
		if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items, renamed, err := planPasteItemsContextWithCaseMode(context.Background(), "copy", dir, map[string]bool{upper: true, lower: true}, true)
	if err != nil || len(items) != 2 || renamed != 1 {
		t.Fatalf("case-insensitive paste plan: items=%v renamed=%d err=%v", items, renamed, err)
	}
	first, second := pastePathKey(items[0].dst, true), pastePathKey(items[1].dst, true)
	if first == second {
		t.Fatalf("paste destinations collide after case folding: %q and %q", items[0].dst, items[1].dst)
	}
	if filepath.Base(items[1].dst) != "report (copy 1).txt" {
		t.Fatalf("second target = %q, want a distinct copy name", items[1].dst)
	}

	inPlace := filepath.Join(dir, "Report.txt")
	other := filepath.Join(dir, "source-c", "report.txt")
	if err := os.WriteFile(inPlace, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	protectedItems, _, err := planPasteItemsContextWithCaseMode(context.Background(), "move", dir, map[string]bool{inPlace: true, other: true}, true)
	if err != nil || len(protectedItems) != 1 || filepath.Base(protectedItems[0].dst) != "report (copy 1).txt" {
		t.Fatalf("case-insensitive staged-source protection: items=%v err=%v", protectedItems, err)
	}
}

func TestOverwriteRecheckDetectsChangedAndNewTargets(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("approved original"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := []jobItem{{src: filepath.Join(dir, "source.txt"), dst: target}}
	_, approved, err := existingTargets(context.Background(), items)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := overwriteTargetsChanged(items, approved); err != nil || changed {
		t.Fatalf("unchanged target: changed=%v err=%v", changed, err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("different target"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := overwriteTargetsChanged(items, approved); err != nil || !changed {
		t.Fatalf("replaced target: changed=%v err=%v", changed, err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if changed, err := overwriteTargetsChanged(items, approved); err != nil || !changed {
		t.Fatalf("removed target: changed=%v err=%v", changed, err)
	}
	if changed, err := overwriteTargetsChanged(items, nil); err != nil || changed {
		t.Fatalf("still absent target: changed=%v err=%v", changed, err)
	}
	if err := os.WriteFile(target, []byte("arrived during confirmation"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := overwriteTargetsChanged(items, nil); err != nil || !changed {
		t.Fatalf("new target: changed=%v err=%v", changed, err)
	}
}

func TestPasteReconfirmsDestinationChangedDuringPrompt(t *testing.T) {
	app, dir := createTestApp(t)
	sourceDir := filepath.Join(dir, "source")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "alpha.txt")
	if err := os.WriteFile(source, []byte("incoming"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.state.Staged[source] = true
	checkCmd := completePastePlan(t, app, app.doPaste("copy"))
	if checkCmd != nil || app.state.ConfirmAction == "" {
		t.Fatal("existing destination did not request confirmation")
	}
	if err := os.Remove(filepath.Join(dir, "alpha.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("arrived while confirming"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, batchCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if batchCmd == nil {
		t.Fatal("confirmation did not queue a target recheck")
	}
	batchMessage := batchCmd()
	var recheck overwriteRecheckMsg
	found := false
	if message, ok := batchMessage.(overwriteRecheckMsg); ok {
		recheck, found = message, true
	}
	if batch, ok := batchMessage.(tea.BatchMsg); ok {
		for _, command := range batch {
			if command == nil {
				continue
			}
			if message, ok := command().(overwriteRecheckMsg); ok {
				recheck, found = message, true
				break
			}
		}
	}
	if !found {
		t.Fatal("confirmation batch omitted overwrite recheck")
	}
	_, updatedCheck := app.Update(recheck)
	if updatedCheck == nil {
		t.Fatal("changed target did not trigger a fresh overwrite check")
	}
	checkMessage := updatedCheck()
	message, ok := checkMessage.(overwriteCheckMsg)
	if !ok {
		t.Fatalf("fresh check returned %T", checkMessage)
	}
	_, next := app.Update(message)
	if next != nil || app.state.ConfirmAction == "" {
		t.Fatal("changed destination was not presented for confirmation again")
	}
	if len(app.state.Jobs) != 0 {
		t.Fatal("paste job started before updated destination was confirmed")
	}
}
