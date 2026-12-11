package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func put(sh *workbook.Sheet, r, c int32, v any) {
	ref := coord.CellRef{Row: r, Col: c}
	switch x := v.(type) {
	case string:
		sh.Grid.SetValue(ref, value.String(x))
	case float64:
		sh.Grid.SetValue(ref, value.Number(x))
	}
}

// A synthetic trial balance laid out the way 1C prints it.
func trialBalance(t *testing.T) *workbook.Sheet {
	t.Helper()
	sh := workbook.NewSheet("s1", "Отчёт")
	put(sh, 0, 0, "ООО «Альфа»")
	put(sh, 1, 0, "Оборотно-сальдовая ведомость за март 2026 г.")
	_ = sh.AddMerge(coord.RangeRef{Start: coord.CellRef{Row: 1, Col: 0}, End: coord.CellRef{Row: 1, Col: 5}})
	// Two-level header: "Счет" merged down, group captions merged across.
	put(sh, 3, 0, "Счет")
	put(sh, 3, 1, "Контрагент")
	put(sh, 3, 2, "Сальдо на начало периода")
	put(sh, 3, 4, "Обороты за период")
	for _, m := range []coord.RangeRef{
		{Start: coord.CellRef{Row: 3, Col: 0}, End: coord.CellRef{Row: 4, Col: 0}},
		{Start: coord.CellRef{Row: 3, Col: 1}, End: coord.CellRef{Row: 4, Col: 1}},
		{Start: coord.CellRef{Row: 3, Col: 2}, End: coord.CellRef{Row: 3, Col: 3}},
		{Start: coord.CellRef{Row: 3, Col: 4}, End: coord.CellRef{Row: 3, Col: 5}},
	} {
		if err := sh.AddMerge(m); err != nil {
			t.Fatal(err)
		}
	}
	put(sh, 4, 2, "Дебет")
	put(sh, 4, 3, "Кредит")
	put(sh, 4, 4, "Дебет")
	put(sh, 4, 5, "Кредит")
	for c := range int32(7) {
		put(sh, 5, c, float64(c+1)) // column numbers, column 7 is a spacer
	}
	put(sh, 6, 0, "60.01")
	put(sh, 6, 1, "Бета")
	put(sh, 6, 2, "1 234,56")
	put(sh, 6, 4, "500,00")
	put(sh, 7, 0, "62.01")
	put(sh, 7, 1, "Гамма")
	put(sh, 7, 3, "(200,00)")
	put(sh, 7, 5, "1 000")
	put(sh, 8, 1, "01.03.2026")
	put(sh, 10, 0, "Итого")
	put(sh, 10, 2, "1 234,56")
	return sh
}

func TestNormalize1CReport(t *testing.T) {
	sh := trialBalance(t)
	tb, err := Normalize1CReport(sh, Report1COptions{DropTotals: true, DropEmptyCols: true, ConvertText: true})
	if err != nil {
		t.Fatal(err)
	}
	if tb.HeaderRow != 3 || tb.HeaderLines != 2 || tb.Title != "ООО «Альфа»" || tb.TotalsDropped != 1 {
		t.Fatalf("header %d lines %d title %q totals %d", tb.HeaderRow, tb.HeaderLines, tb.Title, tb.TotalsDropped)
	}
	wantHdr := []string{"Счет", "Контрагент", "Сальдо на начало периода / Дебет", "Сальдо на начало периода / Кредит", "Обороты за период / Дебет", "Обороты за период / Кредит"}
	if len(tb.Rows[0]) != len(wantHdr) {
		t.Fatalf("header %v", tb.Rows[0])
	}
	for i, h := range wantHdr {
		if tb.Rows[0][i].Str != h {
			t.Fatalf("col %d = %q, want %q", i, tb.Rows[0][i].Str, h)
		}
	}
	if len(tb.Rows) != 4 { // header + 3 data rows (column numbers and blank rows skipped)
		t.Fatalf("rows %d", len(tb.Rows))
	}
	r1, r2 := tb.Rows[1], tb.Rows[2]
	if r1[0].Kind != value.KindString || r1[0].Str != "60.01" {
		t.Fatalf("account code must stay text: %+v", r1[0])
	}
	if r1[2].Num != 1234.56 || r2[3].Num != -200 || r2[5].Num != 1000 {
		t.Fatalf("amounts %v %v %v", r1[2], r2[3], r2[5])
	}
	if tb.Rows[3][1].Kind != value.KindNumber || tb.NumFmts[2] != "#,##0.00" || tb.NumFmts[0] != "@" {
		t.Fatalf("date %+v fmts %v", tb.Rows[3][1], tb.NumFmts)
	}

	kept, err := Normalize1CReport(sh, Report1COptions{})
	if err != nil {
		t.Fatal(err)
	}
	if kept.TotalsDropped != 0 || len(kept.Rows) != 5 || len(kept.Rows[0]) != 7 || kept.Rows[1][2].Kind != value.KindString {
		t.Fatalf("no-op options: rows %d cols %d", len(kept.Rows), len(kept.Rows[0]))
	}
}

func TestParseRuAmount(t *testing.T) {
	ok := map[string]float64{"1 234,56": 1234.56, "-500,00": -500, "(1 000,5)": -1000.5, "12 345 руб.": 12345, "7": 7}
	for s, want := range ok {
		if got, good := parseRuAmount(s); !good || got != want {
			t.Errorf("%q = %v %v, want %v", s, got, good, want)
		}
	}
	for _, s := range []string{"60.01", "0012", "7701234567", "1,2,3", "Альфа", ""} {
		if _, good := parseRuAmount(s); good {
			t.Errorf("%q must not be an amount", s)
		}
	}
	if !isTotalsRow([]value.Value{value.String("Итого:"), value.Number(1)}) || isTotalsRow([]value.Value{value.String("Итоговая ведомость")}) {
		t.Fatal("totals detection")
	}
}
