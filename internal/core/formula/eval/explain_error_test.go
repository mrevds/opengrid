package eval

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestExplainErrorMessages(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(0))       // B2 = 0
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Block")) // A2 blocks A1:A3 spill

	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=10/B2", value.ErrDiv0); !strings.Contains(msg, "B2") {
		t.Fatalf("DIV/0 hint = %q, want mention of B2", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=SMU(A1:A5)", value.ErrName); !strings.Contains(msg, "SMU") {
		t.Fatalf("NAME? hint = %q, want mention of SMU", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=SEQUENCE(3)", value.ErrSpill); !strings.Contains(msg, "A2") {
		t.Fatalf("SPILL! hint = %q, want mention of blocker A2", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, `=VLOOKUP("X",A1:B3,2,FALSE)`, value.ErrNA); !strings.Contains(msg, "VLOOKUP") {
		t.Fatalf("N/A hint = %q, want mention of VLOOKUP", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, `="abc"+1`, value.ErrValue); !strings.Contains(msg, "VALUE") {
		t.Fatalf("VALUE! hint = %q, want VALUE explanation", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=#REF!", value.ErrRef); !strings.Contains(msg, "#REF!") {
		t.Fatalf("REF! hint = %q, want REF explanation", msg)
	}

	// Special forms & array functions should not be blamed for nested bad symbols.
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=IF(A1>0,BADFN(),0)", value.ErrName); !strings.Contains(msg, "BADFN") || strings.Contains(msg, `"IF"`) {
		t.Fatalf("IF+BADFN hint = %q, want mention of BADFN (not IF)", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=FILTER(A1:A3,BAD)", value.ErrName); !strings.Contains(msg, "BAD") || strings.Contains(msg, `"FILTER"`) {
		t.Fatalf("FILTER+BAD hint = %q, want mention of BAD (not FILTER)", msg)
	}
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=LET(x,10,x+BAD)", value.ErrName); !strings.Contains(msg, "BAD") || strings.Contains(msg, `"x"`) {
		t.Fatalf("LET+BAD hint = %q, want mention of BAD (not x)", msg)
	}

	// Multiple divisions: report actual divisor evaluating to 0, not blindly the first.
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.Number(2)) // B1 = 2
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 3}, value.Number(0)) // D1 = 0
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=A1/B1+C1/D1", value.ErrDiv0); !strings.Contains(msg, "D1") || strings.Contains(msg, "B1") {
		t.Fatalf("multi-div hint = %q, want mention of D1 (not B1)", msg)
	}

	// Cross-sheet divisor resolution.
	sh2, err := wb.AddSheet("Sheet2")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	sh2.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(0)) // Sheet2!B2 = 0
	if msg := ExplainError(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, "=10/Sheet2!B2", value.ErrDiv0); !strings.Contains(msg, "Sheet2!B2") {
		t.Fatalf("cross-sheet DIV/0 hint = %q, want Sheet2!B2", msg)
	}
}

func TestExplainErrorCalcAndPythonReasons(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	ref := coord.CellRef{Row: 0, Col: 0}

	generic := ExplainError(wb, sh.ID, ref, "=FILTER(A1:A3,A1:A3>100)", value.ErrCalc)
	if !strings.Contains(generic, "#CALC!") {
		t.Fatalf("generic #CALC! = %q, want #CALC!", generic)
	}

	prevAllow := funcs.AllowLocalPython()
	prevBlocked := funcs.PythonBlockedForFile()
	defer func() {
		funcs.SetAllowLocalPython(prevAllow)
		funcs.SetPythonBlockedForFile(prevBlocked)
	}()

	funcs.SetAllowLocalPython(true)
	funcs.SetPythonBlockedForFile(true)
	if got := ExplainError(wb, sh.ID, ref, `=PY("1+1")`, value.ErrCalc); got != "Python is blocked for this file until you approve it" {
		t.Fatalf("file-blocked #CALC! = %q", got)
	}

	funcs.SetPythonBlockedForFile(false)
	funcs.SetAllowLocalPython(false)
	if got := ExplainError(wb, sh.ID, ref, `=py("1+1")`, value.ErrCalc); got != "Python is disabled in Options -> Formulas -> Allow local PY()" {
		t.Fatalf("disabled #CALC! = %q", got)
	}

	funcs.SetAllowLocalPython(true)
	t.Setenv("PATH", t.TempDir())
	if got := ExplainError(wb, sh.ID, ref, `=PY("1+1")`, value.ErrCalc); got != "python3 not found in PATH" {
		t.Fatalf("missing python3 #CALC! = %q", got)
	}
}
