package ui

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestFavoritePathsFollowDirectoryMovesAndDropDeletedPaths(t *testing.T) {
	app, root := createTestApp(t)
	oldDir := filepath.Join(root, "old")
	oldChild := filepath.Join(oldDir, "child")
	oldNested := filepath.Join(oldDir, "nested", "file")
	newDir := filepath.Join(root, "new")
	newChild := filepath.Join(root, "special-child")
	app.state.Favourites = []string{oldDir, oldChild, oldNested, filepath.Join(root, "keep")}

	if err := app.updateFavoritePaths([]MovedPath{
		{Source: oldDir, Destination: newDir},
		{Source: oldChild, Destination: newChild},
	}, []string{filepath.Join(root, "keep")}); err != nil {
		t.Fatal(err)
	}
	want := []string{newDir, newChild, filepath.Join(newDir, "nested", "file")}
	if !reflect.DeepEqual(app.state.Favourites, want) {
		t.Fatalf("favourites = %v, want %v", app.state.Favourites, want)
	}
}
