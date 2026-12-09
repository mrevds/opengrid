package funcs

import "strings"

// HasWildcards reports whether pattern contains Excel wildcard characters (*, ?, ~).
func HasWildcards(pattern string) bool {
	return strings.ContainsAny(pattern, "*?~")
}

// WildcardMatch performs case-insensitive Excel wildcard matching on full strings
// (* matches 0+ runes, ? matches 1 rune, ~*, ~?, ~~ match literal characters).
func WildcardMatch(text, pattern string) bool {
	tr := []rune(strings.ToLower(text))
	pr := parseWildcardPattern(strings.ToLower(pattern))
	return matchWildcardRunes(tr, pr)
}

// WildcardSearch finds the 0-based rune index of the first substring in haystack
// matching an Excel wildcard pattern (case-insensitive), or -1 if not found.
func WildcardSearch(haystack, pattern string) int {
	hr := []rune(strings.ToLower(haystack))
	pr := parseWildcardPattern(strings.ToLower(pattern))
	if len(pr) == 0 {
		return 0
	}
	for start := 0; start <= len(hr); start++ {
		if matchWildcardPrefix(hr[start:], pr) {
			return start
		}
	}
	return -1
}

type wcToken struct {
	kind uint8 // 0=literal, 1=?, 2=*
	ch   rune
}

func parseWildcardPattern(pat string) []wcToken {
	runes := []rune(pat)
	out := make([]wcToken, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '~':
			if i+1 < len(runes) {
				i++
				out = append(out, wcToken{kind: 0, ch: runes[i]})
			} else {
				out = append(out, wcToken{kind: 0, ch: '~'})
			}
		case '?':
			out = append(out, wcToken{kind: 1})
		case '*':
			if len(out) == 0 || out[len(out)-1].kind != 2 {
				out = append(out, wcToken{kind: 2})
			}
		default:
			out = append(out, wcToken{kind: 0, ch: runes[i]})
		}
	}
	return out
}

func matchWildcardRunes(text []rune, pat []wcToken) bool {
	ti, pi := 0, 0
	starIdx, matchIdx := -1, 0
	for ti < len(text) {
		switch {
		case pi < len(pat) && (pat[pi].kind == 1 || (pat[pi].kind == 0 && pat[pi].ch == text[ti])):
			ti++
			pi++
		case pi < len(pat) && pat[pi].kind == 2:
			starIdx = pi
			matchIdx = ti
			pi++
		case starIdx != -1:
			pi = starIdx + 1
			matchIdx++
			ti = matchIdx
		default:
			return false
		}
	}
	for pi < len(pat) && pat[pi].kind == 2 {
		pi++
	}
	return pi == len(pat)
}

func matchWildcardPrefix(text []rune, pat []wcToken) bool {
	// DP over suffix of text to see if ANY prefix of text matches pat.
	// Using backtracking with memoization bounded by pattern length.
	memo := make(map[int]bool)
	var rec func(ti, pi int) bool
	rec = func(ti, pi int) bool {
		if pi == len(pat) {
			return true
		}
		key := ti*(len(pat)+1) + pi
		if v, ok := memo[key]; ok {
			return v
		}
		var ok bool
		switch pat[pi].kind {
		case 2: // '*'
			ok = rec(ti, pi+1) || (ti < len(text) && rec(ti+1, pi))
		case 1: // '?'
			ok = ti < len(text) && rec(ti+1, pi+1)
		default:
			ok = ti < len(text) && text[ti] == pat[pi].ch && rec(ti+1, pi+1)
		}
		memo[key] = ok
		return ok
	}
	return rec(0, 0)
}
