package search

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type rankedCandidate struct {
	name  string
	score int
	index int
}

type preparedCandidate struct {
	name string
	// textStart/textEnd select this candidate's runes from the packed buffers.
	textStart     int
	textEnd       int
	basenameStart int
}

// FuzzyIndex stores normalized candidates so repeated interactive queries do
// not allocate and lowercase every path again on each keystroke.
type FuzzyIndex struct {
	candidates []preparedCandidate
	// Packed rune buffers avoid two per-path slice allocations during indexing.
	text           []rune
	exactText      []rune
	lastQuery      []rune
	matches        []int
	scratchMatches []int
	ranked         []rankedCandidate
	hasQuery       bool
	caseSensitive  bool
}

func NewFuzzyIndex(list []string) *FuzzyIndex {
	runeCount := 0
	for _, name := range list {
		runeCount += utf8.RuneCountInString(name)
	}
	index := &FuzzyIndex{
		candidates: make([]preparedCandidate, 0, len(list)),
		text:       make([]rune, 0, runeCount),
		exactText:  make([]rune, 0, runeCount),
	}
	for _, name := range list {
		start := len(index.text)
		basenameStart := 0
		runeIndex := 0
		for _, r := range name {
			index.exactText = append(index.exactText, r)
			index.text = append(index.text, unicode.ToLower(r))
			if r == '/' || r == '\\' {
				basenameStart = runeIndex + 1
			}
			runeIndex++
		}
		index.candidates = append(index.candidates, preparedCandidate{
			name: name, textStart: start, textEnd: len(index.text), basenameStart: basenameStart,
		})
	}
	return index
}

func (index *FuzzyIndex) FindTop(pattern string, limit int) ([]string, int) {
	if index == nil {
		return nil, 0
	}
	query, caseSensitive := normalizeQuery(pattern)
	narrowCandidates := index.hasQuery && index.caseSensitive == caseSensitive && runePrefix(query, index.lastQuery)
	candidateCount := len(index.candidates)
	if narrowCandidates {
		candidateCount = len(index.matches)
	}
	oldMatches := index.matches
	nextMatches := index.scratchMatches[:0]
	h := index.ranked[:0]
	maxRanked := min(max(limit, 0), candidateCount)
	if cap(h) < maxRanked {
		h = make([]rankedCandidate, 0, maxRanked)
	}
	consider := func(position int) {
		item := index.candidates[position]
		if pattern == "" {
			nextMatches = append(nextMatches, position)
			if len(h) < limit {
				h = pushRankedCandidate(h, rankedCandidate{name: item.name, index: position})
			}
			return
		}
		text := index.text[item.textStart:item.textEnd]
		if caseSensitive {
			text = index.exactText[item.textStart:item.textEnd]
		}
		score, ok := matchScoreName(text, item.basenameStart, query)
		if !ok {
			return
		}
		nextMatches = append(nextMatches, position)
		if limit <= 0 {
			return
		}
		candidate := rankedCandidate{name: item.name, score: score, index: position}
		if len(h) < limit {
			h = pushRankedCandidate(h, candidate)
		} else if candidate.score > h[0].score || candidate.score == h[0].score && candidate.index < h[0].index {
			h[0] = candidate
			fixRankedCandidateRoot(h)
		}
	}
	if narrowCandidates {
		for _, position := range index.matches {
			consider(position)
		}
	} else {
		for position := range index.candidates {
			consider(position)
		}
	}
	index.lastQuery = append(index.lastQuery[:0], query...)
	index.matches = nextMatches
	index.scratchMatches = oldMatches
	index.hasQuery = true
	index.caseSensitive = caseSensitive
	sort.Slice(h, func(i, j int) bool {
		if h[i].score == h[j].score {
			return h[i].index < h[j].index
		}
		return h[i].score > h[j].score
	})
	index.ranked = h
	results := make([]string, len(h))
	for i, candidate := range h {
		results[i] = candidate.name
	}
	return results, len(nextMatches)
}

// The bounded heap keeps the worst retained match at its root. Typed helpers
// avoid the interface boxing and per-push allocations of container/heap.
func pushRankedCandidate(h []rankedCandidate, candidate rankedCandidate) []rankedCandidate {
	h = append(h, candidate)
	for child := len(h) - 1; child > 0; {
		parent := (child - 1) / 2
		if !rankedCandidateWorse(h[child], h[parent]) {
			break
		}
		h[child], h[parent] = h[parent], h[child]
		child = parent
	}
	return h
}

func fixRankedCandidateRoot(h []rankedCandidate) {
	for parent := 0; ; {
		child := parent*2 + 1
		if child >= len(h) {
			return
		}
		if right := child + 1; right < len(h) && rankedCandidateWorse(h[right], h[child]) {
			child = right
		}
		if !rankedCandidateWorse(h[child], h[parent]) {
			return
		}
		h[parent], h[child] = h[child], h[parent]
		parent = child
	}
}

func rankedCandidateWorse(left, right rankedCandidate) bool {
	if left.score == right.score {
		return left.index > right.index
	}
	return left.score < right.score
}

// FuzzyFindTop returns the best limit matches and the total number of matches.
// Equal scores retain input order, matching FuzzyFind without sorting every hit.
func FuzzyFindTop(list []string, pattern string, limit int) ([]string, int) {
	return NewFuzzyIndex(list).FindTop(pattern, limit)
}

// FuzzyFind ranks Unicode subsequence matches. Lowercase queries ignore case;
// queries containing uppercase letters are case-sensitive. Equal scores retain input order.
func FuzzyFind(list []string, pattern string) []string {
	if pattern == "" {
		return append([]string(nil), list...)
	}
	query, caseSensitive := normalizeQuery(pattern)
	type candidate struct {
		name  string
		score int
	}
	matches := make([]candidate, 0)
	for _, name := range list {
		text := []rune(name)
		if !caseSensitive {
			text = []rune(strings.ToLower(name))
		}
		if score, ok := matchScoreName(text, basenameStart(text), query); ok {
			matches = append(matches, candidate{name, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	results := make([]string, len(matches))
	for i, item := range matches {
		results[i] = item.name
	}
	return results
}

func matchScoreName(text []rune, baseStart int, query []rune) (int, bool) {
	score, ok := matchScoreRunes(text, query)
	if !ok {
		return 0, false
	}
	base := text[baseStart:]
	if _, baseMatches := matchScoreRunes(base, query); baseMatches {
		// A query that identifies the filename itself should beat a coincidental
		// subsequence spread across earlier path components.
		score += 50
		if len(base) == len(query) {
			score += 500
		}
	}
	return score, true
}

func basenameStart(text []rune) int {
	for i := len(text) - 1; i >= 0; i-- {
		if text[i] == '/' || text[i] == '\\' {
			return i + 1
		}
	}
	return 0
}

func normalizeQuery(pattern string) ([]rune, bool) {
	caseSensitive := strings.IndexFunc(pattern, unicode.IsUpper) >= 0
	if !caseSensitive {
		pattern = strings.ToLower(pattern)
	}
	return []rune(pattern), caseSensitive
}

// FuzzyMatchPositions returns the rune offsets matched by a fuzzy query, or nil
// when the candidate does not match. Offsets refer to the original candidate;
// lowercase queries are case-insensitive and uppercase queries are exact-case.
func FuzzyMatchPositions(candidate, pattern string) []int {
	query, caseSensitive := normalizeQuery(pattern)
	if len(query) == 0 {
		return nil
	}
	text := []rune(candidate)
	if !caseSensitive {
		text = []rune(strings.ToLower(candidate))
	}
	positions, ok := subsequencePositions(text, query)
	if !ok {
		return nil
	}
	return positions
}

func matchScoreRunes(text, query []rune) (int, bool) {
	next, previous, score := 0, -2, 0
	for _, wanted := range query {
		found := -1
		for i := next; i < len(text); i++ {
			if text[i] == wanted {
				found = i
				break
			}
		}
		if found < 0 {
			return 0, false
		}
		score += 10
		if found == previous+1 {
			score += 15
		}
		if found == 0 || !unicode.IsLetter(text[found-1]) && !unicode.IsDigit(text[found-1]) {
			score += 20
		}
		score -= found - next
		previous, next = found, found+1
	}
	score -= len(text) - len(query)
	if runePrefix(text, query) {
		score += 100
	}
	if len(text) == len(query) {
		score += 1000
	}
	return score, true
}

func subsequencePositions(text, query []rune) ([]int, bool) {
	positions := make([]int, 0, len(query))
	next := 0
	for _, wanted := range query {
		found := -1
		for i := next; i < len(text); i++ {
			if text[i] == wanted {
				found = i
				break
			}
		}
		if found < 0 {
			return nil, false
		}
		positions = append(positions, found)
		next = found + 1
	}
	return positions, true
}

func runePrefix(text, prefix []rune) bool {
	if len(prefix) > len(text) {
		return false
	}
	for i, r := range prefix {
		if text[i] != r {
			return false
		}
	}
	return true
}
