package analysis

import (
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ChartType aliases workbook.ChartType.
type ChartType = workbook.ChartType

// ChartSpec aliases workbook.ChartSpec.
type ChartSpec = workbook.ChartSpec

// Re-exported chart type constants.
const (
	ChartLine    = workbook.ChartLine
	ChartBar     = workbook.ChartBar
	ChartColumn  = workbook.ChartColumn
	ChartPie     = workbook.ChartPie
	ChartScatter = workbook.ChartScatter
)

// ChartSeries holds one evaluated numeric data series ready for SVG/Canvas rendering.
type ChartSeries struct {
	Name    string    `json:"name"`
	Values  []float64 `json:"values"`
	Missing []bool    `json:"missing,omitempty"`
}

// ChartData is the live-evaluated snapshot sent to the frontend overlay.
type ChartData struct {
	Spec       ChartSpec     `json:"spec"`
	Categories []string      `json:"categories"`
	Series     []ChartSeries `json:"series"`
}

// chartOrigin returns the first data row/column of a chart range and whether the range holds at
// least one data cell, honoring the FirstRowData / FirstColData layout flags.
func chartOrigin(spec ChartSpec) (rg coord.RangeRef, row0, col0 int32, ok bool) {
	rg = spec.DataRange.Normalize()
	row0, col0 = rg.Start.Row+1, rg.Start.Col+1
	if spec.FirstRowData {
		row0 = rg.Start.Row
	}
	if spec.FirstColData {
		col0 = rg.Start.Col
	}
	ok = row0 <= rg.End.Row && col0 <= rg.End.Col
	return
}

// ChartLayout returns the header/category layout flags Excel would pick for a selection: a text
// header row and a category column are assumed, unless the data is purely numeric (then every
// column is a series and the categories are 1..n) or a single column.
func ChartLayout(wb *workbook.Workbook, sheetID string, dr coord.RangeRef) (firstRowData, firstColData bool) {
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return false, false
	}
	rg := dr.Normalize()
	cols := rg.End.Col - rg.Start.Col + 1
	isText := func(r, c int32) bool {
		return sh.ValueAt(coord.CellRef{Row: r, Col: c}).Kind == value.KindString
	}
	headerPresent := false
	startCol := rg.Start.Col
	if cols >= 2 {
		startCol++
	}
	for c := startCol; c <= rg.End.Col; c++ {
		if isText(rg.Start.Row, c) {
			headerPresent = true
			break
		}
	}
	if headerPresent && cols >= 2 {
		return false, false // header row + category column (legacy layout)
	}
	firstRowData = !headerPresent
	if cols == 1 {
		return firstRowData, true
	}
	// Two or more columns without a text header: first column is categories only if it is text.
	textRows, rows := 0, 0
	for r := rg.Start.Row; r <= rg.End.Row; r++ {
		v := sh.ValueAt(coord.CellRef{Row: r, Col: rg.Start.Col})
		if v.Kind == value.KindEmpty {
			continue
		}
		rows++
		if v.Kind == value.KindString {
			textRows++
		}
	}
	firstColData = textRows*2 <= rows
	return firstRowData, firstColData
}

// BuildChartData reads live cell values from spec.DataRange so charts update automatically on recalc.
func BuildChartData(wb *workbook.Workbook, spec ChartSpec) (ChartData, error) {
	sh, err := wb.SheetByID(spec.SheetID)
	if err != nil {
		return ChartData{}, err
	}
	rg, row0, col0, ok := chartOrigin(spec)
	if !ok {
		return ChartData{}, fmt.Errorf("select the data to chart (numbers, optionally with a header row and a label column)")
	}
	numRows := int(rg.End.Row-row0) + 1
	numSeries := int(rg.End.Col-col0) + 1

	categories := make([]string, numRows)
	for i := 0; i < numRows; i++ {
		if spec.FirstColData {
			categories[i] = fmt.Sprintf("%d", i+1)
			continue
		}
		ref := coord.CellRef{Row: row0 + int32(i), Col: rg.Start.Col}
		rec := sh.Grid.GetRecord(ref)
		val := sh.Grid.RecordToValue(rec)
		if val.Kind != value.KindEmpty {
			categories[i] = numfmt.Format(val, wb.Styles.Get(rec.StyleID).NumFmt)
		}
	}

	series := make([]ChartSeries, numSeries)
	for s := 0; s < numSeries; s++ {
		c := col0 + int32(s)
		name := ""
		if !spec.FirstRowData {
			name = sh.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: c}).DisplayString()
		}
		if name == "" {
			name = fmt.Sprintf("Series %d", s+1)
		}
		vals := make([]float64, numRows)
		var missing []bool
		for i := 0; i < numRows; i++ {
			v := sh.ValueAt(coord.CellRef{Row: row0 + int32(i), Col: c})
			if v.Kind == value.KindNumber {
				vals[i] = v.Num
			} else {
				if missing == nil {
					missing = make([]bool, numRows)
				}
				missing[i] = true
			}
		}
		series[s] = ChartSeries{Name: name, Values: vals, Missing: missing}
	}

	return ChartData{
		Spec:       spec,
		Categories: categories,
		Series:     series,
	}, nil
}
