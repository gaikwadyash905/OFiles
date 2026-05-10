package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestRenderMillerLayoutVirtualizesHugeDirectories(t *testing.T) {
	files := make([]models.FileInfo, 50000)
	for i := range files {
		files[i] = models.FileInfo{Name: fmt.Sprintf("file%05d.txt", i)}
	}

	state := models.UIState{
		Cwd:      "/tmp",
		AllFiles: files,
		Files:    files,
		Cursor:   0,
		Width:    120,
		Height:   40,
	}

	rendered := renderMillerLayout(state, DefaultKeyHints())
	if strings.Contains(rendered, "file49999.txt") {
		t.Fatalf("render should only include the visible viewport, but it contained the last file")
	}
	if !strings.Contains(rendered, "file00000.txt") {
		t.Fatalf("render should include the first visible file")
	}
}
