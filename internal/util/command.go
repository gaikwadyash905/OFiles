package util

import (
	"fmt"
	"unicode"
)

// SplitCommandLine splits a command plus arguments without invoking a shell.
// It supports single and double quotes and backslash escapes for whitespace,
// quotes, and backslashes.
func SplitCommandLine(input string) ([]string, error) {
	var args []string
	var current []rune
	var quote rune
	tokenStarted := false
	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		character := runes[i]
		if character == '\\' && quote != '\'' {
			if i+1 == len(runes) {
				return nil, fmt.Errorf("trailing escape in command")
			}
			next := runes[i+1]
			escapeNext := quote == '"' && (next == '"' || next == '\\' || next == '$' || next == '`' || next == '\n')
			escapeNext = escapeNext || quote == 0 && (unicode.IsSpace(next) || next == '\\' || next == '"' || next == '\'')
			if escapeNext {
				current = append(current, next)
				tokenStarted = true
				i++
				continue
			}
			current = append(current, character)
			tokenStarted = true
			continue
		}
		if quote != 0 {
			if character == quote {
				quote = 0
			} else {
				current = append(current, character)
			}
			tokenStarted = true
			continue
		}
		if character == '\'' || character == '"' {
			quote = character
			tokenStarted = true
			continue
		}
		if unicode.IsSpace(character) {
			if tokenStarted {
				args = append(args, string(current))
				current = current[:0]
				tokenStarted = false
			}
			continue
		}
		current = append(current, character)
		tokenStarted = true
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c quote in command", quote)
	}
	if tokenStarted {
		args = append(args, string(current))
	}
	return args, nil
}
