package analysis

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ReconcileStatus classifies each row of a two-table reconciliation report.
type ReconcileStatus string

// Reconciliation row statuses shown in the report.
const (
	ReconcileMatch     ReconcileStatus = "Matched"
	ReconcileDiff      ReconcileStatus = "Amount mismatch"
	ReconcileLeftOnly  ReconcileStatus = "Left only"
	ReconcileRightOnly ReconcileStatus = "Right only"
)

// ReconcileSpec configures a reconciliation between two sheets (row 0 is assumed to be headers).
type ReconcileSpec struct {
	LeftSheetID    string  `json:"leftSheetId"`
	RightSheetID   string  `json:"rightSheetId"`
	LeftKeyCol     int32   `json:"leftKeyCol"`     // Primary key column (e.g. ID or document number); -1 if matching only by Name
	RightKeyCol    int32   `json:"rightKeyCol"`    // Primary key column on right sheet; -1 if matching only by Name
	LeftDocCol     int32   `json:"leftDocCol"`     // Optional secondary key (e.g. document number); -1 = unused
	RightDocCol    int32   `json:"rightDocCol"`    // Optional secondary key on right sheet; -1 = unused
	LeftNameCol    int32   `json:"leftNameCol"`    // Optional name column for fuzzy match; -1 = unused
	RightNameCol   int32   `json:"rightNameCol"`   // Optional name column on right sheet; -1 = unused
	LeftAmountCol  int32   `json:"leftAmountCol"`  // Required numeric amount column
	RightAmountCol int32   `json:"rightAmountCol"` // Required numeric amount column
	FuzzyThreshold float64 `json:"fuzzyThreshold"` // 0..1 (default 0.80)
	Tolerance      float64 `json:"tolerance"`      // Max |diff| still treated as matched (< 0 defaults to 0.01)
}

// ReconcileRow is one line in the generated reconciliation report.
type ReconcileRow struct {
	Status      ReconcileStatus `json:"status"`
	Key         string          `json:"key"`
	DocNo       string          `json:"docNo"`
	LeftName    string          `json:"leftName"`
	RightName   string          `json:"rightName"`
	LeftAmount  float64         `json:"leftAmount"`
	RightAmount float64         `json:"rightAmount"`
	Diff        float64         `json:"diff"`
	Similarity  float64         `json:"similarity"`
	HasLeft     bool            `json:"hasLeft"`
	HasRight    bool            `json:"hasRight"`
	LeftRowNum  int32           `json:"leftRowNum"`
	RightRowNum int32           `json:"rightRowNum"`
}

// ReconcileResult holds summary metrics and all classified rows of a reconciliation report.
type ReconcileResult struct {
	LeftSheetName  string         `json:"leftSheetName"`
	RightSheetName string         `json:"rightSheetName"`
	MatchedCount   int            `json:"matchedCount"`
	DiffCount      int            `json:"diffCount"`
	LeftOnlyCount  int            `json:"leftOnlyCount"`
	RightOnlyCount int            `json:"rightOnlyCount"`
	LeftTotal      float64        `json:"leftTotal"`
	RightTotal     float64        `json:"rightTotal"`
	NetDiff        float64        `json:"netDiff"`
	Rows           []ReconcileRow `json:"rows"`
}

type recRecord struct {
	rowIdx  int32
	key     string
	keyNorm string
	doc     string
	docNorm string
	name    string
	fk      fuzzyKey
	amount  float64
	used    bool
}

func normKeyToken(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, "№", "")
	s = strings.ReplaceAll(s, "#", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseReconcileAmount(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\u00a0", "")
	if s == "" {
		return 0, false
	}
	hasComma := strings.Contains(s, ",")
	hasDot := strings.Contains(s, ".")
	switch {
	case hasComma && hasDot:
		if strings.LastIndexByte(s, '.') > strings.LastIndexByte(s, ',') {
			s = strings.ReplaceAll(s, ",", "")
		} else {
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		}
	case hasComma:
		if strings.Count(s, ",") == 1 {
			idx := strings.IndexByte(s, ',')
			frac := s[idx+1:]
			if (len(frac) == 1 || len(frac) == 2) && isAllDigits(frac) {
				s = s[:idx] + "." + frac
			} else {
				s = strings.ReplaceAll(s, ",", "")
			}
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func isTotalsLabel(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, prefix := range []string{"grand total", "subtotal", "total", "итого"} {
		if s == prefix {
			return true
		}
		if strings.HasPrefix(s, prefix) {
			r, _ := utf8.DecodeRuneInString(s[len(prefix):])
			if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
				return true
			}
		}
	}
	return false
}

func readReconcileRecords(sh *workbook.Sheet, keyCol, docCol, nameCol, amtCol int32) ([]recRecord, error) {
	b, ok := sh.Grid.UsedBounds()
	if !ok || b.End.Row <= b.Start.Row {
		return nil, fmt.Errorf("sheet %q has no data rows to reconcile", sh.Name)
	}
	var out []recRecord
	for r := b.Start.Row + 1; r <= b.End.Row; r++ {
		getStr := func(c int32) string {
			if c < 0 {
				return ""
			}
			return strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString())
		}
		key := getStr(keyCol)
		doc := getStr(docCol)
		name := getStr(nameCol)
		amtVal := sh.ValueAt(coord.CellRef{Row: r, Col: amtCol})
		amt := 0.0
		hasAmt := false
		if amtVal.Kind == value.KindNumber {
			amt = amtVal.Num
			hasAmt = true
		} else if f, ok := parseReconcileAmount(amtVal.DisplayString()); ok {
			amt = f
			hasAmt = true
		}
		// Skip completely blank or summary total rows.
		if key == "" && doc == "" && name == "" && !hasAmt {
			continue
		}
		if isTotalsLabel(key) || isTotalsLabel(name) {
			continue
		}
		out = append(out, recRecord{
			rowIdx:  r,
			key:     key,
			keyNorm: normKeyToken(key),
			doc:     doc,
			docNorm: normKeyToken(doc),
			name:    name,
			fk:      buildFuzzyKey(name, true),
			amount:  amt,
		})
	}
	return out, nil
}

// ReconcileTables compares two tables by exact key/doc and fuzzy counterparty name, classifying
// matches, amount discrepancies, left-only and right-only rows.
func ReconcileTables(wb *workbook.Workbook, spec ReconcileSpec) (ReconcileResult, error) {
	leftSh, err := wb.SheetByID(spec.LeftSheetID)
	if err != nil {
		return ReconcileResult{}, fmt.Errorf("left sheet not found: %w", err)
	}
	rightSh, err := wb.SheetByID(spec.RightSheetID)
	if err != nil {
		return ReconcileResult{}, fmt.Errorf("right sheet not found: %w", err)
	}
	if spec.LeftAmountCol < 0 || spec.RightAmountCol < 0 {
		return ReconcileResult{}, fmt.Errorf("specify an amount column for both tables")
	}
	if (spec.LeftKeyCol < 0 || spec.RightKeyCol < 0) && (spec.LeftNameCol < 0 || spec.RightNameCol < 0) {
		return ReconcileResult{}, fmt.Errorf("specify at least one key column or name column")
	}
	if spec.FuzzyThreshold <= 0 || spec.FuzzyThreshold > 1 {
		spec.FuzzyThreshold = 0.80
	}
	if spec.Tolerance < 0 {
		spec.Tolerance = 0.01
	}

	leftRecs, err := readReconcileRecords(leftSh, spec.LeftKeyCol, spec.LeftDocCol, spec.LeftNameCol, spec.LeftAmountCol)
	if err != nil {
		return ReconcileResult{}, err
	}
	rightRecs, err := readReconcileRecords(rightSh, spec.RightKeyCol, spec.RightDocCol, spec.RightNameCol, spec.RightAmountCol)
	if err != nil {
		return ReconcileResult{}, err
	}

	res := ReconcileResult{
		LeftSheetName:  leftSh.Name,
		RightSheetName: rightSh.Name,
	}
	for _, r := range leftRecs {
		res.LeftTotal += r.amount
	}
	for _, r := range rightRecs {
		res.RightTotal += r.amount
	}
	res.NetDiff = res.LeftTotal - res.RightTotal

	var matchedRows, diffRows, leftOnlyRows, rightOnlyRows []ReconcileRow
	hasKey := spec.LeftKeyCol >= 0 && spec.RightKeyCol >= 0
	hasDoc := spec.LeftDocCol >= 0 && spec.RightDocCol >= 0
	hasName := spec.LeftNameCol >= 0 && spec.RightNameCol >= 0

	// Pass 1: exact match on primary key (+ doc number if configured).
	if hasKey {
		for li := range leftRecs {
			lr := &leftRecs[li]
			if lr.keyNorm == "" {
				continue
			}
			bestIdx := -1
			bestAmtDiff := math.Inf(1)
			for ri := range rightRecs {
				rr := &rightRecs[ri]
				if rr.used || rr.keyNorm != lr.keyNorm {
					continue
				}
				if hasDoc && lr.docNorm != rr.docNorm {
					continue
				}
				d := math.Abs(lr.amount - rr.amount)
				if d < bestAmtDiff {
					bestAmtDiff = d
					bestIdx = ri
				}
			}
			if bestIdx >= 0 {
				rr := &rightRecs[bestIdx]
				lr.used = true
				rr.used = true
				sim := 1.0
				if hasName && lr.name != "" && rr.name != "" {
					sim = fuzzyKeySimilarity(lr.fk, rr.fk, 0)
				}
				row := makePairedRow(lr, rr, sim, spec.Tolerance)
				if row.Status == ReconcileMatch {
					matchedRows = append(matchedRows, row)
				} else {
					diffRows = append(diffRows, row)
				}
			}
		}
	}

	// Pass 2: fuzzy counterparty name match (respecting doc number when present).
	if hasName {
		for li := range leftRecs {
			lr := &leftRecs[li]
			if lr.used || lr.name == "" {
				continue
			}
			bestIdx := -1
			bestSim := -1.0
			bestAmtDiff := math.Inf(1)
			for ri := range rightRecs {
				rr := &rightRecs[ri]
				if rr.used || rr.name == "" {
					continue
				}
				if hasDoc && lr.docNorm != "" && rr.docNorm != "" && lr.docNorm != rr.docNorm {
					continue
				}
				sim := fuzzyKeySimilarity(lr.fk, rr.fk, spec.FuzzyThreshold)
				if sim < spec.FuzzyThreshold {
					continue
				}
				amtDiff := math.Abs(lr.amount - rr.amount)
				if sim > bestSim+1e-9 || (math.Abs(sim-bestSim) <= 1e-9 && amtDiff < bestAmtDiff) {
					bestSim = sim
					bestAmtDiff = amtDiff
					bestIdx = ri
				}
			}
			if bestIdx >= 0 {
				rr := &rightRecs[bestIdx]
				lr.used = true
				rr.used = true
				row := makePairedRow(lr, rr, bestSim, spec.Tolerance)
				if row.Status == ReconcileMatch {
					matchedRows = append(matchedRows, row)
				} else {
					diffRows = append(diffRows, row)
				}
			}
		}
	}

	// Collect remaining unmatched rows.
	for i := range leftRecs {
		lr := &leftRecs[i]
		if lr.used {
			continue
		}
		leftOnlyRows = append(leftOnlyRows, ReconcileRow{
			Status:     ReconcileLeftOnly,
			Key:        lr.key,
			DocNo:      lr.doc,
			LeftName:   lr.name,
			LeftAmount: lr.amount,
			Diff:       lr.amount,
			HasLeft:    true,
			LeftRowNum: lr.rowIdx + 1,
		})
	}
	for i := range rightRecs {
		rr := &rightRecs[i]
		if rr.used {
			continue
		}
		rightOnlyRows = append(rightOnlyRows, ReconcileRow{
			Status:      ReconcileRightOnly,
			Key:         rr.key,
			DocNo:       rr.doc,
			RightName:   rr.name,
			RightAmount: rr.amount,
			Diff:        -rr.amount,
			HasRight:    true,
			RightRowNum: rr.rowIdx + 1,
		})
	}

	res.MatchedCount = len(matchedRows)
	res.DiffCount = len(diffRows)
	res.LeftOnlyCount = len(leftOnlyRows)
	res.RightOnlyCount = len(rightOnlyRows)

	// Discrepancies first so accountants immediately see issues, matches at the bottom.
	res.Rows = make([]ReconcileRow, 0, res.DiffCount+res.LeftOnlyCount+res.RightOnlyCount+res.MatchedCount)
	res.Rows = append(res.Rows, diffRows...)
	res.Rows = append(res.Rows, leftOnlyRows...)
	res.Rows = append(res.Rows, rightOnlyRows...)
	res.Rows = append(res.Rows, matchedRows...)
	return res, nil
}

func makePairedRow(lr, rr *recRecord, sim, tol float64) ReconcileRow {
	diff := lr.amount - rr.amount
	status := ReconcileDiff
	if math.Abs(diff) <= tol {
		status = ReconcileMatch
		diff = 0
	}
	key := lr.key
	if key == "" {
		key = rr.key
	}
	doc := lr.doc
	if doc == "" {
		doc = rr.doc
	}
	return ReconcileRow{
		Status:      status,
		Key:         key,
		DocNo:       doc,
		LeftName:    lr.name,
		RightName:   rr.name,
		LeftAmount:  lr.amount,
		RightAmount: rr.amount,
		Diff:        diff,
		Similarity:  sim,
		HasLeft:     true,
		HasRight:    true,
		LeftRowNum:  lr.rowIdx + 1,
		RightRowNum: rr.rowIdx + 1,
	}
}
