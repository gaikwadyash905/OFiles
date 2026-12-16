package search

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func BenchmarkFuzzyIndexLargeDirectory(b *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", size/1000), func(b *testing.B) {
			index := NewFuzzyIndex(benchmarkFuzzyPaths(size))
			// FindTop alternates its reusable match buffers. Prime both before
			// timing so the benchmark measures steady interactive queries rather
			// than charging the second call for one-time buffer allocation.
			index.FindTop("a", 200)
			index.FindTop("a", 200)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				index.FindTop("a", 200)
			}
		})
	}
}

func BenchmarkFuzzyIndexBuild(b *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", size/1000), func(b *testing.B) {
			paths := benchmarkFuzzyPaths(size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = NewFuzzyIndex(paths)
			}
		})
	}
}

func BenchmarkFuzzyIndexInteractiveQueries(b *testing.B) {
	for _, size := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", size/1000), func(b *testing.B) {
			index := NewFuzzyIndex(benchmarkFuzzyPaths(size))
			queries := []string{"s", "se", "ser", "serv", "service-", "service-0", "service-00", "service-000", "service-00", "service-0", "service-", "service", "serv", "ser", "se", "s"}
			// Query the same sequence twice to prime both alternating match
			// buffers before measuring interactive typing and backspacing.
			for _, query := range queries {
				index.FindTop(query, 200)
			}
			for _, query := range queries {
				index.FindTop(query, 200)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				index.FindTop(queries[i%len(queries)], 200)
			}
		})
	}
}

func benchmarkFuzzyPaths(size int) []string {
	paths := make([]string, size)
	for i := range paths {
		paths[i] = fmt.Sprintf("services/service-%04d/package/file-%06d.go", i/20, i)
	}
	return paths
}

func TestFuzzyRanking(t *testing.T) {
	got := FuzzyFind([]string{"a_l_p_h_a", "alphabet.txt", "alpha", "unrelated"}, "alpha")
	want := []string{"alpha", "alphabet.txt", "a_l_p_h_a"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFuzzyRankingPrefersAnExactFilenameMatchOverScatteredPathLetters(t *testing.T) {
	paths := []string{"a--b--c", "pkg/abc"}
	want := []string{"pkg/abc", "a--b--c"}
	if got := FuzzyFind(paths, "abc"); !reflect.DeepEqual(got, want) {
		t.Fatalf("fuzzy filename ranking = %v, want %v", got, want)
	}
	if got, count := FuzzyFindTop(paths, "abc", 1); count != 2 || !reflect.DeepEqual(got, want[:1]) {
		t.Fatalf("top filename ranking = %v (%d), want %v (2)", got, count, want[:1])
	}
	index := NewFuzzyIndex(paths)
	if got, count := index.FindTop("abc", 1); count != 2 || !reflect.DeepEqual(got, want[:1]) {
		t.Fatalf("indexed filename ranking = %v (%d), want %v (2)", got, count, want[:1])
	}
}

func TestUnicodeSubsequence(t *testing.T) {
	// These runes share UTF-8 bytes with the query but not its code points.
	if got := FuzzyFind([]string{"Ã©", "café", "CAFÉ"}, "é"); !reflect.DeepEqual(got, []string{"café", "CAFÉ"}) {
		t.Fatalf("matches: %v", got)
	}
}

func TestFuzzySearchUsesSmartCase(t *testing.T) {
	paths := []string{"README.md", "readme.md", "src/README.md", "Readme.txt"}
	gotInsensitive := FuzzyFind(paths, "readme")
	if len(gotInsensitive) != len(paths) {
		t.Fatalf("lowercase query matched %v, want all paths", gotInsensitive)
	}
	for _, path := range paths {
		if !slices.Contains(gotInsensitive, path) {
			t.Fatalf("lowercase query missed %q: %v", path, gotInsensitive)
		}
	}
	want := []string{"README.md", "src/README.md"}
	if got := FuzzyFind(paths, "README"); !reflect.DeepEqual(got, want) {
		t.Fatalf("uppercase query should be case-sensitive: %v, want %v", got, want)
	}

	index := NewFuzzyIndex(paths)
	if _, count := index.FindTop("read", 10); count != 4 {
		t.Fatalf("case-insensitive prefix count = %d, want 4", count)
	}
	if got, count := index.FindTop("README", 10); count != 2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("smart-case index results = %v (%d), want %v (2)", got, count, want)
	}
	if _, count := index.FindTop("read", 10); count != 4 {
		t.Fatalf("backspacing across case mode left only %d results, want 4", count)
	}
}

func TestFuzzyMatchPositionsAreRuneOffsetsAndHonorSmartCase(t *testing.T) {
	if got, want := FuzzyMatchPositions("src/README.md", "README"), []int{4, 5, 6, 7, 8, 9}; !slices.Equal(got, want) {
		t.Fatalf("case-sensitive positions = %v, want %v", got, want)
	}
	if got, want := FuzzyMatchPositions("世界/README.md", "readme"), []int{3, 4, 5, 6, 7, 8}; !slices.Equal(got, want) {
		t.Fatalf("Unicode path positions = %v, want %v", got, want)
	}
	if got := FuzzyMatchPositions("readme.md", "README"); got != nil {
		t.Fatalf("case-sensitive query matched lowercase path at %v", got)
	}
}

func TestFuzzyFindTopKeepsRankingAndCountsMatches(t *testing.T) {
	list := []string{"a_b", "ab", "ab", "alpha-beta", "cab", "a-long-path/b", "unrelated", "b/a", "á-b"}
	for _, pattern := range []string{"", "a", "ab", "b", "á", "missing"} {
		all := FuzzyFind(list, pattern)
		for _, limit := range []int{0, 1, 2, 4, 100} {
			got, count := FuzzyFindTop(list, pattern, limit)
			if count != len(all) || !slices.Equal(got, all[:min(limit, len(all))]) {
				t.Fatalf("pattern=%q limit=%d: got=%v count=%d want=%v", pattern, limit, got, count, all)
			}
		}
	}
}

func TestFuzzyIndexMatchesTopSearchAndCachesCandidateNormalization(t *testing.T) {
	list := []string{"alpha.go", "pkg/alpha_test.go", "beta.go", "a/l/p/h/a", "résumé.md"}
	index := NewFuzzyIndex(list)
	for _, pattern := range []string{"", "a", "alpha", "rés", "missing"} {
		for _, limit := range []int{0, 1, 3, 20} {
			got, count := index.FindTop(pattern, limit)
			want, wantCount := FuzzyFindTop(list, pattern, limit)
			if count != wantCount || !slices.Equal(got, want) {
				t.Fatalf("pattern=%q limit=%d: got=%v (%d), want=%v (%d)", pattern, limit, got, count, want, wantCount)
			}
		}
	}
	first := index.candidates[0]
	if len(index.candidates) != len(list) || string(index.text[first.textStart:first.textEnd]) != "alpha.go" {
		t.Fatalf("index did not retain normalized paths: %+v", index.candidates)
	}
}

func TestFuzzyIndexUnicodeLowercaseMatchesReferenceSearch(t *testing.T) {
	list := []string{"İstanbul.txt", "pkg/ΟΣ.txt", "CAFÉ.md", "résumé.go"}
	for _, pattern := range []string{"i", "İ", "σ", "Σ", "café", "CAFÉ", "rés"} {
		got, count := NewFuzzyIndex(list).FindTop(pattern, len(list))
		want := FuzzyFind(list, pattern)
		if count != len(want) || !slices.Equal(got, want) {
			t.Errorf("pattern=%q: index=%v (%d), reference=%v", pattern, got, count, want)
		}
	}
}

func TestFuzzyIndexNarrowsExtendedQueriesAndRebuildsAfterBackspace(t *testing.T) {
	index := NewFuzzyIndex([]string{"alpha.go", "alpine.go", "beta.go", "gamma.go"})
	if _, count := index.FindTop("a", 10); count != 4 {
		t.Fatalf("initial matches = %d, want 4", count)
	}
	if _, count := index.FindTop("al", 10); count != 2 || len(index.matches) != 2 {
		t.Fatalf("extended query matches = %d, cached candidates = %d; want 2", count, len(index.matches))
	}
	if _, count := index.FindTop("a", 10); count != 4 || len(index.matches) != 4 {
		t.Fatalf("backspace matches = %d, cached candidates = %d; want 4", count, len(index.matches))
	}
}
