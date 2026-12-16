package ui

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

func BenchmarkSortFilesLargeDirectory(b *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", size/1000), func(b *testing.B) {
			files := make([]models.FileInfo, size)
			for i := range files {
				ext := []string{".go", ".MD", ".txt", ".JSON"}[i%4]
				files[i] = models.FileInfo{Name: fmt.Sprintf("service-%04d/file-%06d%s", i/20, i, ext), Size: int64(i)}
			}
			for _, mode := range []string{"name", "ext"} {
				b.Run(mode, func(b *testing.B) {
					working := make([]models.FileInfo, len(files))
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						copy(working, files)
						sortFiles(working, mode, false)
					}
				})
			}
		})
	}
}

func BenchmarkSortFilesHighExtensionCardinality(b *testing.B) {
	for _, cardinality := range []int{1_000, 100_000} {
		for _, pattern := range []string{"sorted", "shuffled"} {
			files := make([]models.FileInfo, 100_000)
			for i := range files {
				index := i
				if pattern == "shuffled" {
					index = (i * 7_919) % len(files)
				}
				files[i] = models.FileInfo{Name: fmt.Sprintf("file-%06d.ext%06d", index, index%cardinality)}
			}
			b.Run(fmt.Sprintf("extensions-%d/%s", cardinality, pattern), func(b *testing.B) {
				for _, benchmark := range []struct {
					name string
					sort func([]models.FileInfo)
				}{
					{name: "grouped", sort: func(files []models.FileInfo) { sortFiles(files, "ext", false) }},
					{name: "comparator", sort: func(files []models.FileInfo) { sortFilesByComparator(files, "ext", false) }},
				} {
					b.Run(benchmark.name, func(b *testing.B) {
						working := make([]models.FileInfo, len(files))
						b.ReportAllocs()
						b.ResetTimer()
						for i := 0; i < b.N; i++ {
							copy(working, files)
							benchmark.sort(working)
						}
					})
				}
			})
		}
	}
}

func sortFilesByComparator(files []models.FileInfo, mode string, reverse bool) {
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		comparison := 0
		if mode == "ext" {
			comparison = util.CompareFolded(filepath.Ext(files[i].Name), filepath.Ext(files[j].Name))
		}
		if comparison == 0 {
			comparison = util.NaturalCompare(files[i].Name, files[j].Name)
		}
		if comparison == 0 {
			comparison = strings.Compare(files[i].Name, files[j].Name)
		}
		if reverse {
			return comparison > 0
		}
		return comparison < 0
	})
}

func TestSortTiesAndReverse(t *testing.T) {
	for _, mode := range []string{"name", "size", "time", "ext"} {
		for _, reverse := range []bool{false, true} {
			files := []models.FileInfo{{Name: "z.txt"}, {Name: "A.txt"}, {Name: "a.txt"}, {Name: "folder", IsDir: true}, {Name: "b.txt"}}
			sortFiles(files, mode, reverse)
			got := []string{}
			for _, file := range files {
				got = append(got, file.Name)
			}
			want := []string{"folder", "A.txt", "a.txt", "b.txt", "z.txt"}
			if reverse {
				want = []string{"folder", "z.txt", "b.txt", "a.txt", "A.txt"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s reverse=%v: %v", mode, reverse, got)
			}
			sortFiles(files, mode, reverse)
			for i, file := range files {
				if file.Name != want[i] {
					t.Fatal("sort not repeatable")
				}
			}
		}
	}
}

func TestExtensionSortMatchesComparatorOrdering(t *testing.T) {
	random := rand.New(rand.NewSource(42))
	for trial := 0; trial < 20; trial++ {
		files := make([]models.FileInfo, 400)
		for i := range files {
			name := fmt.Sprintf("%s-%d%s", []string{"file", "File", "éclair", ".hidden", "archive.tar"}[random.Intn(5)], random.Intn(80), []string{".go", ".GO", ".md", ".txt", "", ".tar.gz"}[random.Intn(6)])
			files[i] = models.FileInfo{Name: name, IsDir: random.Intn(5) == 0}
		}
		for _, reverse := range []bool{false, true} {
			got := append([]models.FileInfo(nil), files...)
			want := append([]models.FileInfo(nil), files...)
			sortFiles(got, "ext", reverse)
			sortFilesByComparator(want, "ext", reverse)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("trial %d reverse=%v: extension grouping changed comparator ordering", trial, reverse)
			}
		}
	}
}

func TestExtensionSortPreservesInvalidUTF8Ordering(t *testing.T) {
	files := []models.FileInfo{
		{Name: string([]byte{'z', '.', 0xff})},
		{Name: string([]byte{'a', '.', 0xff})},
		{Name: string([]byte{'b', '.', 0xfe})},
		{Name: "README.MD"},
		{Name: "readme.md"},
		{Name: "plain.txt"},
	}
	for _, reverse := range []bool{false, true} {
		got := append([]models.FileInfo(nil), files...)
		want := append([]models.FileInfo(nil), files...)
		sortFiles(got, "ext", reverse)
		sortFilesByComparator(want, "ext", reverse)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("invalid UTF-8 extension ordering reverse=%v: got %#v, want %#v", reverse, got, want)
		}
	}
}

func TestExtensionSortFallsBackForHighCardinality(t *testing.T) {
	files := make([]models.FileInfo, 1_000)
	for i := range files {
		files[i] = models.FileInfo{Name: fmt.Sprintf("file-%04d.ext-%04d", (i*137)%1_000, i), IsDir: i%9 == 0}
	}
	for _, reverse := range []bool{false, true} {
		got := append([]models.FileInfo(nil), files...)
		want := append([]models.FileInfo(nil), files...)
		sortFiles(got, "ext", reverse)
		sortFilesByComparator(want, "ext", reverse)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("high-cardinality fallback changed ordering (reverse=%v)", reverse)
		}
	}
}

func TestExtensionSortPreservesAlreadyOrderedFiles(t *testing.T) {
	files := []models.FileInfo{
		{Name: "dir-z", IsDir: true},
		{Name: "dir-a", IsDir: true},
		{Name: "archive.tar.gz"},
		{Name: "README.md"},
		{Name: "main.go"},
	}
	for _, reverse := range []bool{false, true} {
		want := append([]models.FileInfo(nil), files...)
		sortFilesByComparator(want, "ext", reverse)
		got := append([]models.FileInfo(nil), want...)
		sortFiles(got, "ext", reverse)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("already ordered files changed (reverse=%v): got %#v, want %#v", reverse, got, want)
		}
	}
}

func TestNameSortUsesNaturalNumberOrdering(t *testing.T) {
	files := []models.FileInfo{
		{Name: "file1000000000000000000000000000000000000"},
		{Name: "file10"},
		{Name: "file02"},
		{Name: "file2"},
		{Name: "file1"},
		{Name: "File3"},
	}
	sortFiles(files, "name", false)
	got := make([]string, len(files))
	for i, file := range files {
		got[i] = file.Name
	}
	want := []string{"file1", "file2", "file02", "File3", "file10", "file1000000000000000000000000000000000000"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("natural name sort = %v, want %v", got, want)
	}
	sortFiles(files, "name", true)
	for i := range files {
		if files[i].Name != want[len(want)-1-i] {
			t.Fatalf("reverse natural order = %v", files)
		}
	}
}

func TestSortAndFilterKeepSelectedFile(t *testing.T) {
	app, _ := createTestApp(t)
	for i, file := range app.state.Files {
		if file.Name == "beta.txt" {
			app.state.Cursor = i
		}
	}
	for _, mode := range []string{"size", "time", "ext", "name"} {
		app.state.SortMode = mode
		app.state.SortReverse = !app.state.SortReverse
		app.applySearch()
		if app.state.Files[app.state.Cursor].Name != "beta.txt" {
			t.Fatalf("lost selection after %s sort", mode)
		}
	}
	app.state.Search = "/txt"
	app.applySearch()
	if app.state.Files[app.state.Cursor].Name != "beta.txt" {
		t.Fatal("filter lost matching selection")
	}
}

func TestSearchFiltersWithoutChangingConfiguredOrder(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.AllFiles = []models.FileInfo{
		{Name: "zeta.txt", Size: 1},
		{Name: "alpha.txt", Size: 9},
		{Name: "adir", IsDir: true, Size: 0},
	}
	app.allFilesSorted = false
	app.state.SortMode = "size"
	app.state.SortReverse = false
	app.state.Search = "/txt"
	app.applySearch()
	got := []string{app.state.Files[0].Name, app.state.Files[1].Name}
	if !reflect.DeepEqual(got, []string{"alpha.txt", "zeta.txt"}) {
		t.Fatalf("size-sorted filter = %v", got)
	}
	app.state.SortReverse = true
	app.applySearch()
	got = []string{app.state.Files[0].Name, app.state.Files[1].Name}
	if !reflect.DeepEqual(got, []string{"zeta.txt", "alpha.txt"}) {
		t.Fatalf("reverse size-sorted filter = %v", got)
	}
}

func TestSearchNameCacheRefreshesWithDirectoryListing(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Search = "/needle"
	first := []models.FileInfo{{Name: "needle-old.txt"}, {Name: "other.txt"}}
	app.Update(first)
	if len(app.state.Files) != 1 || app.state.Files[0].Name != "needle-old.txt" {
		t.Fatalf("first filtered listing = %v", app.state.Files)
	}
	second := []models.FileInfo{{Name: "needle-new.txt"}, {Name: "other.txt"}}
	app.Update(second)
	if len(app.state.Files) != 1 || app.state.Files[0].Name != "needle-new.txt" {
		t.Fatalf("refreshed filtered listing = %v", app.state.Files)
	}
}
