package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
)

func TestAutoFillSeriesWave12(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cell := func(r, c int32) string {
		sh, _ := a.wb.SheetByID(sid)
		return sh.RawInputAt(coord.CellRef{Row: r, Col: c})
	}
	disp := func(r, c int32) string {
		resp, _ := a.GetViewport(dto.ViewportRequest{SheetID: sid, StartRow: r, EndRow: r, StartCol: c, EndCol: c})
		for _, cellDTO := range resp.Cells {
			if cellDTO.Row == r && cellDTO.Col == c {
				return cellDTO.Display
			}
		}
		return ""
	}

	// 1. Month names (full & short) preserving case.
	_, _ = a.SetCellInput(sid, 0, 0, "JANUARY")
	_, _ = a.SetCellInput(sid, 0, 1, "jan")
	_, _ = a.SetCellInput(sid, 0, 2, "Mon")
	_, _ = a.AutoFill(sid, 0, 0, 0, 0, 0, 0, 2, 0)
	_, _ = a.AutoFill(sid, 0, 1, 0, 1, 0, 1, 2, 1)
	_, _ = a.AutoFill(sid, 0, 2, 0, 2, 0, 2, 2, 2)
	if got := cell(1, 0); got != "FEBRUARY" {
		t.Fatalf("col A row 2 = %q, want FEBRUARY", got)
	}
	if got := cell(2, 1); got != "mar" {
		t.Fatalf("col B row 3 = %q, want mar", got)
	}
	if got := cell(2, 2); got != "Wed" {
		t.Fatalf("col C row 3 = %q, want Wed", got)
	}

	// 2. Quarters: Q1, Qtr 1, Quarter 1, Q4 2026 -> Q1 2027.
	_, _ = a.SetCellInput(sid, 0, 3, "Qtr 3")
	_, _ = a.AutoFill(sid, 0, 3, 0, 3, 0, 3, 2, 3)
	if cell(1, 3) != "Qtr 4" || cell(2, 3) != "Qtr 1" {
		t.Fatalf("Qtr fill = [%q, %q]", cell(1, 3), cell(2, 3))
	}

	_, _ = a.SetCellInput(sid, 0, 4, "Quarter 4 2026")
	_, _ = a.AutoFill(sid, 0, 4, 0, 4, 0, 4, 1, 4)
	if got := cell(1, 4); got != "Quarter 1 2027" {
		t.Fatalf("Quarter year rollover = %q, want Quarter 1 2027", got)
	}

	// 3. Item N -> Item N+1 and multi-cell step (Item 1, Item 3 -> Item 5).
	_, _ = a.SetCellInput(sid, 0, 5, "Item 1")
	_, _ = a.SetCellInput(sid, 1, 5, "Item 3")
	_, _ = a.AutoFill(sid, 0, 5, 1, 5, 0, 5, 2, 5)
	if got := cell(2, 5); got != "Item 5" {
		t.Fatalf("Item step = %q, want Item 5", got)
	}

	// Horizontal drag: "INV-009" -> "INV-010"
	_, _ = a.SetCellInput(sid, 5, 0, "INV-009")
	_, _ = a.AutoFill(sid, 5, 0, 5, 0, 5, 0, 5, 2)
	if cell(5, 1) != "INV-010" || cell(5, 2) != "INV-011" {
		t.Fatalf("horizontal INV = [%q, %q]", cell(5, 1), cell(5, 2))
	}

	// 4. Working-day date step: Thu 2026-12-10, Fri 2026-12-11 -> Mon 2026-12-14 (skips Sat/Sun!).
	_, _ = a.SetCellInput(sid, 10, 0, "2026-12-10")
	_, _ = a.SetCellInput(sid, 11, 0, "2026-12-11")
	_, _ = a.AutoFill(sid, 10, 0, 11, 0, 10, 0, 13, 0)
	if d := disp(12, 0); d != "2026-12-14" {
		t.Fatalf("next workday after Fri 2026-12-11 = %q, want 2026-12-14", d)
	}
	if d := disp(13, 0); d != "2026-12-15" {
		t.Fatalf("second workday = %q, want 2026-12-15", d)
	}
}
