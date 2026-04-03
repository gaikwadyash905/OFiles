package fs

import (
	"bytes"
	"os/exec"
	"strings"
)

func GetGitStatus(dir string) map[string]string {
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	status := make(map[string]string)
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		if len(line) > 3 {
			code := strings.TrimSpace(line[:2])
			file := strings.TrimSpace(line[3:])
			status[file] = code
		}
	}
	return status
}

func GetGitDiff(dir, file string) string {
	cmd := exec.Command("git", "diff", "--color=always", file)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		return ""
	}
	return string(out)
}
