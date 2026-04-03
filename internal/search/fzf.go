package search

import "strings"

// Real fuzzy matching using simple subsequence search
func FuzzyFind(list []string, pattern string) []string {
	if pattern == "" {
		return list
	}
	results := []string{}
	for _, item := range list {
		if match(item, pattern) {
			results = append(results, item)
		}
	}
	return results
}

func match(name, pat string) bool {
	nameNext := 0
	pat = strings.ToLower(pat)
	name = strings.ToLower(name)
	for i := 0; i < len(pat); i++ {
		idx := strings.IndexByte(name[nameNext:], pat[i])
		if idx == -1 {
			return false
		}
		nameNext += idx + 1
	}
	return true
}
