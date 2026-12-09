package xlsxio_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestStringFormulaCachedValueNoSSTIndexAndProtectionRoundTrip(t *testing.T) {
	wb := workbook.New()
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	sh := wb.ActiveSheet()
	sh.Protected = true

	// Add plain strings first so sharedStrings.xml has multiple entries (indices 0, 1, 2...).
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("alpha"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("beta"))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.String("gamma"))

	setF := func(r, c int32, f string) {
		ref := coord.CellRef{Row: r, Col: c}
		rec := sh.Grid.GetRecord(ref)
		rec.FormulaID = sh.InternFormula(f)
		sh.Grid.SetRecord(ref, rec)
	}
	setF(0, 1, `="hello"`)
	setF(1, 1, `="a""b"&"c"`)
	setF(2, 1, `=SUM(A:A)`)
	setF(3, 1, `=1+2`)
	setF(4, 1, `=TRUE`)
	eng.RecalcAll(wb)

	outPath := filepath.Join(t.TempDir(), "round2_compat.xlsx")
	if err := xlsxio.WriteFileAtomic(outPath, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	// Verify raw cached values directly with excelize (simulating Quick Look / pandas / openpyxl).
	ef, err := excelize.OpenFile(outPath)
	if err != nil {
		t.Fatalf("excelize.OpenFile: %v", err)
	}
	defer func() { _ = ef.Close() }()

	if v, _ := ef.GetCellValue("Sheet1", "B1"); v != "hello" {
		t.Fatalf("cached B1 = %q, want %q (must not be SST index!)", v, "hello")
	}
	if v, _ := ef.GetCellValue("Sheet1", "B2"); v != `a"bc` {
		t.Fatalf("cached B2 = %q, want %q", v, `a"bc`)
	}
	if f, _ := ef.GetCellFormula("Sheet1", "B3"); f != "SUM(A:A)" {
		t.Fatalf("exported B3 formula = %q, want SUM(A:A)", f)
	}
	if v, _ := ef.GetCellValue("Sheet1", "B4"); v != "3" {
		t.Fatalf("cached B4 = %q, want 3", v)
	}
	if v, _ := ef.GetCellValue("Sheet1", "B5"); v != "TRUE" {
		t.Fatalf("cached B5 = %q, want TRUE", v)
	}

	// Verify reopen in OpenGrid without RecalcAll preserves exact cached values and Protected flag.
	reopened, err := xlsxio.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	rsh := reopened.ActiveSheet()
	if !rsh.Protected {
		t.Fatal("expected Protected=true to round-trip through .xlsx")
	}
	if got := rsh.ValueAt(coord.CellRef{Row: 0, Col: 1}); got != value.String("hello") {
		t.Fatalf("reopened B1 without recalc = %+v, want hello", got)
	}
	if got := rsh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got != value.String(`a"bc`) {
		t.Fatalf("reopened B2 without recalc = %+v, want a\"bc", got)
	}
}

func TestExcel365DynamicArrayImportDoesNotSpillError(t *testing.T) {
	// Simulate an Excel 365 .xlsx file containing a dynamic array SEQUENCE(3) in A1:A3
	// with cached values 1, 2, 3 written to A1, A2, A3.
	ef := excelize.NewFile()
	defer func() { _ = ef.Close() }()
	fType := excelize.STCellFormulaTypeArray
	fRef := "A1:A3"
	if err := ef.SetCellFormula("Sheet1", "A1", "_xlfn.SEQUENCE(3)", excelize.FormulaOpts{
		Type: &fType,
		Ref:  &fRef,
	}); err != nil {
		t.Fatalf("SetCellFormula: %v", err)
	}
	_ = ef.SetCellFloat("Sheet1", "A2", 2, -1, 64)
	_ = ef.SetCellFloat("Sheet1", "A3", 3, -1, 64)

	var buf bytes.Buffer
	if err := ef.Write(&buf); err != nil {
		t.Fatalf("ef.Write: %v", err)
	}

	wb, err := xlsxio.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("xlsxio.Read: %v", err)
	}
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	eng.RecalcAll(wb)

	sh := wb.ActiveSheet()
	for r, want := range []float64{1, 2, 3} {
		got := sh.ValueAt(coord.CellRef{Row: int32(r), Col: 0})
		if got != value.Number(want) {
			t.Fatalf("A%d = %+v, want %v (must not become #SPILL!)", r+1, got, want)
		}
	}
}
