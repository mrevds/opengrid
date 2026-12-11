package analysis

import (
	"testing"

	"opengrid/internal/core/value"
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
