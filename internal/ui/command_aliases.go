package ui

import (
	"sort"
	"strings"

	"github.com/gaikwadyash905/OFiles/internal/search"
)

func (a *App) commandMetadata(name string) (CommandMetadata, bool) {
	target, ok := a.commandAliases[name]
	if !ok {
		return GetCommandMetadata(name)
	}
	metadata := CommandMetadata{Name: name, Description: "Custom alias for " + strings.TrimSpace(target), Category: "custom"}
	visited := map[string]bool{name: true}
	fixedArguments := false
	for depth := 0; depth < 16 && !strings.HasPrefix(strings.TrimSpace(target), "!"); depth++ {
		parts, err := parseCommandArgs(target)
		if err != nil || len(parts) == 0 {
			break
		}
		targetName := strings.TrimPrefix(parts[0], ":")
		fixedArguments = fixedArguments || len(parts) > 1
		if nested, found := a.commandAliases[targetName]; found {
			if visited[targetName] {
				break
			}
			visited[targetName] = true
			target = nested
			continue
		}
		if !fixedArguments {
			if targetMetadata, found := GetCommandMetadata(targetName); found {
				metadata.Args = targetMetadata.Args
			}
		}
		break
	}
	return metadata, true
}

func (a *App) commandPaletteCommands(query string) []CommandMetadata {
	commands := FuzzyMatchCommands(query)
	seen := make(map[string]bool, len(commands))
	for index, command := range commands {
		seen[command.Name] = true
		if _, custom := a.commandAliases[command.Name]; custom {
			commands[index], _ = a.commandMetadata(command.Name)
		}
	}
	aliases := make([]string, 0, len(a.commandAliases))
	for name := range a.commandAliases {
		if !seen[name] {
			aliases = append(aliases, name)
		}
	}
	sort.Strings(aliases)
	for _, name := range search.FuzzyFind(aliases, query) {
		metadata, _ := a.commandMetadata(name)
		commands = append(commands, metadata)
	}
	return commands
}
