package util

import (
	"strings"
	"testing"
)

func TestCompareFoldedMatchesLowercaseLexicalOrder(t *testing.T) {
	values := []string{"", "a", "A", "ä", "Ä", "z", "éclair", "Éclair", string([]byte{0xff}), "�"}
	for _, left := range values {
		for _, right := range values {
			got := CompareFolded(left, right)
			want := strings.Compare(strings.ToLower(left), strings.ToLower(right))
			if sign(got) != sign(want) {
				t.Errorf("CompareFolded(%q, %q) = %d, lowercase string comparison = %d", left, right, got, want)
			}
		}
	}
}

func TestNaturalCompareOrdersASCIIPathsNaturally(t *testing.T) {
	tests := []struct {
		left, right string
		want        int
	}{
		{"file2.go", "file10.go", -1},
		{"file2.go", "file02.go", -1},
		{"README2.md", "readme2.md", 0},
		{".hidden9", "0-visible", -1},
		{"pkg/a-20", "pkg/a-3", 1},
		{"file9é", "file10a", -1},
	}
	for _, test := range tests {
		if got := NaturalCompare(test.left, test.right); sign(got) != test.want {
			t.Errorf("NaturalCompare(%q, %q) = %d, want sign %d", test.left, test.right, got, test.want)
		}
	}
}

func sign(value int) int {
	if value < 0 {
		return -1
	}
	if value > 0 {
		return 1
	}
	return 0
}
