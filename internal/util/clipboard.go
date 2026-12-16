package util

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type clipboardCommand struct {
	name string
	args []string
}

func CopyToClipboard(ctx context.Context, value string) error {
	return copyToClipboardWith(ctx, value, clipboardCommands(), exec.LookPath, runClipboardCommand)
}

type clipboardLookup func(string) (string, error)

type clipboardRunner func(context.Context, string, []string, string) (string, error)

func copyToClipboardWith(ctx context.Context, value string, commands []clipboardCommand, lookup clipboardLookup, run clipboardRunner) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var failures []error
	found := false
	for _, candidate := range commands {
		if err := ctx.Err(); err != nil {
			return err
		}
		path, err := lookup(candidate.name)
		if err != nil {
			continue
		}
		found = true
		if output, err := run(ctx, path, candidate.args, value); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failures = append(failures, fmt.Errorf("%s: %w: %s", candidate.name, err, strings.TrimSpace(output)))
			continue
		}
		return nil
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	if !found {
		if runtime.GOOS == "linux" {
			return errors.New("no X11 or Wayland clipboard session detected")
		}
		return fmt.Errorf("no clipboard helper found; install one of %s", clipboardCommandNames(commands))
	}
	return errors.New("no clipboard helper accepted the text")
}

func runClipboardCommand(ctx context.Context, path string, args []string, value string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(value)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func clipboardCommands() []clipboardCommand {
	return clipboardCommandsFor(runtime.GOOS, os.Getenv("WAYLAND_DISPLAY"), os.Getenv("DISPLAY"))
}

func clipboardCommandsFor(goos, waylandDisplay, display string) []clipboardCommand {
	switch goos {
	case "darwin":
		return []clipboardCommand{{name: "pbcopy"}}
	case "windows":
		return []clipboardCommand{{name: "clip"}}
	case "linux":
		commands := make([]clipboardCommand, 0, 3)
		if waylandDisplay != "" {
			commands = append(commands, clipboardCommand{name: "wl-copy"})
		}
		if display != "" {
			commands = append(commands,
				clipboardCommand{name: "xclip", args: []string{"-selection", "clipboard"}},
				clipboardCommand{name: "xsel", args: []string{"--clipboard", "--input"}},
			)
		}
		return commands
	default:
		return nil
	}
}

func clipboardCommandNames(commands []clipboardCommand) string {
	names := make([]string, len(commands))
	for i, command := range commands {
		names[i] = command.name
	}
	if len(names) == 0 {
		return "a platform clipboard helper"
	}
	return strings.Join(names, ", ")
}
