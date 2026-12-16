package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/search"
)

func BenchmarkCurrentFolderFuzzyFinder(b *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", size/1000), func(b *testing.B) {
			names := make([]string, size)
			for i := range names {
				names[i] = fmt.Sprintf("MixedCase-project-file-%06d.txt", i)
				if i%100 == 0 {
					names[i] = fmt.Sprintf("MixedCase-needle-file-%06d.txt", i)
				}
			}
			b.Run("rebuild-and-rank", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					search.FuzzyFind(names, "needle")
				}
			})
			index := search.NewFuzzyIndex(names)
			index.FindTop("needle", 200)
			index.FindTop("needle", 200)
			b.Run("cached-top-200", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					index.FindTop("needle", 200)
				}
			})
		})
	}
}

func BenchmarkSearchLargeDirectory(b *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", size/1000), func(b *testing.B) {
			files := make([]models.FileInfo, size)
			for i := range files {
				name := fmt.Sprintf("MixedCase-project-file-%06d.txt", i)
				if i%100 == 0 {
					name = fmt.Sprintf("MixedCase-needle-file-%06d.txt", i)
				}
				files[i] = models.FileInfo{Name: name}
			}
			query := "needle"

			b.Run("normalize-each-query", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					matches := 0
					for _, file := range files {
						if strings.Contains(strings.ToLower(file.Name), query) {
							matches++
						}
					}
					if matches != len(files)/100 {
						b.Fatalf("matches = %d", matches)
					}
				}
			})

			b.Run("cached-normalization", func(b *testing.B) {
				app := &App{state: models.UIState{AllFiles: append([]models.FileInfo(nil), files...), Search: "/" + query}}
				app.applySearch()
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					app.applySearch()
				}
			})
		})
	}
}
