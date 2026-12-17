package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestR1C1ModeStoresA1AndDisplaysR1C1(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	s := a.GetSettings()
	s.R1C1 = true
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	sid := a.GetWorkbookMeta().ActiveSheetID

	_, _ = a.SetCellInput(sid, 0, 0, "10")
	_, _ = a.SetCellInput(sid, 1, 0, "25")
	if _, err := a.SetCellInput(sid, 2, 0, "=SUM(R[-2]C:R[-1]C)"); err != nil {
		t.Fatalf("SetCellInput R1C1: %v", err)
	}

	sh, _ := a.wb.SheetByID(sid)
	stored := sh.RawInputAt(coord.CellRef{Row: 2, Col: 0})
	if stored != "=SUM(A1:A2)" {
		t.Fatalf("internal stored formula = %q, want =SUM(A1:A2)", stored)
	}
	if v := sh.ValueAt(coord.CellRef{Row: 2, Col: 0}); v != value.Number(35) {
		t.Fatalf("computed value = %+v, want 35", v)
	}

	vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: 0, EndRow: 3, StartCol: 0, EndCol: 1})
	if err != nil {
		t.Fatalf("GetViewport: %v", err)
	}
	var gotRaw string
	for _, c := range vp.Cells {
		if c.Row == 2 && c.Col == 0 {
			gotRaw = c.Raw
		}
	}
	if gotRaw != "=SUM(R[-2]C:R[-1]C)" {
		t.Fatalf("viewport Raw = %q, want =SUM(R[-2]C:R[-1]C)", gotRaw)
	}
	cellRaw, err := a.GetCellRaw(sid, 2, 0)
	if err != nil {
		t.Fatalf("GetCellRaw: %v", err)
	}
	if cellRaw != "=SUM(R[-2]C:R[-1]C)" {
		t.Fatalf("GetCellRaw = %q, want =SUM(R[-2]C:R[-1]C)", cellRaw)
	}
}
