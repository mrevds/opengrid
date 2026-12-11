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

// BuildChartData reads live cell values from spec.DataRange so charts update automatically on recalc.
func BuildChartData(wb *workbook.Workbook, spec ChartSpec) (ChartData, error) {
	sh, err := wb.SheetByID(spec.SheetID)
	if err != nil {
		return ChartData{}, err
	}
	rg := spec.DataRange.Normalize()
	if rg.End.Row <= rg.Start.Row || rg.End.Col <= rg.Start.Col {
		return ChartData{}, fmt.Errorf("выделите таблицу с данными (минимум 2 строки и 2 столбца) для построения диаграммы")
	}

	numRows := int(rg.End.Row - rg.Start.Row)
	numSeries := int(rg.End.Col - rg.Start.Col)

	categories := make([]string, numRows)
	for i := 0; i < numRows; i++ {
		r := rg.Start.Row + 1 + int32(i)
		ref := coord.CellRef{Row: r, Col: rg.Start.Col}
		rec := sh.Grid.GetRecord(ref)
		val := sh.Grid.RecordToValue(rec)
		if val.Kind != value.KindEmpty {
			categories[i] = numfmt.Format(val, wb.Styles.Get(rec.StyleID).NumFmt)
		}
	}

	series := make([]ChartSeries, numSeries)
	for s := 0; s < numSeries; s++ {
		c := rg.Start.Col + 1 + int32(s)
		name := sh.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: c}).DisplayString()
		if name == "" {
			name = fmt.Sprintf("Series %d", s+1)
		}
		vals := make([]float64, numRows)
		var missing []bool
		for i := 0; i < numRows; i++ {
			r := rg.Start.Row + 1 + int32(i)
			v := sh.ValueAt(coord.CellRef{Row: r, Col: c})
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
