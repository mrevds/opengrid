package funcs_test

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func evalFormula(t *testing.T, formula string) value.Value {
	t.Helper()
	expr, err := parser.Parse(formula)
	if err != nil {
		t.Fatalf("Parse(%q): %v", formula, err)
	}
	wb := workbook.New()
	sh := wb.ActiveSheet()
	ev := eval.New(nil)
	return ev.Eval(wb, sh.ID, coord.CellRef{Row: 0, Col: 0}, expr)
}

func TestPyDisabledByDefault(t *testing.T) {
	if funcs.AllowLocalPython() {
		t.Fatalf("AllowLocalPython() = true by default, want false")
	}

	reg := funcs.NewDefaultRegistry()
	fn, ok := reg.LookupArray("PY")
	if !ok {
		t.Fatalf("PY function not registered")
	}
	_, errC := fn(funcs.Context{}, []funcs.Arg{{Scalar: value.String("1+1")}})
	if errC != value.ErrCalc {
		t.Fatalf("PY when disabled returned %v, want ErrCalc", errC)
	}

	got := evalFormula(t, `=PY("1+1")`)
	if got != value.Error(value.ErrCalc) {
		t.Fatalf("eval(=PY(\"1+1\")) when disabled = %v, want #CALC!", got)
	}
}

func TestPyExecution(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}

	funcs.SetAllowLocalPython(true)
	defer funcs.SetAllowLocalPython(false)

	t.Run("scalar arithmetic and binary composition", func(t *testing.T) {
		got := evalFormula(t, `=PY("args[0] * 2 + 5", 10)`)
		if got != value.Number(25) {
			t.Fatalf("got %v, want 25", got)
		}

		composed := evalFormula(t, `=PY("1+1") + 5`)
		if composed != value.Number(7) {
			t.Fatalf("got %v, want 7", composed)
		}
	})

	t.Run("string and xl helper", func(t *testing.T) {
		got := evalFormula(t, `=PY("xl(0).upper()", "hello")`)
		if got != value.String("HELLO") {
			t.Fatalf("got %v, want HELLO", got)
		}
	})

	t.Run("range matrix argument", func(t *testing.T) {
		reg := funcs.NewDefaultRegistry()
		fn, ok := reg.LookupArray("PY")
		if !ok {
			t.Fatalf("PY not registered")
		}
		mat := funcs.Matrix{
			Rows: 2,
			Cols: 2,
			Data: []value.Value{
				value.Number(1), value.Number(2),
				value.Number(3), value.Number(4),
			},
		}
		res, errC := fn(funcs.Context{}, []funcs.Arg{
			{Scalar: value.String("sum(sum(row) for row in args[0])")},
			{IsRange: true, Matrix: mat},
		})
		if errC != value.ErrNone {
			t.Fatalf("fnPy returned error %v", errC)
		}
		if res.Rows != 1 || res.Cols != 1 || res.At(0, 0) != value.Number(10) {
			t.Fatalf("got matrix %+v, want 1x1 {10}", res)
		}
	})

	t.Run("statement form setting result", func(t *testing.T) {
		got := evalFormula(t, `=PY("total = sum(args)" & CHAR(10) & "result = total / len(args)", 2, 4, 6)`)
		if got != value.Number(4) {
			t.Fatalf("got %v, want 4", got)
		}
	})

	t.Run("2D list spill via dag", func(t *testing.T) {
		wb := workbook.New()
		eng := dag.NewEngine(nil)
		wb.Recalc = eng
		hist := command.NewHistory(100)
		sh := wb.ActiveSheet()

		set := func(r, c int32, raw string) {
			t.Helper()
			if _, err := hist.Execute(wb, &command.SetCellInputCommand{
				SheetID: sh.ID, Ref: coord.CellRef{Row: r, Col: c}, Raw: raw,
			}); err != nil {
				t.Fatalf("SetCell(%d,%d,%q): %v", r, c, raw, err)
			}
		}

		set(0, 0, `=PY("[[1, 2], [3, 4]]")`)

		want := [][]float64{{1, 2}, {3, 4}}
		for r := 0; r < 2; r++ {
			for c := 0; c < 2; c++ {
				got := sh.ValueAt(coord.CellRef{Row: int32(r), Col: int32(c)})
				if got != value.Number(want[r][c]) {
					t.Fatalf("cell (%d,%d) = %v, want %v", r, c, got, want[r][c])
				}
			}
		}

		// Also verify range argument passed via workbook sheet into PY
		set(0, 3, `=PY("sum(sum(row) for row in args[0])", A1:B2)`)
		if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 3}); got != value.Number(10) {
			t.Fatalf("D1 = %v, want 10", got)
		}
	})

	t.Run("error handling", func(t *testing.T) {
		if got := evalFormula(t, `=PY("")`); !got.IsError() {
			t.Fatalf("empty code = %v, want error", got)
		}
		if got := evalFormula(t, `=PY("def :::")`); !got.IsError() {
			t.Fatalf("bad syntax = %v, want error", got)
		}
		if got := evalFormula(t, `=PY("1 / 0")`); !got.IsError() {
			t.Fatalf("division by zero = %v, want error", got)
		}
	})

	t.Run("timeout on infinite loop", func(t *testing.T) {
		start := time.Now()
		got := evalFormula(t, `=PY("while True: pass")`)
		elapsed := time.Since(start)
		if !got.IsError() {
			t.Fatalf("infinite loop = %v, want error", got)
		}
		if elapsed < 2500*time.Millisecond || elapsed > 8*time.Second {
			t.Fatalf("unexpected timeout duration %v", elapsed)
		}
		if reason := funcs.PythonBlockReason(); reason != "Python timed out" {
			t.Fatalf("PythonBlockReason() after timeout = %q, want %q", reason, "Python timed out")
		}
	})

	t.Run("runtime error and calc error reasons", func(t *testing.T) {
		if got := evalFormula(t, `=PY("1 / 0")`); !got.IsError() {
			t.Fatalf("division by zero = %v, want error", got)
		}
		if reason := funcs.PythonBlockReason(); !strings.Contains(reason, "Python execution failed:") {
			t.Fatalf("PythonBlockReason() after runtime error = %q, want prefix", reason)
		}

		if got := evalFormula(t, `=PY("[]")`); got != value.Error(value.ErrCalc) {
			t.Fatalf("empty list = %v, want #CALC!", got)
		}
		if reason := funcs.PythonBlockReason(); !strings.Contains(reason, "Calculated result error") {
			t.Fatalf("PythonBlockReason() after empty list = %q, want Calculated result error", reason)
		}

		if got := evalFormula(t, `=PY("1+1")`); got != value.Number(2) {
			t.Fatalf("1+1 = %v, want 2", got)
		}
	})

	t.Run("batch worker handles rlimit and recovers from crash and timeout", func(t *testing.T) {
		before := funcs.PythonBatchSpawnCount()
		end := funcs.BeginPythonBatch()
		defer end()

		if got := evalFormula(t, `=PY("10 + 5")`); got != value.Number(15) {
			t.Fatalf("first batch call = %v, want 15", got)
		}
		if got := evalFormula(t, `=PY("20 + 5")`); got != value.Number(25) {
			t.Fatalf("second batch call = %v, want 25", got)
		}
		if delta := funcs.PythonBatchSpawnCount() - before; delta != 1 {
			t.Fatalf("spawn delta before crash = %d, want 1", delta)
		}

		// Trigger process exit (EOF) inside batch and ensure subsequent call recovers cleanly.
		if got := evalFormula(t, `=PY("__import__('sys').exit(1)")`); !got.IsError() {
			t.Fatalf("sys.exit = %v, want error", got)
		}
		if got := evalFormula(t, `=PY("30 + 5")`); got != value.Number(35) {
			t.Fatalf("post-crash batch call = %v, want 35", got)
		}

		// Trigger timeout inside batch and ensure subsequent call recovers cleanly without hanging.
		if got := evalFormula(t, `=PY("while True: pass")`); !got.IsError() {
			t.Fatalf("batch infinite loop = %v, want error", got)
		}
		if got := evalFormula(t, `=PY("40 + 5")`); got != value.Number(45) {
			t.Fatalf("post-timeout batch call = %v, want 45", got)
		}
	})
}

func TestPythonBlockReasonStates(t *testing.T) {
	prevAllow := funcs.AllowLocalPython()
	prevBlocked := funcs.PythonBlockedForFile()
	defer func() {
		funcs.SetAllowLocalPython(prevAllow)
		funcs.SetPythonBlockedForFile(prevBlocked)
	}()

	funcs.SetAllowLocalPython(true)
	funcs.SetPythonBlockedForFile(true)
	if got := funcs.PythonBlockReason(); got != "Python is blocked for this file until you approve it" {
		t.Fatalf("file blocked reason = %q", got)
	}
	if v := evalFormula(t, `=PY("1+1")`); v != value.Error(value.ErrCalc) {
		t.Fatalf("file blocked PY() = %v, want #CALC!", v)
	}

	funcs.SetPythonBlockedForFile(false)
	funcs.SetAllowLocalPython(false)
	if got := funcs.PythonBlockReason(); got != "Python is disabled in Options -> Formulas -> Allow local PY()" {
		t.Fatalf("disabled reason = %q", got)
	}

	funcs.SetAllowLocalPython(true)
	t.Setenv("PATH", t.TempDir())
	if got := funcs.PythonBlockReason(); got != "python3 not found in PATH" {
		t.Fatalf("missing python3 reason = %q", got)
	}
}
