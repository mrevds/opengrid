package dag

import (
	"os/exec"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestRecalcOnOpenRefreshesVolatileCellsLazily(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	eng := NewEngine(nil)

	cachedFormula := func(r, c int32, raw string, cached value.Value) {
		ref := coord.CellRef{Row: r, Col: c}
		rec := storage.CellRecord{FormulaID: sh.InternFormula(raw)}
		sh.Grid.ApplyValue(&rec, cached)
		sh.Grid.SetRecord(ref, rec)
	}

	for r := int32(0); r < 5100; r++ {
		cachedFormula(r, 0, "=1+1", value.Number(2))
	}

	todayRef := coord.CellRef{Row: 5101, Col: 0}
	randRef := coord.CellRef{Row: 5102, Col: 0}
	strRef := coord.CellRef{Row: 5103, Col: 0}

	cachedFormula(todayRef.Row, todayRef.Col, "=TODAY()", value.Number(1))
	cachedFormula(randRef.Row, randRef.Col, "=RAND()", value.Number(-5))
	cachedFormula(strRef.Row, strRef.Col, `="TODAY()"`, value.String("TODAY()"))

	beforeSpawns := funcs.PythonBatchSpawnCount()
	eng.RecalcOnOpen(wb)

	if !eng.deferredBuild {
		t.Fatalf("expected deferredBuild=true after RecalcOnOpen on >5000 cached formulas")
	}

	gotToday := sh.ValueAt(todayRef)
	if gotToday.Kind != value.KindNumber || gotToday.Num <= 40000 {
		t.Fatalf("TODAY() = %v, expected serial date > 40000", gotToday)
	}

	gotRand := sh.ValueAt(randRef)
	if gotRand.Kind != value.KindNumber || gotRand.Num < 0 || gotRand.Num >= 1 {
		t.Fatalf("RAND() = %v, expected number in [0, 1)", gotRand)
	}

	if gotStr := sh.ValueAt(strRef); gotStr != value.String("TODAY()") {
		t.Fatalf("string literal = %v, want TODAY()", gotStr)
	}

	if gotSpawns := funcs.PythonBatchSpawnCount(); gotSpawns != beforeSpawns {
		t.Fatalf("PythonBatchSpawnCount changed from %d to %d with no PY() cells", beforeSpawns, gotSpawns)
	}
}

func TestPythonBatchSharesSingleProcessInRecalc(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}

	prevAllow := funcs.AllowLocalPython()
	prevBlocked := funcs.PythonBlockedForFile()
	funcs.SetPythonBlockedForFile(false)
	funcs.SetAllowLocalPython(true)
	defer func() {
		funcs.SetAllowLocalPython(prevAllow)
		funcs.SetPythonBlockedForFile(prevBlocked)
	}()

	wb := workbook.New()
	sh := wb.ActiveSheet()
	eng := NewEngine(nil)

	formulas := []struct {
		row  int32
		raw  string
		want float64
	}{
		{0, `=PY("1+1")`, 2},
		{1, `=PY("2*3")`, 6},
		{2, `=PY("10-4")`, 6},
		{3, `=PY("args[0]+1", A1)`, 3},
		{4, `=PY("sum(args)", A1, A2, A3)`, 14},
	}
	for _, f := range formulas {
		ref := coord.CellRef{Row: f.row, Col: 0}
		sh.Grid.SetRecord(ref, storage.CellRecord{FormulaID: sh.InternFormula(f.raw)})
	}

	before := funcs.PythonBatchSpawnCount()
	eng.RecalcAll(wb)
	after := funcs.PythonBatchSpawnCount()

	if after-before != 1 {
		t.Fatalf("PythonBatchSpawnCount delta = %d, want 1", after-before)
	}

	for _, f := range formulas {
		ref := coord.CellRef{Row: f.row, Col: 0}
		if got := sh.ValueAt(ref); got != value.Number(f.want) {
			t.Fatalf("cell (%d,0) = %v, want %v", f.row, got, f.want)
		}
	}

	// Verify recalculation without PY() cells spawns zero Python processes.
	wbNoPy := workbook.New()
	shNoPy := wbNoPy.ActiveSheet()
	shNoPy.Grid.SetRecord(coord.CellRef{Row: 0, Col: 0}, storage.CellRecord{FormulaID: shNoPy.InternFormula("=1+1")})
	engNoPy := NewEngine(nil)
	engNoPy.RecalcAll(wbNoPy)
	if got := funcs.PythonBatchSpawnCount(); got != after {
		t.Fatalf("RecalcAll without PY() spawned %d processes, want 0", got-after)
	}
}
