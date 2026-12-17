package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Semantics follow Excel's "Filter by using advanced criteria" help article: conditions in one row
// are AND-ed, rows are OR-ed, plain text means "begins with", "=" / "<>" alone test for blanks.
func TestAdvancedFilterCriteria(t *testing.T) {
	headers := []string{"Тип", "Продавец", "Сумма"}
	row := func(typ, seller string, sum float64) []AdvFilterCell {
		cell := func(s string) AdvFilterCell {
			if s == "" {
				return AdvFilterCell{Value: value.Empty()}
			}
			return AdvFilterCell{Value: value.String(s), Text: s}
		}
		return []AdvFilterCell{cell(typ), cell(seller), {Value: value.Number(sum), Text: value.Number(sum).DisplayString()}}
	}
	list := [][]AdvFilterCell{
		row("Напитки", "Альфа", 5122),  // 0
		row("Мясо", "Бета", 450),       // 1
		row("Овощи", "Альфавит", 6328), // 2
		row("Напитки", "Гамма", 6544),  // 3
		row("Овощи", "", 1500),         // 4
	}
	cases := []struct {
		name  string
		crit  []string
		rows  [][]string
		match []int
	}{
		{"and in one row", []string{"Тип", "Сумма"}, [][]string{{"Напитки", ">6000"}}, []int{3}},
		{"or across rows", []string{"Тип"}, [][]string{{"Мясо"}, {"Овощи"}}, []int{1, 2, 4}},
		{"begins with", []string{"Продавец"}, [][]string{{"Альфа"}}, []int{0, 2}},
		{"exact with equals", []string{"Продавец"}, [][]string{{"=Альфа"}}, []int{0}},
		{"wildcard", []string{"Продавец"}, [][]string{{"=*ма"}}, []int{3}},
		{"blank", []string{"Продавец"}, [][]string{{"="}}, []int{4}},
		{"non blank and range", []string{"Продавец", "Сумма", "Сумма"}, [][]string{{"<>", ">=1000", "<6000"}}, []int{0}},
		{"number equals", []string{"Сумма"}, [][]string{{"1500"}}, []int{4}},
		{"not equal text", []string{"тип"}, [][]string{{"<>напитки"}}, []int{1, 2, 4}},
		{"empty criteria row matches all", []string{"Тип"}, [][]string{{""}}, []int{0, 1, 2, 3, 4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := CompileAdvancedFilter(headers, tc.crit, tc.rows)
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			for i, r := range list {
				if f.Match(r) {
					got = append(got, i)
				}
			}
			if len(got) != len(tc.match) {
				t.Fatalf("got %v, want %v", got, tc.match)
			}
			for i := range got {
				if got[i] != tc.match[i] {
					t.Fatalf("got %v, want %v", got, tc.match)
				}
			}
		})
	}
}

func TestAdvancedFilterUnknownHeader(t *testing.T) {
	if _, err := CompileAdvancedFilter([]string{"Тип"}, []string{"Регион"}, [][]string{{"Север"}}); err == nil {
		t.Fatal("expected error for unknown header")
	}
}

func TestAdvFilterComputedCriteria(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Product"))
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("Amount"))

	rows := []struct {
		prod string
		amt  float64
	}{
		{"Alpha", 100},
		{"Apple", 300},
		{"Beta", 200},
		{"Apricot", 400},
	}
	list := make([][]AdvFilterCell, len(rows))
	for i, r := range rows {
		sh.Grid.SetValue(coord.CellRef{Row: int32(i + 1), Col: 0}, value.String(r.prod))
		sh.Grid.SetValue(coord.CellRef{Row: int32(i + 1), Col: 1}, value.Number(r.amt))
		list[i] = []AdvFilterCell{
			{Value: value.String(r.prod), Text: r.prod},
			{Value: value.Number(r.amt), Text: value.Number(r.amt).DisplayString()},
		}
	}
	headers := []string{"Product", "Amount"}

	t.Run("blank header computed formula", func(t *testing.T) {
		f, err := CompileAdvancedFilterWithFormulas(headers, []string{""}, [][]string{{"=B2>AVERAGE($B$2:$B$5)"}})
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for i, row := range list {
			if f.MatchWithRow(wb, sh.ID, 1, i, row) {
				got = append(got, i)
			}
		}
		if len(got) != 2 || got[0] != 1 || got[1] != 3 {
			t.Fatalf("got %v, want [1 3]", got)
		}
	})

	t.Run("non-matching header computed formula with AND", func(t *testing.T) {
		f, err := CompileAdvancedFilterWithFormulas(
			headers,
			[]string{"Product", "Check"},
			[][]string{{"A", "=B2>=300"}},
		)
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for i, row := range list {
			if f.MatchWithRow(wb, sh.ID, 1, i, row) {
				got = append(got, i)
			}
		}
		if len(got) != 2 || got[0] != 1 || got[1] != 3 {
			t.Fatalf("got %v, want [1 3]", got)
		}
	})

	t.Run("numeric truthiness", func(t *testing.T) {
		f, err := CompileAdvancedFilterWithFormulas(headers, []string{"Flag"}, [][]string{{"=B2-100"}})
		if err != nil {
			t.Fatal(err)
		}
		if f.MatchWithRow(wb, sh.ID, 1, 0, list[0]) {
			t.Fatal("row 0 evaluates to 0, should not match")
		}
		if !f.MatchWithRow(wb, sh.ID, 1, 1, list[1]) {
			t.Fatal("row 1 evaluates to 200, should match")
		}
	})

	t.Run("errors on non-formula unknown or blank headers", func(t *testing.T) {
		if _, err := CompileAdvancedFilterWithFormulas(headers, []string{"Unknown"}, [][]string{{"Alpha"}}); err == nil {
			t.Fatal("expected error for unknown header with non-formula cell")
		}
		if _, err := CompileAdvancedFilterWithFormulas(headers, []string{"Unknown"}, [][]string{{""}}); err == nil {
			t.Fatal("expected error for unknown header with empty cell")
		}
		if _, err := CompileAdvancedFilterWithFormulas(headers, []string{""}, [][]string{{"Alpha"}}); err == nil {
			t.Fatal("expected error for blank header with non-formula cell")
		}
		if _, err := CompileAdvancedFilterWithFormulas(headers, []string{""}, [][]string{{"=SUM("}}); err == nil {
			t.Fatal("expected error for invalid formula syntax")
		}
	})
}
