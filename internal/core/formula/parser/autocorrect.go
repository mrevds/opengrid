package parser

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// SuggestFormulaFix checks raw formula input for common entry mistakes (semicolon argument
// separators outside strings, unbalanced parentheses, or misspelled function names) and returns
// a suggested correction without silently modifying user input.
func SuggestFormulaFix(raw string, knownFuncs []string) (fixed, reason string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "=") || len(trimmed) < 2 {
		return "", "", false
	}

	knownSet := make(map[string]struct{}, len(knownFuncs))
	var sortedFuncs []string
	for _, fn := range knownFuncs {
		up := strings.ToUpper(strings.TrimSpace(fn))
		if up != "" {
			if _, exists := knownSet[up]; !exists {
				knownSet[up] = struct{}{}
				sortedFuncs = append(sortedFuncs, up)
			}
		}
	}
	sort.Strings(sortedFuncs)

	var reasons []string
	cur := trimmed

	// 1. Semicolon argument separators (e.g., European locale =SUM(A1;B1)) -> comma outside strings & braces.
	if replaced, changed := replaceSemicolonArgs(cur); changed {
		cur = replaced
		reasons = append(reasons, "Replace ';' argument separator with ','")
	}

	// 2. Balance missing or excess trailing closing parentheses.
	if balanced, bReason := balanceFormulaParens(cur); bReason != "" {
		cur = balanced
		reasons = append(reasons, bReason)
	}

	// 3. Misspelled function names (Levenshtein <= 2).
	if fnFixed, fnReasons := fixMisspelledFuncs(cur, knownSet, sortedFuncs); len(fnReasons) > 0 {
		cur = fnFixed
		reasons = append(reasons, fnReasons...)
	}

	if len(reasons) == 0 || cur == trimmed {
		return "", "", false
	}
	if _, err := Parse(cur); err != nil {
		return "", "", false
	}
	return cur, strings.Join(reasons, "; "), true
}

func replaceSemicolonArgs(s string) (string, bool) {
	var b strings.Builder
	b.Grow(len(s))
	inStr := false
	inSheetQ := false
	parenDepth := 0
	braceDepth := 0
	changed := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' && !inSheetQ {
			inStr = !inStr
			b.WriteByte(ch)
			continue
		}
		if ch == '\'' && !inStr {
			inSheetQ = !inSheetQ
			b.WriteByte(ch)
			continue
		}
		if !inStr && !inSheetQ {
			switch ch {
			case '(':
				parenDepth++
			case ')':
				if parenDepth > 0 {
					parenDepth--
				}
			case '{':
				braceDepth++
			case '}':
				if braceDepth > 0 {
					braceDepth--
				}
			case ';':
				if parenDepth > 0 && braceDepth == 0 {
					b.WriteByte(',')
					changed = true
					continue
				}
			}
		}
		b.WriteByte(ch)
	}
	return b.String(), changed
}

func balanceFormulaParens(s string) (string, string) {
	inStr := false
	inSheetQ := false
	balance := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' && !inSheetQ {
			inStr = !inStr
			continue
		}
		if ch == '\'' && !inStr {
			inSheetQ = !inSheetQ
			continue
		}
		if inStr || inSheetQ {
			continue
		}
		switch ch {
		case '(':
			balance++
		case ')':
			balance--
		}
	}
	if balance > 0 {
		suffix := strings.Repeat(")", balance)
		if balance == 1 {
			return s + suffix, "Add missing closing ')'"
		}
		return s + suffix, fmt.Sprintf("Add %d missing closing ')'", balance)
	}
	if balance < 0 {
		extra := -balance
		trimmed := strings.TrimRight(s, " ")
		removed := 0
		for removed < extra && strings.HasSuffix(trimmed, ")") {
			trimmed = strings.TrimSuffix(trimmed, ")")
			removed++
		}
		if removed == extra {
			return trimmed, "Remove extra closing ')'"
		}
	}
	return s, ""
}

func isFuncIdentStart(r byte) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_'
}

func isFuncIdentChar(r byte) bool {
	return isFuncIdentStart(r) || (r >= '0' && r <= '9') || r == '.'
}

func fixMisspelledFuncs(s string, knownSet map[string]struct{}, sortedFuncs []string) (string, []string) {
	if len(sortedFuncs) == 0 {
		return s, nil
	}
	var b strings.Builder
	b.Grow(len(s))
	var reasons []string
	inStr := false
	inSheetQ := false
	i := 0
	for i < len(s) {
		ch := s[i]
		if ch == '"' && !inSheetQ {
			inStr = !inStr
			b.WriteByte(ch)
			i++
			continue
		}
		if ch == '\'' && !inStr {
			inSheetQ = !inSheetQ
			b.WriteByte(ch)
			i++
			continue
		}
		if !inStr && !inSheetQ && isFuncIdentStart(ch) && (i == 0 || !isFuncIdentChar(s[i-1])) {
			j := i + 1
			for j < len(s) && isFuncIdentChar(s[j]) {
				j++
			}
			k := j
			for k < len(s) && unicode.IsSpace(rune(s[k])) {
				k++
			}
			if k < len(s) && s[k] == '(' {
				name := s[i:j]
				up := strings.ToUpper(name)
				if _, ok := knownSet[up]; !ok {
					if best, okBest := closestFunctionName(up, sortedFuncs); okBest {
						b.WriteString(best)
						reasons = append(reasons, fmt.Sprintf("Replace %q with %q", name, best))
						i = j
						continue
					}
				}
			}
		}
		b.WriteByte(ch)
		i++
	}
	return b.String(), reasons
}

func closestFunctionName(typed string, sortedFuncs []string) (string, bool) {
	maxDist := 2
	if len(typed) <= 2 {
		return "", false
	}
	if len(typed) == 3 {
		maxDist = 1
	}
	bestName := ""
	bestDist := maxDist + 1
	for _, cand := range sortedFuncs {
		if absInt(len(cand)-len(typed)) > maxDist {
			continue
		}
		d := damerauLevenshteinDist(typed, cand)
		if d < bestDist {
			bestDist = d
			bestName = cand
		}
	}
	return bestName, bestDist <= maxDist && bestName != ""
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// damerauLevenshteinDist computes edit distance treating adjacent transpositions (e.g. "SMU" <-> "SUM") as cost 1.
func damerauLevenshteinDist(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			m := d[i-1][j] + 1
			if d[i][j-1]+1 < m {
				m = d[i][j-1] + 1
			}
			if d[i-1][j-1]+cost < m {
				m = d[i-1][j-1] + cost
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				if trans := d[i-2][j-2] + 1; trans < m {
					m = trans
				}
			}
			d[i][j] = m
		}
	}
	return d[la][lb]
}
