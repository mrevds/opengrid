package analysis

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ColumnKind is the dominant content of a column in a header+data range.
type ColumnKind string

// Supported detected column content kinds.
const (
	ColumnText   ColumnKind = "text"
	ColumnNumber ColumnKind = "number"
	ColumnDate   ColumnKind = "date"
	ColumnEmpty  ColumnKind = "empty"
)

// ColumnProfile summarises one column of a header+data range for recommendations.
type ColumnProfile struct {
	Offset   int32 // column offset from the range start
	Header   string
	Kind     ColumnKind
	Distinct int // distinct non-blank display values, capped at profileDistinctCap
	Negative bool
	AvgLen   float64
}

const (
	profileRowCap      = 20_000
	profileDistinctCap = 2_000
)

// ProfileRange classifies every column of rg (first row = headers) on sh.
func ProfileRange(wb *workbook.Workbook, sh *workbook.Sheet, rg coord.RangeRef) []ColumnProfile {
	n := rg.Normalize()
	lastRow := min(n.End.Row, n.Start.Row+profileRowCap)
	out := make([]ColumnProfile, 0, n.End.Col-n.Start.Col+1)
	for c := n.Start.Col; c <= n.End.Col; c++ {
		p := ColumnProfile{
			Offset: c - n.Start.Col,
			Header: strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: n.Start.Row, Col: c}).DisplayString()),
		}
		if p.Header == "" {
			p.Header = coord.ColToName(c)
		}
		var nums, texts, dates, lenSum int
		seen := make(map[string]struct{})
		for r := n.Start.Row + 1; r <= lastRow; r++ {
			ref := coord.CellRef{Row: r, Col: c}
			v := sh.ValueAt(ref)
			if v.IsEmpty() {
				continue
			}
			ds := v.DisplayString()
			if len(seen) < profileDistinctCap {
				seen[ds] = struct{}{}
			}
			lenSum += utf8.RuneCountInString(ds)
			switch v.Kind {
			case value.KindNumber:
				if wb != nil && numfmt.IsDateFormat(wb.Styles.Get(sh.Grid.GetRecord(ref).StyleID).NumFmt) {
					dates++
				} else {
					nums++
					if v.Num < 0 {
						p.Negative = true
					}
				}
			case value.KindString:
				if _, ok := DateOf(v); ok {
					dates++
				} else {
					texts++
				}
			default:
				texts++
			}
		}
		total := nums + texts + dates
		p.Distinct = len(seen)
		if total > 0 {
			p.AvgLen = float64(lenSum) / float64(total)
		}
		switch {
		case total == 0:
			p.Kind = ColumnEmpty
		case dates*10 >= total*8:
			p.Kind = ColumnDate
		case nums*10 >= total*8:
			p.Kind = ColumnNumber
		default:
			p.Kind = ColumnText
		}
		out = append(out, p)
	}
	return out
}

// IsDateCell reports whether ref holds a number displayed with a date/time format.
func IsDateCell(wb *workbook.Workbook, sh *workbook.Sheet, ref coord.CellRef) bool {
	rec := sh.Grid.GetRecord(ref)
	return rec.Kind == value.KindNumber && wb != nil && numfmt.IsDateFormat(wb.Styles.Get(rec.StyleID).NumFmt)
}

// ChartSuggestion is one entry of "Рекомендуемые диаграммы".
type ChartSuggestion struct {
	Type   workbook.ChartType `json:"type"`
	Title  string             `json:"title"`
	Reason string             `json:"reason"`
}

// RecommendCharts ranks chart types for rg, whose first column holds categories and the rest series.
func RecommendCharts(wb *workbook.Workbook, sh *workbook.Sheet, rg coord.RangeRef) ([]ChartSuggestion, error) {
	n := rg.Normalize()
	if n.End.Row <= n.Start.Row || n.End.Col <= n.Start.Col {
		return nil, fmt.Errorf("выделите таблицу: подписи в первом столбце, числа в остальных (минимум 2×2)")
	}
	prof := ProfileRange(wb, sh, n)
	cat := prof[0]
	series := prof[1:]
	numeric := 0
	negative := false
	for _, s := range series {
		if s.Kind == ColumnNumber {
			numeric++
		}
		negative = negative || s.Negative
	}
	if numeric == 0 {
		return nil, fmt.Errorf("в столбцах справа от подписей нет чисел — диаграмму строить не из чего")
	}
	rows := int(n.End.Row - n.Start.Row)
	var names []string
	for _, s := range series {
		if s.Kind == ColumnNumber {
			names = append(names, s.Header)
		}
	}
	name := strings.Join(names, ", ")
	if utf8.RuneCountInString(name) > 40 {
		name = string([]rune(name)[:39]) + "…"
	}

	var out []ChartSuggestion
	seen := map[workbook.ChartType]bool{}
	add := func(t workbook.ChartType, title, reason string) {
		if seen[t] || len(out) >= 5 {
			return
		}
		seen[t] = true
		out = append(out, ChartSuggestion{Type: t, Title: title, Reason: reason})
	}

	switch {
	case cat.Kind == ColumnNumber && len(series) == 1:
		add(workbook.ChartScatter, "Точечная: "+name, "Оба столбца числовые — видно, как одно число зависит от другого")
	case cat.Kind == ColumnDate:
		add(workbook.ChartLine, "Динамика: "+name, "Подписи — даты: линия лучше всего показывает тренд во времени")
		if !negative {
			add(workbook.ChartArea, "С областями: "+name, "Тренд во времени с акцентом на объём")
		}
	case len(series) == 1 && !negative && rows >= 2 && rows <= 8:
		add(workbook.ChartPie, "Доли: "+name, "Одна серия и немного категорий — видно долю каждой в целом")
		add(workbook.ChartDoughnut, "Кольцевая: "+name, "Те же доли, но компактнее и с местом для итога в центре")
	}
	if cat.AvgLen > 12 || rows > 12 {
		add(workbook.ChartBar, "Линейчатая: "+name, "Длинные подписи или много категорий — горизонтальные полосы читаются легче")
	}
	if len(series) >= 2 {
		add(workbook.ChartColumn, "Сравнение по сериям", "Несколько серий — столбцы рядом удобно сравнивать")
		if !negative {
			add(workbook.ChartColumnStacked, "С накоплением", "Показывает итог по категории и вклад каждой серии")
		}
		add(workbook.ChartLine, "Динамика серий", "Сравнение трендов нескольких серий")
	}
	add(workbook.ChartColumn, "Гистограмма: "+name, "Универсальный вариант для сравнения категорий")
	add(workbook.ChartBar, "Линейчатая: "+name, "Сравнение категорий горизонтальными полосами")
	add(workbook.ChartLine, "График: "+name, "Изменение значений по порядку категорий")
	return out, nil
}

// PivotSuggestion is one entry of "Рекомендуемые сводные таблицы".
type PivotSuggestion struct {
	Title    string `json:"title"`
	Reason   string `json:"reason"`
	RowField int32  `json:"rowFieldCol"`
	ColField int32  `json:"colFieldCol"`
	Value    int32  `json:"valueFieldCol"`
	Agg      string `json:"agg"`
	DateGrp  string `json:"dateGroup"`
}

// RecommendPivots proposes ready-made pivot layouts for a header+data range: totals of each
// numeric column by each low-cardinality text or date column.
func RecommendPivots(wb *workbook.Workbook, sh *workbook.Sheet, rg coord.RangeRef) ([]PivotSuggestion, error) {
	n := rg.Normalize()
	if n.End.Row <= n.Start.Row {
		return nil, fmt.Errorf("выделите таблицу с заголовком и данными (минимум 2 строки)")
	}
	prof := ProfileRange(wb, sh, n)
	rows := int(n.End.Row - n.Start.Row)
	var dims, measures []ColumnProfile
	for _, p := range prof {
		switch p.Kind {
		case ColumnNumber:
			measures = append(measures, p)
		case ColumnDate:
			dims = append(dims, p)
		case ColumnText:
			// A grouping column repeats its values; a column of unique texts (names, comments) does not.
			if p.Distinct >= 2 && (p.Distinct <= 200 && p.Distinct*10 <= rows*9 || rows <= 3) {
				dims = append(dims, p)
			}
		}
	}
	if len(dims) == 0 {
		return nil, fmt.Errorf("нет столбца для группировки: нужны повторяющиеся тексты (категории, контрагенты) или даты")
	}

	var out []PivotSuggestion
	add := func(s PivotSuggestion) {
		if len(out) < 6 {
			out = append(out, s)
		}
	}
	dimTitle := func(d ColumnProfile) (string, string) {
		if d.Kind == ColumnDate {
			return "по месяцам (" + d.Header + ")", "month"
		}
		return "по «" + d.Header + "»", ""
	}
	for _, m := range measures[:min(2, len(measures))] {
		for _, d := range dims[:min(3, len(dims))] {
			t, grp := dimTitle(d)
			add(PivotSuggestion{
				Title:    "Сумма «" + m.Header + "» " + t,
				Reason:   "Итоги по каждой группе и общий итог",
				RowField: d.Offset, ColField: -1, Value: m.Offset, Agg: "SUM", DateGrp: grp,
			})
		}
	}
	if len(measures) > 0 && len(dims) >= 2 {
		var across *ColumnProfile
		for i := range dims[1:] {
			if d := dims[1+i]; d.Kind == ColumnText && d.Distinct <= 12 {
				across = &d
				break
			}
		}
		if across != nil {
			t, grp := dimTitle(dims[0])
			add(PivotSuggestion{
				Title:    "«" + measures[0].Header + "» " + t + " × «" + across.Header + "»",
				Reason:   "Перекрёстная таблица: строки и столбцы",
				RowField: dims[0].Offset, ColField: across.Offset, Value: measures[0].Offset, Agg: "SUM", DateGrp: grp,
			})
		}
	}
	for _, d := range dims[:min(2, len(dims))] {
		t, grp := dimTitle(d)
		add(PivotSuggestion{
			Title:    "Количество строк " + t,
			Reason:   "Сколько записей в каждой группе",
			RowField: d.Offset, ColField: -1, Value: d.Offset, Agg: "COUNT", DateGrp: grp,
		})
	}
	return out, nil
}
