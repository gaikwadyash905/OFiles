package ui

import (
	"reflect"
	"testing"
)

func TestExpandConfiguredCommandForwardsArgumentsAsSingleTokens(t *testing.T) {
	got, err := expandConfiguredCommand(`:branch "feature branch" ""`, map[string]string{"branch": "gco"})
	if err != nil {
		t.Fatal(err)
	}
	parts, err := parseCommandArgs(got)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"gco", "feature branch", ""}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("expanded command tokens = %#v, want %#v (command %q)", parts, want, got)
	}
}

func TestExpandConfiguredCommandSupportsFixedShellAliases(t *testing.T) {
	got, err := expandConfiguredCommand("gst", map[string]string{"gst": "!git status --short"})
	if err != nil || got != "!git status --short" {
		t.Fatalf("shell alias = %q, %v", got, err)
	}
	if _, err := expandConfiguredCommand("gst --ignored", map[string]string{"gst": "!git status --short"}); err == nil {
		t.Fatal("shell alias accepted arguments that could alter its command")
	}
}

func TestExpandConfiguredCommandSupportsChainsAndRejectsCycles(t *testing.T) {
	got, err := expandConfiguredCommand("show", map[string]string{"show": "hidden", "hidden": "set hidden"})
	if err != nil || got != "set hidden" {
		t.Fatalf("chained alias = %q, %v", got, err)
	}
	if _, err := expandConfiguredCommand("one", map[string]string{"one": "two", "two": "one"}); err == nil {
		t.Fatal("cyclic aliases were accepted")
	}
}

func TestExpandConfiguredCommandLeavesUnmatchedCommandsAlone(t *testing.T) {
	input := `:cd "a directory"`
	got, err := expandConfiguredCommand(input, map[string]string{"gst": "gs"})
	if err != nil || got != input {
		t.Fatalf("unmatched command = %q, %v; want %q", got, err, input)
	}
}

func TestRunCommandExecutesConfiguredAlias(t *testing.T) {
	app, _ := createTestApp(t)
	app.commandAliases = map[string]string{"showhidden": "set hidden"}
	model, _ := app.runCommand(":showhidden")
	if !model.(*App).state.ShowHidden {
		t.Fatal("configured alias did not execute its OFiles command")
	}
}

func TestConfiguredCommandAliasesCompleteWithTab(t *testing.T) {
	if got := autocompleteCommandTextWithAliases(":gbr", ".", map[string]string{"gbr": "gbr"}); got != ":gbr " {
		t.Fatalf("exact alias completion = %q", got)
	}
	if got := autocompleteCommandTextWithAliases(":br", ".", map[string]string{"branch": "gco"}); got != ":branch " {
		t.Fatalf("unique alias completion = %q", got)
	}
	if got := autocompleteCommandTextWithAliases(":b", ".", map[string]string{"branch": "gco", "browse": "fzf"}); got != ":b" {
		t.Fatalf("ambiguous alias completion = %q", got)
	}
}

func TestConfiguredCommandAliasesAppearInPaletteWithArguments(t *testing.T) {
	app, _ := createTestApp(t)
	app.commandAliases = map[string]string{"branch": "gco", "quickbranch": "branch"}
	var found bool
	for _, command := range app.commandPaletteCommands("quick") {
		if command.Name == "quickbranch" {
			found = true
			if command.Args != "<branch>" {
				t.Fatalf("chained branch alias arguments = %q", command.Args)
			}
		}
	}
	if !found {
		t.Fatal("chained configured alias did not appear in fuzzy command palette")
	}
}
