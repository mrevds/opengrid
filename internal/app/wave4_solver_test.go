package app

import (
	"math"
	"path/filepath"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

// Production mix LP in spreadsheet formulas (hand-verified):
// B5 = 40*B2 + 30*B3 (maximize)
// C2 = 2*B2 + B3 <= D2 (100), C3 = B2 + B3 <= D3 (80), B2 <= 40, B2:B3 >= 0
// Exact optimum: B2 = 20, B3 = 60, B5 = 2600.
func TestWave4_Solver_LinearReportUndoAndXLSXRoundtrip(t *testing.T) {
	dir := t.TempDir()
	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	_, _ = a.SetCellInput(sid, 1, 1, "0")            // B2
	_, _ = a.SetCellInput(sid, 2, 1, "0")            // B3
	_, _ = a.SetCellInput(sid, 1, 2, "=2*B2+B3")     // C2
	_, _ = a.SetCellInput(sid, 2, 2, "=B2+B3")       // C3
	_, _ = a.SetCellInput(sid, 1, 3, "100")          // D2
	_, _ = a.SetCellInput(sid, 2, 3, "80")           // D3
	_, _ = a.SetCellInput(sid, 4, 1, "=40*B2+30*B3") // B5 objective

	res, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "B5",
		Goal:          "max",
		ChangingCells: "B2:B3",
		Constraints: []dto.SolverConstraintDTO{
			{CellRef: "C2:C3", Op: "<=", RHS: "D2:D3"},
			{CellRef: "B2", Op: "<=", RHS: "40"},
		},
		NonNegative:  true,
		Method:       "auto",
		CreateReport: true,
	})
	if err != nil {
		t.Fatalf("RunSolver: %v", err)
	}
	if res.Status != "optimal" || res.MethodUsed != "simplex" {
		t.Fatalf("unexpected solver response: %+v", res)
	}
	if math.Abs(res.FinalObj-2600) > 1e-5 {
		t.Fatalf("FinalObj = %.6f, want 2600", res.FinalObj)
	}

	sh, _ := a.wb.SheetByID(sid)
	numAt := func(s *App, id string, r, c int32) float64 {
		t.Helper()
		sheet, err := s.wb.SheetByID(id)
		if err != nil {
			t.Fatal(err)
		}
		v := sheet.ValueAt(coord.CellRef{Row: r, Col: c})
		if v.Kind != value.KindNumber {
			t.Fatalf("(%d,%d) = %+v, want number", r, c, v)
		}
		return v.Num
	}
	if math.Abs(numAt(a, sid, 1, 1)-20) > 1e-5 || math.Abs(numAt(a, sid, 2, 1)-60) > 1e-5 || math.Abs(numAt(a, sid, 4, 1)-2600) > 1e-5 {
		t.Fatalf("solved cells: B2=%v B3=%v B5=%v", sh.ValueAt(coord.CellRef{Row: 1, Col: 1}), sh.ValueAt(coord.CellRef{Row: 2, Col: 1}), sh.ValueAt(coord.CellRef{Row: 4, Col: 1}))
	}

	// Verify Answer Report sheet was created and contains objective & constraint rows.
	if res.ReportSheetID == "" || res.ReportSheetName != "Отчёт по результатам" {
		t.Fatalf("unexpected report sheet metadata: id=%q name=%q", res.ReportSheetID, res.ReportSheetName)
	}
	repSh, err := a.wb.SheetByID(res.ReportSheetID)
	if err != nil {
		t.Fatalf("report sheet missing: %v", err)
	}
	// Row 8 is the objective row: $B$5, Максимум, 0, 2600.
	if got := repSh.ValueAt(coord.CellRef{Row: 8, Col: 3}); got.Kind != value.KindNumber || math.Abs(got.Num-2600) > 1e-5 {
		t.Fatalf("report objective final = %+v, want 2600", got)
	}

	// Save to .xlsx and reopen: both solved values and Answer Report survive.
	outPath := filepath.Join(dir, "solver.xlsx")
	if _, err := a.SaveFile(outPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	reloaded := New(testEnv{dir: dir}, nil, "")
	if _, err := reloaded.OpenFile(outPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := reloaded.wb.SheetByName("Отчёт по результатам"); err != nil {
		t.Fatalf("reloaded Answer Report sheet missing: %v", err)
	}
	reMain := reloaded.wb.Sheets[0]
	if got := reMain.ValueAt(coord.CellRef{Row: 4, Col: 1}); got.Kind != value.KindNumber || math.Abs(got.Num-2600) > 1e-5 {
		t.Fatalf("reloaded B5 = %+v, want 2600", got)
	}

	// Single Undo must remove the report sheet AND restore original changing cells (0, 0).
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if len(a.wb.Sheets) != 1 || a.wb.ActiveSheetID != sid {
		t.Fatalf("after Undo: sheets=%d active=%s", len(a.wb.Sheets), a.wb.ActiveSheetID)
	}
	if math.Abs(numAt(a, sid, 1, 1)) > 1e-9 || math.Abs(numAt(a, sid, 4, 1)) > 1e-9 {
		t.Fatalf("after Undo: B2=%v B5=%v, want 0", numAt(a, sid, 1, 1), numAt(a, sid, 4, 1))
	}

	// Redo restores both solved values and report sheet.
	if _, err := a.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	if len(a.wb.Sheets) != 2 || math.Abs(numAt(a, sid, 4, 1)-2600) > 1e-5 {
		t.Fatalf("after Redo: sheets=%d B5=%v", len(a.wb.Sheets), numAt(a, sid, 4, 1))
	}
}

// Nonlinear QP + Binary Knapsack + Protection & Error Handling.
func TestWave4_Solver_NonlinearBinaryAndGuards(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Quadratic: min (A1-3)^2 + (A2-4)^2 s.t. A1+A2 <= 5 -> (2, 3), Z = 2.
	_, _ = a.SetCellInput(sid, 0, 0, "0")
	_, _ = a.SetCellInput(sid, 1, 0, "0")
	_, _ = a.SetCellInput(sid, 0, 1, "=(A1-3)^2+(A2-4)^2")
	_, _ = a.SetCellInput(sid, 1, 1, "=A1+A2")

	// Explicit Simplex detects nonlinearity and leaves sheet untouched.
	nonlinRes, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "B1",
		Goal:          "min",
		ChangingCells: "A1:A2",
		Constraints:   []dto.SolverConstraintDTO{{CellRef: "B2", Op: "<=", RHS: "5"}},
		NonNegative:   true,
		Method:        "simplex",
	})
	if err != nil {
		t.Fatalf("RunSolver simplex on QP: %v", err)
	}
	if nonlinRes.Status != "nonlinear" {
		t.Fatalf("expected status=nonlinear, got %+v", nonlinRes)
	}

	// Auto switches to nonlinear and finds (2, 3), Z = 2.
	autoRes, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "B1",
		Goal:          "min",
		ChangingCells: "A1:A2",
		Constraints:   []dto.SolverConstraintDTO{{CellRef: "B2", Op: "<=", RHS: "5"}},
		NonNegative:   true,
		Method:        "auto",
	})
	if err != nil {
		t.Fatalf("RunSolver auto on QP: %v", err)
	}
	if autoRes.Status != "optimal" || autoRes.MethodUsed != "nonlinear" {
		t.Fatalf("unexpected auto QP result: %+v", autoRes)
	}
	if math.Abs(autoRes.FinalObj-2) > 1e-3 {
		t.Fatalf("QP FinalObj = %.6f, want 2", autoRes.FinalObj)
	}

	// Binary 0-1 knapsack in D1:D4 -> E1 = 10*D1+13*D2+18*D3+31*D4, F1 = 2*D1+3*D2+4*D3+7*D4 <= 10 -> 44.
	for r := int32(0); r < 4; r++ {
		_, _ = a.SetCellInput(sid, r, 3, "0")
	}
	_, _ = a.SetCellInput(sid, 0, 4, "=10*D1+13*D2+18*D3+31*D4")
	_, _ = a.SetCellInput(sid, 0, 5, "=2*D1+3*D2+4*D3+7*D4")
	binRes, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "E1",
		Goal:          "max",
		ChangingCells: "D1:D4",
		Constraints: []dto.SolverConstraintDTO{
			{CellRef: "F1", Op: "<=", RHS: "10"},
			{CellRef: "D1:D4", Op: "bin"},
		},
		NonNegative: true,
		Method:      "auto",
	})
	if err != nil {
		t.Fatalf("RunSolver binary: %v", err)
	}
	if binRes.Status != "optimal" || math.Abs(binRes.FinalObj-44) > 1e-5 {
		t.Fatalf("binary knapsack: status=%s obj=%.4f vars=%+v", binRes.Status, binRes.FinalObj, binRes.Variables)
	}

	// Infeasible LP leaves original cells untouched.
	sh, _ := a.wb.SheetByID(sid)
	beforeA1 := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Num
	infRes, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "B2",
		Goal:          "max",
		ChangingCells: "A1:A2",
		Constraints: []dto.SolverConstraintDTO{
			{CellRef: "B2", Op: "<=", RHS: "3"},
			{CellRef: "B2", Op: ">=", RHS: "10"},
		},
		NonNegative: true,
		Method:      "simplex",
	})
	if err != nil {
		t.Fatalf("RunSolver infeasible: %v", err)
	}
	if infRes.Status != "infeasible" {
		t.Fatalf("expected infeasible, got %+v", infRes)
	}
	if math.Abs(sh.ValueAt(coord.CellRef{Row: 0, Col: 0}).Num-beforeA1) > 1e-9 {
		t.Fatalf("infeasible run mutated A1")
	}

	// Protected sheet blocks Solver on locked changing cells.
	if _, err := a.SetSheetProtected(sid, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "B1",
		Goal:          "min",
		ChangingCells: "A1:A2",
		NonNegative:   true,
	}); err == nil {
		t.Fatal("expected sheet protection error on locked changing cells")
	}
	if _, err := a.SetSheetProtected(sid, false); err != nil {
		t.Fatal(err)
	}

	// Non-formula objective cell returns clear error.
	if _, err := a.RunSolver(sid, dto.SolverRequest{
		ObjectiveCell: "A1",
		Goal:          "max",
		ChangingCells: "A2",
	}); err == nil {
		t.Fatal("expected error when objective cell has no formula")
	}
}
