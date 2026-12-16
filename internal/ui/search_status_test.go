package ui

import "testing"

func TestSearchMatchLabel(t *testing.T) {
	for _, tt := range []struct {
		count int
		want  string
	}{
		{count: 0, want: "SEARCH: 0 matches"},
		{count: 1, want: "SEARCH: 1 match"},
		{count: 5, want: "SEARCH: 5 matches"},
	} {
		if got := searchMatchLabel(tt.count); got != tt.want {
			t.Errorf("searchMatchLabel(%d) = %q, want %q", tt.count, got, tt.want)
		}
	}
}
