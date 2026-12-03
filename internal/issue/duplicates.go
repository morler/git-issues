package issue

import (
	"sort"
	"strings"
	"unicode"
)

// duplicateStopWords is a short static list. It is deliberately small: a long
// list would need curation the project does not have, and title words that
// carry no signal here are few (articles, prepositions, glue verbs).
var duplicateStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"into": true, "onto": true, "this": true, "that": true, "these": true,
	"those": true, "when": true, "what": true, "which": true, "while": true,
	"after": true, "before": true, "via": true, "per": true,
	"not": true, "but": true, "are": true, "was": true, "were": true,
	"has": true, "have": true, "had": true, "will": true, "can": true,
}

// DuplicateTokens splits a title the mechanical way: lowercase, split on any
// non-letter non-digit rune, drop words shorter than three runes, and drop
// stop words. CJK text has no spaces, so each run of letters becomes one token
// as written; that is intentional, because the project title language is mixed
// and splitting CJK by character would make unrelated titles collide.
func DuplicateTokens(title string) map[string]bool {
	tokens := make(map[string]bool)

	var current strings.Builder
	flush := func() {
		if current.Len() == 0 {
			return
		}
		word := current.String()
		current.Reset()
		if duplicateStopWords[word] {
			return
		}
		// Short Latin words carry no signal, but a CJK run is a whole word:
		// "修复" is two runes and must survive. Splitting CJK by character
		// would make unrelated titles collide, so non-ASCII runs are kept
		// whole regardless of length.
		if isASCIIToken(word) && len([]rune(word)) < 3 {
			return
		}
		tokens[word] = true
	}

	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current.WriteRune(unicode.ToLower(r))
			continue
		}
		flush()
	}
	flush()

	return tokens
}

// isASCIIToken reports whether every rune is ASCII. The short-word filter is
// applied only to these: Latin glue words are short, CJK words are not, and
// "修复" would otherwise be dropped for being two runes long.
func isASCIIToken(word string) bool {
	for _, r := range word {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

// Jaccard is the shared-word ratio of two token sets. An empty set on both
// sides scores 0, not 1: two titles with no usable words are not duplicates,
// they are noise, and reporting them as a perfect match would be misleading.
func Jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	intersection := 0
	union := len(a)
	for token := range b {
		if a[token] {
			intersection++
			continue
		}
		union++
	}

	return float64(intersection) / float64(union)
}

// DuplicatePair is one candidate pair and its score.
type DuplicatePair struct {
	A     int     `json:"a"`
	B     int     `json:"b"`
	Score float64 `json:"score"`
}

// FindDuplicatePairs compares every eligible pair once (a < b) and keeps those
// at or above threshold. O(n^2) is fine at this project file scale, and the
// comparison is title-only: bodies are free-form Markdown whose link and
// command noise would swamp the word overlap.
//
// Pairs are ordered by score descending, then by the smaller ID, then by the
// larger ID, so output is stable regardless of input order.
func FindDuplicatePairs(issues []*Issue, threshold float64) []DuplicatePair {
	tokens := make(map[int]map[string]bool, len(issues))
	for _, iss := range issues {
		tokens[iss.ID] = DuplicateTokens(iss.Title)
	}

	pairs := make([]DuplicatePair, 0)
	for i, first := range issues {
		for _, second := range issues[i+1:] {
			score := Jaccard(tokens[first.ID], tokens[second.ID])
			if score < threshold || score == 0 {
				continue
			}
			a, b := first.ID, second.ID
			if a > b {
				a, b = b, a
			}
			pairs = append(pairs, DuplicatePair{A: a, B: b, Score: score})
		}
	}

	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].Score != pairs[j].Score {
			return pairs[i].Score > pairs[j].Score
		}
		if pairs[i].A != pairs[j].A {
			return pairs[i].A < pairs[j].A
		}
		return pairs[i].B < pairs[j].B
	})
	return pairs
}
