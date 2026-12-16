package ui

import "testing"

func FuzzParseCommandArgs(f *testing.F) {
	f.Add("cp a b")
	f.Add("cp \"a b\" c")
	f.Add("cp \"\" target")
	f.Add("N base/{a,b/,c}")
	f.Add("!ls -la")
	f.Add("git-switch feature/x")
	f.Add("\\")

	f.Fuzz(func(t *testing.T, input string) {
		args, err := parseCommandArgs(input)
		if err != nil {
			return
		}
		if len(args) > 8192 {
			t.Fatalf("unexpectedly high token count: %d", len(args))
		}
	})
}

func FuzzExpandCreateItems(f *testing.F) {
	f.Add("base/{one,two/,three}")
	f.Add("{{one,two},three}")
	f.Add("{left,right}{.go,.txt}")
	f.Add("{unterminated")
	f.Add(`escaped\{brace}`)

	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 16*1024 {
			return
		}
		items, err := expandCreateItems([]string{input})
		if err == nil && len(items) > maxCreateItems {
			t.Fatalf("expansion returned %d paths, limit is %d", len(items), maxCreateItems)
		}
	})
}
