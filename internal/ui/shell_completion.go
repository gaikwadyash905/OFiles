package ui

import (
	"os"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

func shellCompletionOS() string {
	if runtime.GOOS == "windows" && os.Getenv("SHELL") == "" {
		return "windows"
	}
	return "posix"
}

// Shell arguments use the shell's encoder, not the OFiles command parser.
// cmd expands percent variables even inside quotes. Delayed ! expansion also
// depends on the user's shell settings, so those paths are left for manual input.
func shellPathCompletionToken(path, dialect string) (string, bool) {
	if dialect != "windows" {
		return shellCompletionToken(path, "posix")
	}
	if path == "" || !utf8.ValidString(path) || strings.ContainsAny(path, "%!\"") {
		return "", false
	}
	for _, r := range path {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	// Double trailing backslashes before the closing quote for native argv
	// parsers. Other backslashes are literal, unlike in POSIX shell input.
	trailing := len(path) - len(strings.TrimRight(path, `\`))
	return `"` + path + strings.Repeat(`\`, trailing) + `"`, true
}

func scanWindowsShellCompletionWords(input string) []completionWord {
	var words []completionWord
	for i := 0; i < len(input); {
		for i < len(input) && (input[i] == ' ' || input[i] == '\t') {
			i++
		}
		if i == len(input) {
			break
		}
		start := i
		quoted := false
		var value strings.Builder
		for i < len(input) {
			if !quoted && (input[i] == ' ' || input[i] == '\t') {
				break
			}
			if input[i] == '\\' {
				begin := i
				for i < len(input) && input[i] == '\\' {
					i++
				}
				count := i - begin
				if i < len(input) && input[i] == '"' {
					value.WriteString(strings.Repeat(`\`, count/2))
					if count%2 == 1 {
						value.WriteByte('"')
					} else {
						quoted = !quoted
					}
					i++
				} else {
					value.WriteString(strings.Repeat(`\`, count))
				}
				continue
			}
			if input[i] == '"' {
				quoted = !quoted
				i++
				continue
			}
			if input[i] == '^' && !quoted && i+1 < len(input) {
				i++
			}
			value.WriteByte(input[i])
			i++
		}
		words = append(words, completionWord{value: value.String(), start: start, end: i})
	}
	return words
}
