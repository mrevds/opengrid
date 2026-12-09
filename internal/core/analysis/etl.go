package analysis

import (
	"fmt"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// UnpivotRange converts a wide table (e.g. City | Jan | Feb | Mar) into a normalized
// long table (City | Attribute | Value), preserving the first idColCount columns as key columns.
// Row 0 of rg is treated as the header row.
func UnpivotRange(wb *workbook.Workbook, sheetID string, rg coord.RangeRef, idColCount int32) ([][]value.Value, error) {
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	n := rg.Normalize()
	totalCols := n.End.Col - n.Start.Col + 1
	if n.End.Row <= n.Start.Row {
		return nil, fmt.Errorf("etl: unpivot range must contain a header row and at least one data row")
	}
	if idColCount < 1 {
		idColCount = 1
	}
	if idColCount >= totalCols {
		return nil, fmt.Errorf("etl: idColCount (%d) must be less than total columns (%d)", idColCount, totalCols)
	}

	headers := make([]value.Value, 0, idColCount+2)
	for c := int32(0); c < idColCount; c++ {
		h := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + c}).DisplayString())
		if h == "" {
			h = fmt.Sprintf("Key%d", c+1)
		}
		headers = append(headers, value.String(h))
	}
	headers = append(headers, value.String("Attribute"), value.String("Value"))

	attrNames := make([]string, totalCols-idColCount)
	for c := idColCount; c < totalCols; c++ {
		name := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: n.Start.Col + c}).DisplayString())
		if name == "" {
			name = coord.ColToName(n.Start.Col + c)
		}
		attrNames[c-idColCount] = name
	}

	out := make([][]value.Value, 0, int(n.End.Row-n.Start.Row)*len(attrNames)+1)
	out = append(out, headers)

	for r := n.Start.Row + 1; r <= n.End.Row; r++ {
		keys := make([]value.Value, idColCount)
		allEmpty := true
		for c := int32(0); c < idColCount; c++ {
			v := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + c})
			keys[c] = v
			if !v.IsEmpty() {
				allEmpty = false
			}
		}
		for c := idColCount; c < totalCols; c++ {
			v := sh.ValueAt(coord.CellRef{Row: r, Col: n.Start.Col + c})
			if allEmpty && v.IsEmpty() {
				continue
			}
			row := make([]value.Value, 0, idColCount+2)
			row = append(row, keys...)
			row = append(row, value.String(attrNames[c-idColCount]), v)
			out = append(out, row)
		}
	}
	return out, nil
}

// JoinSheets performs an in-memory INNER or LEFT JOIN between two sheets using header names
// in row 0 of each sheet's used range.
func JoinSheets(wb *workbook.Workbook, leftSheetID, rightSheetID, leftKeyCol, rightKeyCol, joinType string) (SQLResult, error) {
	leftSh, err := wb.SheetByID(leftSheetID)
	if err != nil {
		return SQLResult{}, err
	}
	rightSh, err := wb.SheetByID(rightSheetID)
	if err != nil {
		return SQLResult{}, err
	}
	lb, lok := leftSh.Grid.UsedBounds()
	rb, rok := rightSh.Grid.UsedBounds()
	if !lok || !rok {
		return SQLResult{}, fmt.Errorf("etl: both sheets must contain data")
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

	leftHeaders := readHeaders(leftSh, lb)
	rightHeaders := readHeaders(rightSh, rb)

	findIdx := func(headers []string, name string) int {
		want := strings.TrimSpace(name)
		for i, h := range headers {
			if strings.EqualFold(h, want) {
				return i
			}
		}
		return -1
	}

	lkIdx := findIdx(leftHeaders, leftKeyCol)
	if lkIdx < 0 {
		return SQLResult{}, fmt.Errorf("etl: left key column %q not found", leftKeyCol)
	}
	rkIdx := findIdx(rightHeaders, rightKeyCol)
	if rkIdx < 0 {
		return SQLResult{}, fmt.Errorf("etl: right key column %q not found", rightKeyCol)
	}

	// Build hash index on right sheet rows by normalized string key.
	rightIndex := make(map[string][][]value.Value)
	for r := rb.Start.Row + 1; r <= rb.End.Row; r++ {
		rowVals := make([]value.Value, len(rightHeaders))
		for c := range rightHeaders {
			rowVals[c] = rightSh.ValueAt(coord.CellRef{Row: r, Col: rb.Start.Col + int32(c)})
		}
		key := strings.ToLower(strings.TrimSpace(rowVals[rkIdx].DisplayString()))
		rightIndex[key] = append(rightIndex[key], rowVals)
	}

	// Combine headers (skip duplicate join key column on right; prefix colliding names).
	leftNameSet := make(map[string]struct{}, len(leftHeaders))
	outHeaders := make([]string, 0, len(leftHeaders)+len(rightHeaders))
	for _, h := range leftHeaders {
		leftNameSet[strings.ToLower(h)] = struct{}{}
		outHeaders = append(outHeaders, h)
	}
	rightKeepIdx := make([]int, 0, len(rightHeaders))
	for i, h := range rightHeaders {
		if i == rkIdx {
			continue
		}
		rightKeepIdx = append(rightKeepIdx, i)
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
		key := strings.ToLower(strings.TrimSpace(leftRow[lkIdx].DisplayString()))
		matches := rightIndex[key]
		if len(matches) == 0 {
			if isLeftJoin {
				combined := make([]value.Value, 0, len(outHeaders))
				combined = append(combined, leftRow...)
				for range rightKeepIdx {
					combined = append(combined, value.Empty())
				}
				outRows = append(outRows, combined)
			}
			continue
		}
		for _, m := range matches {
			combined := make([]value.Value, 0, len(outHeaders))
			combined = append(combined, leftRow...)
			for _, idx := range rightKeepIdx {
				combined = append(combined, m[idx])
			}
			outRows = append(outRows, combined)
		}
	}

	return SQLResult{Columns: outHeaders, Rows: outRows}, nil
}
