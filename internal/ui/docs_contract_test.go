package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestVisibleCommandRegistryEntriesAreDocumented(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for key, command := range CommandRegistry {
		if command.IsHidden {
			continue
		}
		pattern := regexp.MustCompile(`(^|[^[:alnum:]_-]):` + regexp.QuoteMeta(command.Name) + `($|[^[:alnum:]_-])`)
		if !pattern.Match(readme) {
			t.Errorf("visible command :%s (registry key %q) is missing from the README command reference", command.Name, key)
		}
	}
}
