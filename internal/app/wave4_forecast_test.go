package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

// Expected linear & seasonal values are computed directly from the synthetic formulas:
//  1. Linear: y(t) = 10 + 5*t for t=1..12 -> y(13)=75, y(14)=80, y(15)=85; exact fit -> RMSE=0, confInt=0.
//  2. Seasonal (m=4): y(t) = 100 + 2*t + S[(t-1)%4], S = [-20, +30, -10, 0] for t=1..16
//     -> t=17: 134-20=114, t=18: 136+30=166, t=19: 138-10=128, t=20: 140+0=140.
func TestWave4_ForecastSheet_LinearSeasonalUndoAndRecalc(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Put linear series with header in A1:B13.
	_, _ = a.SetCellInput(sid, 0, 0, "Period")
	_, _ = a.SetCellInput(sid, 0, 1, "Sales")
	for i := 1; i <= 12; i++ {
		_, _ = a.SetCellInput(sid, int32(i), 0, fmt.Sprintf("%d", i))
		_, _ = a.SetCellInput(sid, int32(i), 1, fmt.Sprintf("%d", 10+5*i))
	}

	req := dto.ForecastRequest{
		TimelineRange:   "A1:A13",
		ValuesRange:     "B1:B13",
		Horizon:         3,
		IncludeConfInt:  true,
		ConfidenceLevel: 0.95,
		Seasonality:     1,
		DataCompletion:  1,
		Aggregation:     1,
		ChartType:       "line",
		IncludeStats:    true,
	}

	// Preview must not mutate workbook and must return chart with gaps.
	prev, err := a.PreviewForecastSheet(sid, req)
	if err != nil {
		t.Fatalf("PreviewForecastSheet: %v", err)
	}
	if len(a.wb.Sheets) != 1 {
		t.Fatalf("preview modified sheet count: %d", len(a.wb.Sheets))
	}
	if prev.HistoryCount != 12 || prev.Seasonality != 0 || prev.EndLabel != "15" {
		t.Fatalf("unexpected preview meta: %+v", prev)
	}
	if len(prev.Chart.Series) != 4 || len(prev.Chart.Categories) != 15 {
		t.Fatalf("unexpected preview chart shape: series=%d cats=%d", len(prev.Chart.Series), len(prev.Chart.Categories))
	}
	if !prev.Chart.Series[0].Missing[14] || !prev.Chart.Series[1].Missing[0] || prev.Chart.Series[1].Missing[11] {
		t.Fatalf("unexpected gap flags: hist[14]=%v fc[0]=%v fc[11]=%v",
			prev.Chart.Series[0].Missing[14], prev.Chart.Series[1].Missing[0], prev.Chart.Series[1].Missing[11])
	}

	// Create forecast sheet.
	resp, err := a.CreateForecastSheet(sid, req)
	if err != nil {
		t.Fatalf("CreateForecastSheet: %v", err)
	}
	fcID := resp.Meta.ActiveSheetID
	if fcID == sid {
		t.Fatal("forecast must be created on a new sheet")
	}
	fcSh, err := a.wb.SheetByID(fcID)
	if err != nil {
		t.Fatal(err)
	}
	if fcSh.Name != "Forecast" {
		t.Fatalf("sheet name = %q, want Forecast", fcSh.Name)
	}

	numAt := func(r, c int32) float64 {
		t.Helper()
		v := fcSh.ValueAt(coord.CellRef{Row: r, Col: c})
		if v.Kind != value.KindNumber {
			t.Fatalf("cell (%d,%d) = %+v, want number (raw=%q)", r, c, v, fcSh.RawInputAt(coord.CellRef{Row: r, Col: c}))
		}
		return v.Num
	}
	near := func(name string, got, want, tol float64) {
		t.Helper()
		if math.Abs(got-want) > tol {
			t.Errorf("%s = %.6f, want %.6f (tol %.6f)", name, got, want, tol)
		}
	}

	// Bridge row (row index 12 = Excel row 13) connects to last historical value 70.
	near("bridge forecast", numAt(12, 2), 70, 1e-6)
	near("bridge lower", numAt(12, 3), 70, 1e-6)
	near("bridge upper", numAt(12, 4), 70, 1e-6)

	// Forecast horizon rows (row indices 13, 14, 15 = t=13, 14, 15).
	near("forecast t=13", numAt(13, 2), 75, 1e-5)
	near("forecast t=14", numAt(14, 2), 80, 1e-5)
	near("forecast t=15", numAt(15, 2), 85, 1e-5)
	near("lower t=13", numAt(13, 3), 75, 1e-5)
	near("upper t=13", numAt(13, 4), 75, 1e-5)

	// Stats block at cols 6..7 (G:H): row 7 = RMSE, row 8 = Seasonality.
	near("RMSE linear", numAt(7, 7), 0, 1e-6)
	near("Seasonality linear", numAt(8, 7), 0, 1e-6)

	// Live embedded chart exists and evaluates.
	charts := a.GetCharts(fcID)
	if len(charts) != 1 || charts[0].Spec.Type != "line" || len(charts[0].Series) != 4 {
		t.Fatalf("unexpected charts: %+v", charts)
	}

	// Editing a historical value on the forecast sheet recalculates both bridge and forecast formulas.
	before := numAt(13, 2)
	if _, err := a.SetCellInput(fcID, 12, 1, "100"); err != nil {
		t.Fatal(err)
	}
	near("bridge after edit", numAt(12, 2), 100, 1e-6)
	after := numAt(13, 2)
	if after <= before+0.1 {
		t.Fatalf("expected live recalc after editing history: before=%.4f after=%.4f", before, after)
	}
	// Undo cell edit, then Undo forecast sheet creation (1 step removes sheet), then Redo.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 1 || a.wb.ActiveSheetID != sid {
		t.Fatalf("after undo create: sheets=%d active=%s", len(a.wb.Sheets), a.wb.ActiveSheetID)
	}
	if _, err := a.Redo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 2 || a.wb.ActiveSheetID != fcID {
		t.Fatalf("after redo create: sheets=%d active=%s", len(a.wb.Sheets), a.wb.ActiveSheetID)
	}
	// Verify DAG stayed wired after Redo: editing history still recalculates.
	if _, err := a.SetCellInput(fcID, 12, 1, "120"); err != nil {
		t.Fatal(err)
	}
	fcSh, _ = a.wb.SheetByID(fcID)
	near("bridge after redo+edit", numAt(12, 2), 120, 1e-6)
	if numAt(13, 2) <= before+0.1 {
		t.Fatalf("expected recalc after redo + edit, got %.4f (before %.4f)", numAt(13, 2), before)
	}

	// Seasonal series in D1:E17 (m=4) with a noisy companion in F1:F17 to verify positive confidence bounds.
	seasonPattern := []float64{-20, 30, -10, 0}
	noise := []float64{3, -4, 2, -1, -3, 5, -2, 1, 4, -3, 1, -2, -1, 3, -2, 2}
	_, _ = a.SetCellInput(sid, 0, 3, "Quarter")
	_, _ = a.SetCellInput(sid, 0, 4, "Season")
	_, _ = a.SetCellInput(sid, 0, 5, "Noise")
	for i := 1; i <= 16; i++ {
		base := 100 + 2*float64(i) + seasonPattern[(i-1)%4]
		_, _ = a.SetCellInput(sid, int32(i), 3, fmt.Sprintf("%d", i))
		_, _ = a.SetCellInput(sid, int32(i), 4, fmt.Sprintf("%.0f", base))
		_, _ = a.SetCellInput(sid, int32(i), 5, fmt.Sprintf("%.0f", base+noise[i-1]))
	}
	sResp, err := a.CreateForecastSheet(sid, dto.ForecastRequest{
		TimelineRange:  "D1:D17",
		ValuesRange:    "E1:E17",
		Horizon:        4,
		IncludeConfInt: false,
		Seasonality:    1,
		DataCompletion: 1,
		Aggregation:    1,
		ChartType:      "column",
	})
	if err != nil {
		t.Fatalf("CreateForecastSheet seasonal: %v", err)
	}
	sSh, _ := a.wb.SheetByID(sResp.Meta.ActiveSheetID)
	if sSh.Name != "Forecast 2" {
		t.Fatalf("second forecast sheet name = %q, want Forecast 2", sSh.Name)
	}
	wantSeasonal := []float64{114, 166, 128, 140}
	for k, w := range wantSeasonal {
		got := sSh.ValueAt(coord.CellRef{Row: int32(17 + k), Col: 2})
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-3 {
			t.Errorf("seasonal h=%d: got %+v, want %.4f", k+1, got, w)
		}
	}

	// Noisy series: verify confidence bounds straddle forecast symmetrically and widen with horizon.
	nResp, err := a.CreateForecastSheet(sid, dto.ForecastRequest{
		TimelineRange:   "D1:D17",
		ValuesRange:     "F1:F17",
		Horizon:         4,
		IncludeConfInt:  true,
		ConfidenceLevel: 0.95,
		Seasonality:     4,
		DataCompletion:  1,
		Aggregation:     1,
	})
	if err != nil {
		t.Fatalf("CreateForecastSheet noisy: %v", err)
	}
	nSh, _ := a.wb.SheetByID(nResp.Meta.ActiveSheetID)
	fc1 := nSh.ValueAt(coord.CellRef{Row: 17, Col: 2}).Num
	lo1 := nSh.ValueAt(coord.CellRef{Row: 17, Col: 3}).Num
	hi1 := nSh.ValueAt(coord.CellRef{Row: 17, Col: 4}).Num
	fc4 := nSh.ValueAt(coord.CellRef{Row: 20, Col: 2}).Num
	hi4 := nSh.ValueAt(coord.CellRef{Row: 20, Col: 4}).Num
	if !(lo1 < fc1 && fc1 < hi1) {
		t.Fatalf("expected lo < fc < hi, got lo=%.4f fc=%.4f hi=%.4f", lo1, fc1, hi1)
	}
	if math.Abs((hi1-fc1)-(fc1-lo1)) > 1e-6 {
		t.Fatalf("confidence interval not symmetric: upper=%.6f lower=%.6f", hi1-fc1, fc1-lo1)
	}
	if (hi4 - fc4) < (hi1 - fc1) {
		t.Fatalf("expected h=4 CI (%.4f) >= h=1 CI (%.4f)", hi4-fc4, hi1-fc1)
	}
}

func TestWave4_ForecastSheet_MonthlyXLSXRoundtrip(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Monthly dates (2024-01-01..2024-12-01), linear values 100..210 -> 2025-01-01 = 220, 2025-02-01 = 230.
	_, _ = a.SetCellInput(sid, 0, 0, "Date")
	_, _ = a.SetCellInput(sid, 0, 1, "Revenue")
	for m := 1; m <= 12; m++ {
		_, _ = a.SetCellInput(sid, int32(m), 0, fmt.Sprintf("2024-%02d-01", m))
		_, _ = a.SetCellInput(sid, int32(m), 1, fmt.Sprintf("%d", 90+10*m))
	}

	resp, err := a.CreateForecastSheet(sid, dto.ForecastRequest{
		TimelineRange:   "A1:A13",
		ValuesRange:     "B1:B13",
		Horizon:         2,
		IncludeConfInt:  true,
		ConfidenceLevel: 0.95,
		Seasonality:     0,
		DataCompletion:  1,
		Aggregation:     1,
	})
	if err != nil {
		t.Fatalf("CreateForecastSheet monthly: %v", err)
	}
	fcSh, _ := a.wb.SheetByID(resp.Meta.ActiveSheetID)
	gotJan := fcSh.ValueAt(coord.CellRef{Row: 13, Col: 2})
	if gotJan.Kind != value.KindNumber || math.Abs(gotJan.Num-220) > 1e-3 {
		t.Fatalf("2025-01 forecast = %+v, want 220", gotJan)
	}

	// Save to .xlsx and verify _xlfn.FORECAST.ETS prefix for Microsoft Excel compatibility.
	outPath := filepath.Join(dir, "forecast.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	ef, err := excelize.OpenFile(outPath)
	if err != nil {
		t.Fatalf("excelize.OpenFile: %v", err)
	}
	fC14, err := ef.GetCellFormula("Forecast", "C14")
	if err != nil || !strings.Contains(fC14, "_xlfn.FORECAST.ETS(") {
		t.Fatalf("exported C14 formula = %q (err=%v), want _xlfn.FORECAST.ETS(...)", fC14, err)
	}
	fD14, err := ef.GetCellFormula("Forecast", "D14")
	if err != nil || !strings.Contains(fD14, "_xlfn.FORECAST.ETS.CONFINT(") {
		t.Fatalf("exported D14 formula = %q (err=%v), want _xlfn.FORECAST.ETS.CONFINT(...)", fD14, err)
	}
	_ = ef.Close()

	// Reopen in a fresh App instance and verify formulas, values, and chart survived.
	b := New(testEnv{dir: dir}, nil, "")
	if _, err := b.OpenFile(outPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	reSh, err := b.wb.SheetByName("Forecast")
	if err != nil {
		t.Fatalf("reopened sheet Forecast missing: %v", err)
	}
	reJan := reSh.ValueAt(coord.CellRef{Row: 13, Col: 2})
	if reJan.Kind != value.KindNumber || math.Abs(reJan.Num-220) > 1e-3 {
		t.Fatalf("reopened 2025-01 forecast = %+v, want 220", reJan)
	}
	reCharts := b.GetCharts(reSh.ID)
	if len(reCharts) != 1 || reCharts[0].Spec.Type != "line" {
		t.Fatalf("reopened charts = %+v, want 1 line chart", reCharts)
	}
}

func TestWave4_ForecastSheet_ValidationErrors(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	_, _ = a.SetCellInput(sid, 0, 0, "1")
	_, _ = a.SetCellInput(sid, 1, 0, "2")
	_, _ = a.SetCellInput(sid, 0, 1, "10")
	_, _ = a.SetCellInput(sid, 1, 1, "20")

	// Multi-column range must fail cleanly.
	if _, err := a.CreateForecastSheet(sid, dto.ForecastRequest{TimelineRange: "A1:B2", ValuesRange: "B1:B2", Horizon: 2}); err == nil {
		t.Error("expected error for 2D timeline range")
	}
	// Invalid horizon must fail cleanly without creating a sheet.
	if _, err := a.CreateForecastSheet(sid, dto.ForecastRequest{TimelineRange: "A1:A2", ValuesRange: "B1:B2", Horizon: -3}); err == nil {
		t.Error("expected error for negative horizon")
	}
	if len(a.wb.Sheets) != 1 {
		t.Fatalf("failed forecast calls must not add sheets, got %d", len(a.wb.Sheets))
	}
}
