package analysis

import (
	"bufio"
	"cmp"
	"os"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// SpellChecker validates English words offline using a built-in business/everyday
// dictionary, optional system Hunspell/wordlists, and a user-extensible personal dictionary.
type SpellChecker struct {
	mu       sync.RWMutex
	enExact  map[string]struct{}
	enByLen  map[int][]string
	userDict map[string]struct{}
}

var (
	defaultSpellOnce sync.Once
	defaultSpellInst *SpellChecker
)

// DefaultSpellChecker returns a shared, lazily initialized English spellchecker.
func DefaultSpellChecker() *SpellChecker {
	defaultSpellOnce.Do(func() {
		defaultSpellInst = NewSpellChecker()
	})
	return defaultSpellInst
}

// NewSpellChecker creates a SpellChecker loaded with built-in English vocabulary and
// any available OS Hunspell/system wordlists.
func NewSpellChecker() *SpellChecker {
	sc := &SpellChecker{
		enExact:  make(map[string]struct{}, 2000),
		userDict: make(map[string]struct{}),
	}
	sc.loadBuiltin()
	sc.loadSystemDictionaries()
	sc.rebuildSuggestionLists()
	return sc
}

// AddUserWords registers custom user words (case-insensitive).
func (sc *SpellChecker) AddUserWords(words []string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	for _, w := range words {
		nw := normalizeSpellWord(w)
		if nw != "" {
			sc.userDict[nw] = struct{}{}
		}
	}
}

// CheckText extracts words from text and returns every unrecognized word (in order of appearance)
// with up to 6 ranked replacement suggestions.
func (sc *SpellChecker) CheckText(text string, extraUserWords map[string]struct{}) []SpellFinding {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	tokens := extractSpellTokens(text)
	if len(tokens) == 0 {
		return nil
	}
	var out []SpellFinding
	for _, tok := range tokens {
		if sc.isKnownLocked(tok, extraUserWords) {
			continue
		}
		out = append(out, SpellFinding{
			Word:        tok,
			Suggestions: sc.suggestLocked(tok, 6),
		})
	}
	return out
}

// SpellFinding is a single unrecognized word and its ranked replacement suggestions.
type SpellFinding struct {
	Word        string
	Suggestions []string
}

func (sc *SpellChecker) isKnownLocked(raw string, extra map[string]struct{}) bool {
	if shouldIgnoreToken(raw) {
		return true
	}
	w := normalizeSpellWord(raw)
	if utf8.RuneCountInString(w) <= 1 {
		return true
	}
	if _, ok := sc.userDict[w]; ok {
		return true
	}
	if _, ok := extra[w]; ok {
		return true
	}
	if isLatinWord(w) {
		if _, ok := sc.enExact[w]; ok {
			return true
		}
		return sc.matchesEnglishInflectionLocked(w)
	}
	// Non-Latin or mixed-script tokens (e.g. identifiers) are ignored.
	return true
}

func (sc *SpellChecker) matchesEnglishInflectionLocked(w string) bool {
	if len(w) < 4 {
		return false
	}
	try := func(cand string) bool {
		_, ok := sc.enExact[cand]
		return ok
	}
	if strings.HasSuffix(w, "ies") && len(w) > 4 && try(w[:len(w)-3]+"y") {
		return true
	}
	if strings.HasSuffix(w, "ied") && len(w) > 4 && try(w[:len(w)-3]+"y") {
		return true
	}
	for _, suf := range []string{"s", "es", "ed", "d", "ing", "er", "est", "ly", "tion", "ment"} {
		if len(w) > len(suf)+2 && strings.HasSuffix(w, suf) {
			base := w[:len(w)-len(suf)]
			if try(base) || try(base+"e") {
				return true
			}
			// Doubled final consonant: "running" -> "run", "stopped" -> "stop".
			if len(base) >= 3 && base[len(base)-1] == base[len(base)-2] && try(base[:len(base)-1]) {
				return true
			}
		}
	}
	return false
}

func (sc *SpellChecker) suggestLocked(raw string, limit int) []string {
	w := normalizeSpellWord(raw)
	runes := []rune(w)
	n := len(runes)
	if n == 0 {
		return nil
	}
	maxDist := 2
	if n <= 4 {
		maxDist = 1
	}

	if !isLatinWord(w) {
		return nil
	}
	byLen := sc.enByLen

	type cand struct {
		word string
		dist int
	}
	var hits []cand
	for candLen := max(2, n-maxDist); candLen <= n+maxDist; candLen++ {
		for _, dw := range byLen[candLen] {
			d := levenshteinRunes(runes, []rune(dw))
			if d <= maxDist {
				hits = append(hits, cand{word: dw, dist: d})
			}
		}
	}
	slices.SortFunc(hits, func(a, b cand) int {
		return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.word, b.word))
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	capFirst := isFirstUpper(raw)
	out := make([]string, len(hits))
	for i, h := range hits {
		if capFirst {
			out[i] = capitalizeFirst(h.word)
		} else {
			out[i] = h.word
		}
	}
	return out
}

// ReplaceWordInText replaces the first whole-word occurrence of wrongWord in text with replacement.
func ReplaceWordInText(text, wrongWord, replacement string) string {
	if wrongWord == "" {
		return text
	}
	runes := []rune(text)
	target := []rune(wrongWord)
	for i := 0; i <= len(runes)-len(target); i++ {
		if string(runes[i:i+len(target)]) != wrongWord {
			continue
		}
		leftOK := i == 0 || !isWordRune(runes[i-1])
		rightOK := i+len(target) == len(runes) || !isWordRune(runes[i+len(target)])
		if leftOK && rightOK {
			var b strings.Builder
			b.WriteString(string(runes[:i]))
			b.WriteString(replacement)
			b.WriteString(string(runes[i+len(target):]))
			return b.String()
		}
	}
	return strings.Replace(text, wrongWord, replacement, 1)
}

func extractSpellTokens(text string) []string {
	var tokens []string
	// Skip URLs and email addresses by splitting on whitespace first.
	for _, chunk := range strings.Fields(text) {
		low := strings.ToLower(chunk)
		if strings.Contains(low, "://") || strings.Contains(low, "@") || strings.HasPrefix(low, "www.") {
			continue
		}
		runes := []rune(chunk)
		start := -1
		for i := 0; i <= len(runes); i++ {
			inWord := i < len(runes) && isWordRune(runes[i])
			if inWord && start < 0 {
				start = i
			} else if !inWord && start >= 0 {
				tokens = append(tokens, string(runes[start:i]))
				start = -1
			}
		}
	}
	return tokens
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r)
}

func shouldIgnoreToken(tok string) bool {
	runes := []rune(tok)
	if len(runes) <= 1 {
		return true
	}
	// Ignore ALL-CAPS acronyms (USD, KPI, SQL, VAT, etc.).
	allUpper := true
	for _, r := range runes {
		if unicode.IsLetter(r) && !unicode.IsUpper(r) {
			allUpper = false
			break
		}
	}
	return allUpper && len(runes) <= 6
}

func normalizeSpellWord(w string) string {
	return strings.ToLower(strings.TrimSpace(w))
}

func isLatinWord(w string) bool {
	for _, r := range w {
		if !unicode.In(r, unicode.Latin) {
			return false
		}
	}
	return w != ""
}

func isFirstUpper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

func capitalizeFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func (sc *SpellChecker) loadSystemDictionaries() {
	// Load system Hunspell .dic or plain wordlists when present (best-effort, fast cap).
	enPaths := []string{
		"/usr/share/hunspell/en_US.dic",
		"/usr/share/myspell/dicts/en_US.dic",
		"/usr/share/dict/words",
	}
	for _, p := range enPaths {
		if sc.loadDictFile(p, 60_000) {
			break
		}
	}
}

func (sc *SpellChecker) loadDictFile(path string, maxWords int) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	count := 0
	for scanner.Scan() && count < maxWords {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		// Hunspell .dic format: "word/FLAGS".
		if slash := strings.IndexByte(line, '/'); slash >= 0 {
			line = line[:slash]
		}
		w := normalizeSpellWord(line)
		if utf8.RuneCountInString(w) < 2 {
			continue
		}
		if isLatinWord(w) {
			sc.enExact[w] = struct{}{}
			count++
		}
	}
	return count > 0
}

func (sc *SpellChecker) rebuildSuggestionLists() {
	sc.enByLen = make(map[int][]string)
	for w := range sc.enExact {
		l := utf8.RuneCountInString(w)
		sc.enByLen[l] = append(sc.enByLen[l], w)
	}
	for l := range sc.enByLen {
		slices.Sort(sc.enByLen[l])
	}
}

func (sc *SpellChecker) loadBuiltin() {
	// Core English business, accounting, spreadsheet, and everyday vocabulary.
	for _, w := range strings.Fields(builtinEnglishWords) {
		nw := normalizeSpellWord(w)
		if nw != "" {
			sc.enExact[nw] = struct{}{}
		}
	}
}

const builtinEnglishWords = `
hello world good morning evening thanks please welcome
workbook sheet table cell row column range formula function value total sum average count min max
accounting accountant tax revenue income expense profit loss balance asset liability credit debit invoice payment receipt statement bank
contract agreement order delivery shipment product service item price cost discount rate percent margin budget forecast scenario analysis report statistics
date period day week month quarter year january february march april may june july august september october november december
monday tuesday wednesday thursday friday saturday sunday
company client customer vendor supplier partner department branch office manager director analyst employee
city address phone email name title description code number status active pending done cancel draft approved verified
data filter sort search replace check error warning note comment link chart graph pivot print page header footer margin zoom view grid protect password file save open create delete add edit
new old first second third last main primary extra high low full empty current previous next
work project task deadline metric target actual variance growth trend model solver linear nonlinear
receive believe achieve separate calendar necessary business financial quarterly annual monthly weekly daily
`
