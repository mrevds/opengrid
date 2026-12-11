package app

import (
	"path/filepath"
	"strings"
	"testing"

	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestWave3_PreviewFormulaAndEvaluateSteps(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	_, _ = a.SetCellInput(sid, 0, 0, "10")
	_, _ = a.SetCellInput(sid, 1, 0, "20")
	_, _ = a.SetCellInput(sid, 2, 0, "30")
	_, _ = a.SetCellInput(sid, 0, 1, "5")

	// 1. PreviewFormula evaluates without modifying cell C1.
	prev := a.PreviewFormula(sid, 0, 2, "=СУММ(A1:A3)*2+B1")
	if prev.IsError || prev.Value != "125" {
		t.Fatalf("PreviewFormula: got %+v, want 125", prev)
	}
	sh, _ := a.wb.SheetByID(sid)
	if !sh.ValueAt(coord.CellRef{Row: 0, Col: 2}).IsEmpty() {
		t.Fatalf("PreviewFormula must not mutate workbook")
	}

	prevErr := a.PreviewFormula(sid, 0, 2, "=1/0")
	if !prevErr.IsError || prevErr.Value != "#DIV/0!" {
		t.Fatalf("PreviewFormula div0: got %+v", prevErr)
	}

	// 2. EvaluateFormulaSteps walks bottom-up through AST subexpressions.
	_, _ = a.SetCellInput(sid, 0, 2, "=SUM(A1:A3)*2+B1")
	steps, err := a.EvaluateFormulaSteps(sid, 0, 2)
	if err != nil {
		t.Fatalf("EvaluateFormulaSteps: %v", err)
	}
	if len(steps) < 4 {
		t.Fatalf("expected at least 4 steps for =SUM(A1:A3)*2+B1, got %d: %+v", len(steps), steps)
	}
	if steps[0].SubExpr != "SUM(A1:A3)" || steps[0].Result != "60" {
		t.Fatalf("step 0: got %+v, want SubExpr=SUM(A1:A3) Result=60", steps[0])
	}
	last := steps[len(steps)-1]
	if last.Result != "125" || last.IsError {
		t.Fatalf("final step: got %+v, want Result=125", last)
	}
}

func TestWave3_ErrorCheckingAndConvertTextToNumber(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Row 0..2: col A numbers, col B formulas (B2 inconsistent with B1 and B3).
	_, _ = a.SetCellInput(sid, 0, 0, "10")
	_, _ = a.SetCellInput(sid, 1, 0, "20")
	_, _ = a.SetCellInput(sid, 2, 0, "30")
	_, _ = a.SetCellInput(sid, 0, 1, "=A1*2")
	_, _ = a.SetCellInput(sid, 1, 1, "=A2*3") // inconsistent!
	_, _ = a.SetCellInput(sid, 2, 1, "=A3*2")

	// Formula error in C1 (#DIV/0!).
	_, _ = a.SetCellInput(sid, 0, 2, "=10/0")
	// Number stored as text in D1 (leading apostrophe).
	_, _ = a.SetCellInput(sid, 0, 3, "'45,5")
	// Leading-zero code in D2 must NOT be flagged as number_as_text.
	_, _ = a.SetCellInput(sid, 1, 3, "'007")
	// Formula referencing empty cell Z1 in E1.
	_, _ = a.SetCellInput(sid, 0, 4, "=Z1+1")

	issues, err := a.CheckSheetErrors(sid)
	if err != nil {
		t.Fatalf("CheckSheetErrors: %v", err)
	}

	hasKindAt := func(kind analysis.FormulaIssueKind, addr string) bool {
		for _, is := range issues {
			if is.Kind == kind && is.Addr == addr {
				return true
			}
		}
		return false
	}

	if !hasKindAt(analysis.IssueError, "C1") {
		t.Fatalf("expected error issue at C1, got %+v", issues)
	}
	if !hasKindAt(analysis.IssueNumberAsText, "D1") {
		t.Fatalf("expected number_as_text issue at D1, got %+v", issues)
	}
	if hasKindAt(analysis.IssueNumberAsText, "D2") {
		t.Fatalf("leading-zero code D2 ('007') must not be flagged as number_as_text")
	}
	if !hasKindAt(analysis.IssueInconsistentFormula, "B2") {
		t.Fatalf("expected inconsistent_formula issue at B2, got %+v", issues)
	}
	if !hasKindAt(analysis.IssueEmptyRef, "E1") {
		t.Fatalf("expected empty_ref issue at E1, got %+v", issues)
	}

	// Convert D1 from text to number and verify Undo restores text!
	if _, err := a.ConvertTextToNumber(sid, 0, 3); err != nil {
		t.Fatalf("ConvertTextToNumber: %v", err)
	}
	sh, _ := a.wb.SheetByID(sid)
	v := sh.ValueAt(coord.CellRef{Row: 0, Col: 3})
	if v.Kind != value.KindNumber || v.Num != 45.5 {
		t.Fatalf("expected D1=45.5 number, got %+v", v)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatalf("Undo ConvertTextToNumber: %v", err)
	}
	vUndo := sh.ValueAt(coord.CellRef{Row: 0, Col: 3})
	if vUndo.Kind != value.KindString || vUndo.Str != "45,5" {
		t.Fatalf("expected Undo to restore D1 text '45,5', got %+v", vUndo)
	}
}

func TestWave3_WatchWindowLiveAndXLSXRoundTrip(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	_, _ = a.SetCellInput(sid, 0, 0, "100")
	_, _ = a.SetCellInput(sid, 0, 1, "=A1*3")

	watches, err := a.AddWatch(sid, 0, 1)
	if err != nil {
		t.Fatalf("AddWatch: %v", err)
	}
	if len(watches) != 1 || watches[0].Addr != "B1" || watches[0].Value != "300" || watches[0].Formula != "=A1*3" {
		t.Fatalf("unexpected watch item: %+v", watches)
	}

	// Edit A1 -> watch value updates live.
	_, _ = a.SetCellInput(sid, 0, 0, "250")
	live := a.ListWatches()
	if len(live) != 1 || live[0].Value != "750" {
		t.Fatalf("expected live watch value 750, got %+v", live)
	}

	// Save & open .xlsx -> Watch Window persists!
	path := filepath.Join(t.TempDir(), "watches.xlsx")
	if _, err := a.SaveFile(path); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	b := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := b.OpenFile(path); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	loaded := b.ListWatches()
	if len(loaded) != 1 || loaded[0].Addr != "B1" || loaded[0].Value != "750" {
		t.Fatalf("watches after .xlsx round-trip: got %+v", loaded)
	}

	// RemoveWatch clears it.
	after := b.RemoveWatch(loaded[0].ID)
	if len(after) != 0 {
		t.Fatalf("expected empty watches after RemoveWatch, got %+v", after)
	}
}

func TestWave3_CreateNamesFromSelectionUndoRedo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Synthetic table A1:C3 with top row & left column headers.
	grid := [][]string{
		{"", "Январь 2026", "Февраль"},
		{"Альфа", "100", "150"},
		{"Бета", "200", "250"},
	}
	for r, row := range grid {
		for c, val := range row {
			if val != "" {
				_, _ = a.SetCellInput(sid, int32(r), int32(c), val)
			}
		}
	}

	if _, err := a.CreateNamesFromSelection(sid, 0, 0, 2, 2, true, true, false, false); err != nil {
		t.Fatalf("CreateNamesFromSelection: %v", err)
	}
	names := a.ListNames()
	if len(names) != 4 {
		t.Fatalf("expected 4 created names (Январь_2026, Февраль, Альфа, Бета), got %+v", names)
	}

	// Use created names in a formula!
	_, _ = a.SetCellInput(sid, 4, 0, "=SUM(Январь_2026)")
	_, _ = a.SetCellInput(sid, 4, 1, "=SUM(Альфа)")
	sh, _ := a.wb.SheetByID(sid)
	if v := sh.ValueAt(coord.CellRef{Row: 4, Col: 0}); v.Kind != value.KindNumber || v.Num != 300 {
		t.Fatalf("SUM(Январь_2026): got %+v, want 300", v)
	}
	if v := sh.ValueAt(coord.CellRef{Row: 4, Col: 1}); v.Kind != value.KindNumber || v.Num != 250 {
		t.Fatalf("SUM(Альфа): got %+v, want 250", v)
	}

	// Verify Undo removes all 4 names atomically (after undoing the 2 cell inputs).
	_, _ = a.Undo()
	_, _ = a.Undo()
	_, _ = a.Undo()
	if len(a.ListNames()) != 0 {
		t.Fatalf("expected Undo to remove all created names, got %+v", a.ListNames())
	}
	// Redo brings them back.
	_, _ = a.Redo()
	if len(a.ListNames()) != 4 {
		t.Fatalf("expected Redo to restore 4 names, got %+v", a.ListNames())
	}
	// Sanity-check one refersTo format.
	found := false
	for _, n := range a.ListNames() {
		if strings.EqualFold(n.Name, "ЯНВАРЬ_2026") && strings.HasSuffix(n.RefersTo, "!$B$2:$B$3") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected ЯНВАРЬ_2026 -> ...!$B$2:$B$3, got %+v", a.ListNames())
	}
}
