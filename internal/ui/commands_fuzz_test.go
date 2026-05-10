package ui

import "testing"

func FuzzParseCommandArgs(f *testing.F) {
	f.Add("cp a b")
	f.Add("cp \"a b\" c")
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
