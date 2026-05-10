package util

import (
	"testing"
)

func FuzzResolvePath(f *testing.F) {
	f.Add("file.txt", "/tmp/work")
	f.Add("../a/../b", "/tmp/work")
	f.Add("~/demo", "/tmp/work")
	f.Add("", "/tmp/work")
	f.Add("./a b/c", "/tmp/work")

	f.Fuzz(func(t *testing.T, rawPath, cwd string) {
		_, err := ResolvePath(rawPath, cwd)
		if err != nil {
			return
		}
	})
}
