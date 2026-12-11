package app

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
)

func TestWave5_Home_UnderlineStylesRoundtripAndPrint(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	styles := []string{
		style.UnderlineSingle,
		style.UnderlineDouble,
		style.UnderlineSingleAccounting,
		style.UnderlineDoubleAccounting,
	}
	for i, u := range styles {
		r := int32(i)
		_, _ = a.SetCellInput(sid, r, 0, u)
		uCopy := u
		if _, err := a.ApplyStylePatch(sid, r, 0, r, 0, dto.StylePatch{UnderlineStyle: &uCopy}); err != nil {
			t.Fatalf("ApplyStylePatch %s: %v", u, err)
		}
	}

	// Print HTML contains double & accounting underline CSS.
	htmlOut, err := a.ExportPrintHTML(sid)
	if err != nil {
		t.Fatalf("ExportPrintHTML: %v", err)
	}
	for _, want := range []string{"text-decoration:underline", "text-decoration:underline double", "border-bottom:1px solid currentColor", "border-bottom:3px double currentColor"} {
		if !strings.Contains(htmlOut, want) {
			t.Errorf("print HTML missing %q", want)
		}
	}

	// Save to .xlsx and reopen: all 4 underline modes round-trip intact.
	outPath := filepath.Join(dir, "underlines.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	b := New(testEnv{dir: dir}, nil, "")
	if _, err := b.OpenFile(outPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	reSh := b.wb.ActiveSheet()
	for i, want := range styles {
		st := b.wb.Styles.Get(reSh.Grid.GetRecord(coord.CellRef{Row: int32(i), Col: 0}).StyleID)
		if !st.Font.Underline || st.Font.EffectiveUnderline() != want {
			t.Errorf("row %d underline = (%v, %q), want (true, %q)", i, st.Font.Underline, st.Font.EffectiveUnderline(), want)
		}
	}
}

func TestWave5_Home_FillSeries(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)

	numAt := func(r, c int32) float64 {
		t.Helper()
		v := sh.ValueAt(coord.CellRef{Row: r, Col: c})
		if v.Kind != value.KindNumber {
			t.Fatalf("(%d,%d) = %+v, want number", r, c, v)
		}
		return v.Num
	}

	// 1. Linear single-cell expand with StopValue: 10, 15, 20, 25, 30.
	_, _ = a.SetCellInput(sid, 0, 0, "10")
	if _, err := a.FillSeries(sid, dto.FillSeriesRequest{
		R1: 0, C1: 0, R2: 0, C2: 0,
		Direction: "cols", SeriesType: "linear", Step: 5, HasStop: true, StopValue: 30,
	}); err != nil {
		t.Fatalf("FillSeries linear stop: %v", err)
	}
	for i, w := range []float64{10, 15, 20, 25, 30} {
		if math.Abs(numAt(int32(i), 0)-w) > 1e-9 {
			t.Errorf("A%d = %v, want %v", i+1, numAt(int32(i), 0), w)
		}
	}
	if !sh.ValueAt(coord.CellRef{Row: 5, Col: 0}).IsEmpty() {
		t.Error("A6 should remain empty after StopValue=30")
	}

	// 2. Geometric growth: 2, 6, 18, 54, 162.
	_, _ = a.SetCellInput(sid, 0, 1, "2")
	if _, err := a.FillSeries(sid, dto.FillSeriesRequest{
		R1: 0, C1: 1, R2: 4, C2: 1,
		Direction: "cols", SeriesType: "growth", Step: 3,
	}); err != nil {
		t.Fatalf("FillSeries growth: %v", err)
	}
	for i, w := range []float64{2, 6, 18, 54, 162} {
		if math.Abs(numAt(int32(i), 1)-w) > 1e-9 {
			t.Errorf("B%d = %v, want %v", i+1, numAt(int32(i), 1), w)
		}
	}

	// 3. Date weekday progression: 2025-03-07 (Fri) -> 2025-03-10 (Mon), 2025-03-11 (Tue).
	_, _ = a.SetCellInput(sid, 0, 2, "2025-03-07")
	if _, err := a.FillSeries(sid, dto.FillSeriesRequest{
		R1: 0, C1: 2, R2: 2, C2: 2,
		Direction: "cols", SeriesType: "date", DateUnit: "weekday", Step: 1,
	}); err != nil {
		t.Fatalf("FillSeries weekday: %v", err)
	}
	if got := funcs.SerialToDate(numAt(1, 2)).Format("2006-01-02"); got != "2025-03-10" {
		t.Errorf("weekday[1] = %s, want 2025-03-10", got)
	}
	if got := funcs.SerialToDate(numAt(2, 2)).Format("2006-01-02"); got != "2025-03-11" {
		t.Errorf("weekday[2] = %s, want 2025-03-11", got)
	}

	// 4. Date month-end progression: 2025-01-31 -> 2025-02-28 -> 2025-03-31.
	_, _ = a.SetCellInput(sid, 0, 3, "2025-01-31")
	if _, err := a.FillSeries(sid, dto.FillSeriesRequest{
		R1: 0, C1: 3, R2: 2, C2: 3,
		Direction: "cols", SeriesType: "date", DateUnit: "month", Step: 1,
	}); err != nil {
		t.Fatalf("FillSeries month-end: %v", err)
	}
	if got := funcs.SerialToDate(numAt(1, 3)).Format("2006-01-02"); got != "2025-02-28" {
		t.Errorf("month[1] = %s, want 2025-02-28", got)
	}
	if got := funcs.SerialToDate(numAt(2, 3)).Format("2006-01-02"); got != "2025-03-31" {
		t.Errorf("month[2] = %s, want 2025-03-31", got)
	}

	// 5. Linear trend: E1=10, E5=50 -> 20, 30, 40; Undo reverts in 1 step.
	_, _ = a.SetCellInput(sid, 0, 4, "10")
	_, _ = a.SetCellInput(sid, 4, 4, "50")
	if _, err := a.FillSeries(sid, dto.FillSeriesRequest{
		R1: 0, C1: 4, R2: 4, C2: 4,
		Direction: "cols", SeriesType: "linear", Trend: true,
	}); err != nil {
		t.Fatalf("FillSeries trend: %v", err)
	}
	if math.Abs(numAt(2, 4)-30) > 1e-9 {
		t.Errorf("trend E3 = %v, want 30", numAt(2, 4))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if !sh.ValueAt(coord.CellRef{Row: 2, Col: 4}).IsEmpty() {
		t.Error("Undo should revert trend E3 back to empty")
	}
}

func TestWave5_Home_CtrlEnterMultiInputAndSelectSpecial(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	sh, _ := a.wb.SheetByID(sid)

	for r := int32(0); r < 4; r++ {
		_, _ = a.SetCellInput(sid, r, 0, string(rune('1'+r))) // A1=1, A2=2, A3=3, A4=4
	}

	// Ctrl+Enter: enter "=A1*10" anchored at B1 into non-contiguous ranges B1:B2 and B4.
	ranges := []dto.MergeDTO{
		{R1: 0, C1: 1, R2: 1, C2: 1},
		{R1: 3, C1: 1, R2: 3, C2: 1},
	}
	if _, err := a.SetMultiSelectionInput(sid, 0, 1, ranges, "=A1*10"); err != nil {
		t.Fatalf("SetMultiSelectionInput: %v", err)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 1}); got != value.Number(10) {
		t.Fatalf("B1 = %+v, want 10", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got != value.Number(20) {
		t.Fatalf("B2 = %+v, want 20", got)
	}
	if !sh.ValueAt(coord.CellRef{Row: 2, Col: 1}).IsEmpty() {
		t.Fatal("B3 should remain untouched")
	}
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 1}); got != value.Number(40) {
		t.Fatalf("B4 = %+v, want 40", got)
	}
	// Single Undo clears all three cells.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if !sh.ValueAt(coord.CellRef{Row: 0, Col: 1}).IsEmpty() || !sh.ValueAt(coord.CellRef{Row: 3, Col: 1}).IsEmpty() {
		t.Fatal("single Undo must revert all Ctrl+Enter cells")
	}

	// SelectSpecial: rowDiffs, colDiffs, visible.
	_, _ = a.SetCellInput(sid, 0, 2, "10") // C1
	_, _ = a.SetCellInput(sid, 0, 3, "10") // D1
	_, _ = a.SetCellInput(sid, 0, 4, "99") // E1 differs from C1
	_, _ = a.SetCellInput(sid, 1, 2, "10") // C2
	_, _ = a.SetCellInput(sid, 2, 2, "42") // C3 differs from C1

	rDiffs, err := a.SelectSpecial(sid, 0, 2, 0, 4, "rowDiffs")
	if err != nil || len(rDiffs) != 1 || rDiffs[0] != (dto.MergeDTO{R1: 0, C1: 4, R2: 0, C2: 4}) {
		t.Fatalf("rowDiffs = %+v (%v), want [E1]", rDiffs, err)
	}
	cDiffs, err := a.SelectSpecial(sid, 0, 2, 2, 2, "colDiffs")
	if err != nil || len(cDiffs) != 1 || cDiffs[0] != (dto.MergeDTO{R1: 2, C1: 2, R2: 2, C2: 2}) {
		t.Fatalf("colDiffs = %+v (%v), want [C3]", cDiffs, err)
	}

	// Hide row 1 and col 3 (D), then SelectSpecial("visible") on C1:E3.
	_, _ = a.SetRowsHidden(sid, 1, 1, true)
	_, _ = a.SetColsHidden(sid, 3, 3, true)
	vis, err := a.SelectSpecial(sid, 0, 2, 2, 4, "visible")
	if err != nil {
		t.Fatalf("SelectSpecial visible: %v", err)
	}
	// Expected visible single-cell runs: C1, E1, C3, E3 (4 runs).
	wantVis := []dto.MergeDTO{
		{R1: 0, C1: 2, R2: 0, C2: 2},
		{R1: 0, C1: 4, R2: 0, C2: 4},
		{R1: 2, C1: 2, R2: 2, C2: 2},
		{R1: 2, C1: 4, R2: 2, C2: 4},
	}
	if len(vis) != len(wantVis) {
		t.Fatalf("visible = %+v, want %+v", vis, wantVis)
	}
	for i := range wantVis {
		if vis[i] != wantVis[i] {
			t.Errorf("visible[%d] = %+v, want %+v", i, vis[i], wantVis[i])
		}
	}
}
