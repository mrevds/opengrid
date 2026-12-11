package analysis

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// FuzzyOptions configures fuzzy text matching for deduplication and table JOINs.
type FuzzyOptions struct {
	Threshold    float64 // Minimum similarity in (0, 1], default 0.85
	NormalizeOrg bool    // Strip Russian/international legal forms (ООО, АО, ИП, LLC...), quotes, punctuation, ё→е
}

// NormalizeFuzzyOptions fills defaults and validates FuzzyOptions.
func NormalizeFuzzyOptions(opts FuzzyOptions) (FuzzyOptions, error) {
	if opts.Threshold == 0 {
		opts.Threshold = 0.85
	}
	if opts.Threshold <= 0 || opts.Threshold > 1 {
		return FuzzyOptions{}, fmt.Errorf("порог совпадения должен быть от 1%% до 100%%")
	}
	return opts, nil
}

// multiWordLegalForms are stripped before single-word legal forms (longest first).
var multiWordLegalForms = []string{
	"общество с ограниченной ответственностью",
	"публичное акционерное общество",
	"закрытое акционерное общество",
	"открытое акционерное общество",
	"индивидуальный предприниматель",
	"акционерное общество",
	"торговый дом",
}

// singleWordLegalForms lists Russian and international legal-entity tokens stripped when NormalizeOrg is enabled.
var singleWordLegalForms = map[string]struct{}{
	"ооо": {}, "оао": {}, "зао": {}, "пао": {}, "ао": {}, "ип": {},
	"тд": {}, "фгуп": {}, "муп": {}, "гуп": {}, "нко": {}, "ано": {},
	"снт": {}, "тсж": {}, "чп": {}, "кфх": {}, "пк": {}, "спк": {},
	"гбу": {}, "фгбу": {}, "мбу": {}, "гку": {}, "мбоу": {},
	"ooo": {}, "oao": {}, "zao": {}, "pao": {}, "ao": {}, "ip": {},
	"llc": {}, "ltd": {}, "inc": {}, "corp": {}, "gmbh": {}, "co": {},
}

// NormalizeEntity normalizes a string (e.g. a counterparty name like `ООО «Ромашка»` or `Ромашка ООО`)
// by lowercasing, mapping ё→е, stripping quotes/punctuation, collapsing whitespace, and optionally
// removing legal-entity forms.
func NormalizeEntity(raw string, normalizeOrg bool) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "ё", "е")

	// Replace quotes and punctuation with spaces while keeping letters and digits.
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	cleaned := strings.Join(strings.Fields(b.String()), " ")
	if cleaned == "" || !normalizeOrg {
		return cleaned
	}

	// Remove full multi-word legal form phrases bounded by word edges.
	padded := " " + cleaned + " "
	for _, phrase := range multiWordLegalForms {
		padded = strings.ReplaceAll(padded, " "+phrase+" ", " ")
	}
	tokens := strings.Fields(padded)
	filtered := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if _, isLegal := singleWordLegalForms[tok]; isLegal {
			continue
		}
		filtered = append(filtered, tok)
	}
	if len(filtered) == 0 {
		// Keep cleaned text if the cell consisted solely of a legal-form word (e.g. "ООО").
		return cleaned
	}
	return strings.Join(filtered, " ")
}

// Levenshtein computes the rune-level Levenshtein edit distance between a and b.
func Levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	return levenshteinRunes(ra, rb)
}

func levenshteinRunes(ra, rb []rune) int {
	if len(ra) < len(rb) {
		ra, rb = rb, ra
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		ai := ra[i-1]
		for j := 1; j <= len(rb); j++ {
			cost := 0
			if ai != rb[j-1] {
				cost = 1
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min(del, min(ins, sub))
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

type fuzzyKey struct {
	norm   string
	runes  []rune
	sorted string
	sRunes []rune
}

func buildFuzzyKey(raw string, normalizeOrg bool) fuzzyKey {
	norm := NormalizeEntity(raw, normalizeOrg)
	if norm == "" {
		return fuzzyKey{}
	}
	fk := fuzzyKey{
		norm:  norm,
		runes: []rune(norm),
	}
	if strings.ContainsRune(norm, ' ') {
		toks := strings.Fields(norm)
		slices.Sort(toks)
		fk.sorted = strings.Join(toks, " ")
		if fk.sorted != norm {
			fk.sRunes = []rune(fk.sorted)
		}
	}
	return fk
}

func fuzzyKeySimilarity(a, b fuzzyKey, threshold float64) float64 {
	if a.norm == "" && b.norm == "" {
		return 1.0
	}
	if a.norm == "" || b.norm == "" {
		return 0.0
	}
	if a.norm == b.norm {
		return 1.0
	}
	if a.sorted != "" && b.sorted != "" && a.sorted == b.sorted {
		return 1.0
	}
	if a.sorted != "" && a.sorted == b.norm {
		return 1.0
	}
	if b.sorted != "" && a.norm == b.sorted {
		return 1.0
	}

	simRunes := func(ra, rb []rune) float64 {
		maxLen := max(len(ra), len(rb))
		if maxLen == 0 {
			return 1.0
		}
		// Quick length-difference lower bound to avoid unnecessary Levenshtein DP.
		maxAllowedDist := int(math.Floor((1.0-threshold)*float64(maxLen) + 1e-9))
		diff := len(ra) - len(rb)
		if diff < 0 {
			diff = -diff
		}
		if diff > maxAllowedDist {
			return 0.0
		}
		dist := levenshteinRunes(ra, rb)
		return 1.0 - float64(dist)/float64(maxLen)
	}

	best := simRunes(a.runes, b.runes)
	if best >= 1.0 {
		return best
	}
	if len(a.sRunes) > 0 || len(b.sRunes) > 0 {
		sa := a.runes
		if len(a.sRunes) > 0 {
			sa = a.sRunes
		}
		sb := b.runes
		if len(b.sRunes) > 0 {
			sb = b.sRunes
		}
		if s := simRunes(sa, sb); s > best {
			best = s
		}
	}
	return best
}

// FuzzySimilarity returns the similarity score in [0, 1] between a and b after normalization.
func FuzzySimilarity(a, b string, normalizeOrg bool) float64 {
	ka := buildFuzzyKey(a, normalizeOrg)
	kb := buildFuzzyKey(b, normalizeOrg)
	return fuzzyKeySimilarity(ka, kb, 0.0)
}

// RemoveDuplicatesFuzzy removes rows inside rg whose key columns match an earlier kept row with
// FuzzySimilarity >= opts.Threshold (using organization/quote normalization + Levenshtein distance).
// Executed as a single undoable BatchCommand.
func RemoveDuplicatesFuzzy(
	wb *workbook.Workbook,
	hist *command.History,
	sheetID string,
	rg coord.RangeRef,
	keyColOffsets []int32,
	hasHeader bool,
	opts FuzzyOptions,
) (int, error) {
	normOpts, err := NormalizeFuzzyOptions(opts)
	if err != nil {
		return 0, err
	}
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return 0, err
	}
	n := rg.Normalize()
	startRow := n.Start.Row
	if hasHeader {
		startRow++
	}
	if startRow > n.End.Row {
		return 0, nil
	}
	numCols := int(n.End.Col - n.Start.Col + 1)
	if len(keyColOffsets) == 0 {
		keyColOffsets = make([]int32, numCols)
		for c := 0; c < numCols; c++ {
			keyColOffsets[c] = int32(c)
		}
	}

	type keptRow struct {
		origRow int32
		keys    []fuzzyKey
		raws    []string
		styles  []uint32
	}

	exactSeen := make(map[string]struct{})
	var kept []keptRow
	removed := 0

	for r := startRow; r <= n.End.Row; r++ {
		rowKeys := make([]fuzzyKey, len(keyColOffsets))
		var exactB strings.Builder
		for i, off := range keyColOffsets {
			col := n.Start.Col + off
			txt := sh.ValueAt(coord.CellRef{Row: r, Col: col}).DisplayString()
			fk := buildFuzzyKey(txt, normOpts.NormalizeOrg)
			rowKeys[i] = fk
			if i > 0 {
				exactB.WriteByte(0)
			}
			if fk.sorted != "" {
				exactB.WriteString(fk.sorted)
			} else {
				exactB.WriteString(fk.norm)
			}
		}
		exactKey := exactB.String()
		if _, dup := exactSeen[exactKey]; dup {
			removed++
			continue
		}

		isDup := false
		if normOpts.Threshold < 1.0 {
			for _, k := range kept {
				allMatch := true
				for i := range rowKeys {
					if fuzzyKeySimilarity(rowKeys[i], k.keys[i], normOpts.Threshold) < normOpts.Threshold-1e-9 {
						allMatch = false
						break
					}
				}
				if allMatch {
					isDup = true
					break
				}
			}
		}
		if isDup {
			removed++
			continue
		}

		exactSeen[exactKey] = struct{}{}
		rowRaw := make([]string, numCols)
		rowStyles := make([]uint32, numCols)
		for c := 0; c < numCols; c++ {
			ref := coord.CellRef{Row: r, Col: n.Start.Col + int32(c)}
			rowRaw[c] = sh.RawInputAt(ref)
			rowStyles[c] = sh.Grid.GetRecord(ref).StyleID
		}
		kept = append(kept, keptRow{origRow: r, keys: rowKeys, raws: rowRaw, styles: rowStyles})
	}
	if removed == 0 {
		return 0, nil
	}

	var cmds []command.Command
	for i := 0; i <= int(n.End.Row-startRow); i++ {
		r := startRow + int32(i)
		for c := 0; c < numCols; c++ {
			ref := coord.CellRef{Row: r, Col: n.Start.Col + int32(c)}
			raw := ""
			styleID := style.DefaultStyleID
			if i < len(kept) {
				raw = kept[i].raws[c]
				styleID = kept[i].styles[c]
				dRow := r - kept[i].origRow
				if dRow != 0 && strings.HasPrefix(raw, "=") {
					if parsed, pErr := parser.Parse(raw); pErr == nil {
						raw = "=" + ast.ShiftRefs(parsed, dRow, 0).Format()
					}
				}
			}
			cmds = append(cmds,
				&command.SetCellInputCommand{SheetID: sheetID, Ref: ref, Raw: raw},
				&command.SetCellStyleIDCommand{SheetID: sheetID, Ref: ref, StyleID: styleID},
			)
		}
	}
	if _, err := hist.Execute(wb, &command.BatchCommand{Name: "Нечёткое удаление дубликатов", Commands: cmds}); err != nil {
		return 0, err
	}
	return removed, nil
}

// FuzzyJoinResult extends SQLResult with the index of the similarity column (formatted as 0%).
type FuzzyJoinResult struct {
	SQLResult
	ScoreCol int
}

// JoinSheetsFuzzy performs an INNER or LEFT JOIN between two sheets using fuzzy key matching
// (organization/quote normalization + Levenshtein similarity >= opts.Threshold).
// Each left row joins against the highest-similarity right key(s) meeting the threshold,
// appending a "Совпадение" (0..1) column and the matched right key column for verification.
func JoinSheetsFuzzy(
	wb *workbook.Workbook,
	leftSheetID, rightSheetID, leftKeyCol, rightKeyCol, joinType string,
	opts FuzzyOptions,
) (FuzzyJoinResult, error) {
	normOpts, err := NormalizeFuzzyOptions(opts)
	if err != nil {
		return FuzzyJoinResult{}, err
	}
	leftSh, err := wb.SheetByID(leftSheetID)
	if err != nil {
		return FuzzyJoinResult{}, err
	}
	rightSh, err := wb.SheetByID(rightSheetID)
	if err != nil {
		return FuzzyJoinResult{}, err
	}
	lb, lok := leftSh.Grid.UsedBounds()
	rb, rok := rightSh.Grid.UsedBounds()
	if !lok || !rok {
		return FuzzyJoinResult{}, fmt.Errorf("оба листа должны содержать данные")
	}

	readHeaders := func(sh *workbook.Sheet, b coord.RangeRef) []string {
		cols := make([]string, 0, b.End.Col-b.Start.Col+1)
		for c := b.Start.Col; c <= b.End.Col; c++ {
			h := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: b.Start.Row, Col: c}).DisplayString())
			if h == "" {
				h = coord.ColToName(c)
			}
			cols = append(cols, h)
		}
		return cols
	}
	findIdx := func(headers []string, name string) int {
		want := strings.TrimSpace(name)
		for i, h := range headers {
			if strings.EqualFold(h, want) {
				return i
			}
		}
		return -1
	}

	leftHeaders := readHeaders(leftSh, lb)
	rightHeaders := readHeaders(rightSh, rb)
	lkIdx := findIdx(leftHeaders, leftKeyCol)
	if lkIdx < 0 {
		return FuzzyJoinResult{}, fmt.Errorf("ключевой столбец «%s» не найден на листе «%s»", leftKeyCol, leftSh.Name)
	}
	rkIdx := findIdx(rightHeaders, rightKeyCol)
	if rkIdx < 0 {
		return FuzzyJoinResult{}, fmt.Errorf("ключевой столбец «%s» не найден на листе «%s»", rightKeyCol, rightSh.Name)
	}

	type rightBucket struct {
		key  fuzzyKey
		rows [][]value.Value
	}
	bucketIdx := make(map[string]int)
	var buckets []rightBucket
	for r := rb.Start.Row + 1; r <= rb.End.Row; r++ {
		rowVals := make([]value.Value, len(rightHeaders))
		for c := range rightHeaders {
			rowVals[c] = rightSh.ValueAt(coord.CellRef{Row: r, Col: rb.Start.Col + int32(c)})
		}
		fk := buildFuzzyKey(rowVals[rkIdx].DisplayString(), normOpts.NormalizeOrg)
		if fk.norm == "" {
			continue
		}
		canonical := fk.norm
		if fk.sorted != "" {
			canonical = fk.sorted
		}
		if bi, ok := bucketIdx[canonical]; ok {
			buckets[bi].rows = append(buckets[bi].rows, rowVals)
		} else {
			bucketIdx[canonical] = len(buckets)
			buckets = append(buckets, rightBucket{key: fk, rows: [][]value.Value{rowVals}})
		}
	}

	// Output columns: all left columns, "Совпадение", then all right columns (including matched right key for transparency).
	leftNameSet := make(map[string]struct{}, len(leftHeaders)+1)
	outHeaders := make([]string, 0, len(leftHeaders)+len(rightHeaders)+1)
	for _, h := range leftHeaders {
		leftNameSet[strings.ToLower(h)] = struct{}{}
		outHeaders = append(outHeaders, h)
	}
	scoreCol := len(outHeaders)
	outHeaders = append(outHeaders, "Совпадение")
	leftNameSet["совпадение"] = struct{}{}

	for _, h := range rightHeaders {
		if _, dup := leftNameSet[strings.ToLower(h)]; dup {
			outHeaders = append(outHeaders, rightSh.Name+"."+h)
		} else {
			outHeaders = append(outHeaders, h)
		}
	}

	isLeftJoin := strings.EqualFold(strings.TrimSpace(joinType), "left")
	var outRows [][]value.Value

	for r := lb.Start.Row + 1; r <= lb.End.Row; r++ {
		leftRow := make([]value.Value, len(leftHeaders))
		for c := range leftHeaders {
			leftRow[c] = leftSh.ValueAt(coord.CellRef{Row: r, Col: lb.Start.Col + int32(c)})
		}
		lKey := buildFuzzyKey(leftRow[lkIdx].DisplayString(), normOpts.NormalizeOrg)

		var matchedRows [][]value.Value
		bestSim := 0.0
		if lKey.norm != "" {
			canonical := lKey.norm
			if lKey.sorted != "" {
				canonical = lKey.sorted
			}
			if bi, ok := bucketIdx[canonical]; ok {
				bestSim = 1.0
				matchedRows = buckets[bi].rows
			} else if normOpts.Threshold < 1.0 {
				bestBucket := -1
				for bi := range buckets {
					sim := fuzzyKeySimilarity(lKey, buckets[bi].key, normOpts.Threshold)
					if sim >= normOpts.Threshold-1e-9 && sim > bestSim+1e-9 {
						bestSim = sim
						bestBucket = bi
					}
				}
				if bestBucket >= 0 {
					matchedRows = buckets[bestBucket].rows
				}
			}
		}

		if len(matchedRows) == 0 {
			if isLeftJoin {
				combined := make([]value.Value, 0, len(outHeaders))
				combined = append(combined, leftRow...)
				combined = append(combined, value.Empty())
				for range rightHeaders {
					combined = append(combined, value.Empty())
				}
				outRows = append(outRows, combined)
			}
			continue
		}
		for _, rr := range matchedRows {
			combined := make([]value.Value, 0, len(outHeaders))
			combined = append(combined, leftRow...)
			combined = append(combined, value.Number(bestSim))
			combined = append(combined, rr...)
			outRows = append(outRows, combined)
		}
	}

	return FuzzyJoinResult{
		SQLResult: SQLResult{Columns: outHeaders, Rows: outRows},
		ScoreCol:  scoreCol,
	}, nil
}
