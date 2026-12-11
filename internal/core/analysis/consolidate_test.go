package analysis

import (
	"testing"

	"opengrid/internal/core/value"
)

func ccGrid(rows ...[]any) [][]AdvFilterCell {
	out := make([][]AdvFilterCell, len(rows))
	for i, row := range rows {
		for _, v := range row {
			switch x := v.(type) {
			case nil:
				out[i] = append(out[i], AdvFilterCell{Value: value.Empty()})
			case string:
				out[i] = append(out[i], AdvFilterCell{Value: value.String(x), Text: x})
			case float64:
				out[i] = append(out[i], AdvFilterCell{Value: value.Number(x), Text: value.Number(x).DisplayString()})
			case int:
				out[i] = append(out[i], AdvFilterCell{Value: value.Number(float64(x)), Text: value.Number(float64(x)).DisplayString()})
			}
		}
	}
	return out
}

// Expected values are computed by hand from the fixture.
func TestConsolidateByLabels(t *testing.T) {
	north := ccGrid(
		[]any{nil, "Янв", "Фев"},
		[]any{"Альфа", 10, 20},
		[]any{"Бета", 5, nil},
	)
	south := ccGrid(
		[]any{nil, "Фев", "Мар"}, // different column order and a new month
		[]any{"бета", 7, 1},      // label case differs
		[]any{"Гамма", 3, "н/д"}, // text is ignored
	)
	res, err := Consolidate([][][]AdvFilterCell{north, south}, ConsolidateOptions{Func: "SUM", TopRow: true, LeftCol: true})
	if err != nil {
		t.Fatal(err)
	}
	wantRows := []string{"Альфа", "Бета", "Гамма"}
	wantCols := []string{"Янв", "Фев", "Мар"}
	for i := range wantRows {
		if res.RowLabels[i] != wantRows[i] {
			t.Fatalf("row labels %v", res.RowLabels)
		}
	}
	for i := range wantCols {
		if res.ColLabels[i] != wantCols[i] {
			t.Fatalf("col labels %v", res.ColLabels)
		}
	}
	want := [][]any{
		{10.0, 20.0, nil},
		{5.0, 7.0, 1.0},
		{nil, 3.0, nil},
	}
	for r := range want {
		for c := range want[r] {
			got := res.Values[r][c]
			if want[r][c] == nil {
				if got.Kind != value.KindEmpty {
					t.Errorf("[%d][%d] = %+v, want empty", r, c, got)
				}
			} else if got.Kind != value.KindNumber || got.Num != want[r][c].(float64) {
				t.Errorf("[%d][%d] = %+v, want %v", r, c, got, want[r][c])
			}
		}
	}
	// Бета/Фев comes from south row 1, col 1 only (north's cell is empty).
	if c := res.Contrib[1][1]; len(c) != 1 || c[0] != (ConsolidateRef{Source: 1, Row: 1, Col: 1}) {
		t.Fatalf("contrib %v", c)
	}
}

func TestConsolidateByPositionFunctions(t *testing.T) {
	a := ccGrid([]any{1, 8}, []any{4, nil})
	b := ccGrid([]any{3, 2, 6})
	cases := map[string][]float64{ // first row: col0, col1, col2
		"SUM":     {4, 10, 6},
		"AVERAGE": {2, 5, 6},
		"COUNT":   {2, 2, 1},
		"MAX":     {3, 8, 6},
		"MIN":     {1, 2, 6},
	}
	for fn, want := range cases {
		res, err := Consolidate([][][]AdvFilterCell{a, b}, ConsolidateOptions{Func: fn})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Values) != 2 || len(res.Values[0]) != 3 {
			t.Fatalf("%s: size %dx%d", fn, len(res.Values), len(res.Values[0]))
		}
		for c, w := range want {
			if res.Values[0][c].Num != w {
				t.Errorf("%s col %d = %v, want %v", fn, c, res.Values[0][c].Num, w)
			}
		}
		if res.Values[1][0].Num != 4 && fn != "COUNT" {
			t.Errorf("%s second row = %v", fn, res.Values[1][0])
		}
	}
	if _, err := Consolidate([][][]AdvFilterCell{a}, ConsolidateOptions{Func: "MEDIAN"}); err == nil {
		t.Fatal("expected error for unsupported function")
	}
}
