package query

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestSortFilterAndFind(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()

	data := [][]value.Value{
		{value.String("City"), value.String("Sales")},
		{value.String("Kazan"), value.Number(300)},
		{value.String("Moscow"), value.Number(100)},
		{value.String("Almaty"), value.Number(500)},
	}
	for r, row := range data {
		for c, v := range row {
			sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, v)
		}
	}

	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 3, Col: 1}}
	SortRange(sh, rg, []SortSpec{{Col: 1, Desc: true}}, true)

	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}); got != value.String("Almaty") {
		t.Fatalf("top sorted row = %+v, want Almaty", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 0}); got != value.String("Moscow") {
		t.Fatalf("bottom sorted row = %+v, want Moscow", got)
	}

	vis := ApplyAutoFilter(sh, rg, []ColumnFilter{{Col: 1, Criteria: value.String(">=300")}})
	if vis != 2 {
		t.Fatalf("visible rows = %d, want 2", vis)
	}
	if sh.RowHeight(3) != 0 {
		t.Error("expected filtered row 3 to have effective height 0")
	}
	ClearAutoFilter(sh)
	if sh.RowHeight(3) == 0 {
		t.Error("expected row 3 visible after ClearAutoFilter")
	}

	matches := FindInSheet(sh, FindOptions{Query: "kaz", MatchCase: false})
	if len(matches) != 1 || matches[0].Ref != (coord.CellRef{Row: 2, Col: 0}) {
		t.Fatalf("unexpected find matches: %+v", matches)
	}
}
