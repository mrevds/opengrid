package xlsxio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
)

func TestExcel365XLFNImportAndExportCachedValuesAndPerms(t *testing.T) {
	// 1. Simulate a file saved by Microsoft Excel 365 containing _xlfn.XLOOKUP and _xlfn._xlws.SORT.
	srcPath := filepath.Join(t.TempDir(), "excel365.xlsx")
	ef := excelize.NewFile()
	_ = ef.SetCellStr("Sheet1", "A1", "apple")
	_ = ef.SetCellStr("Sheet1", "A2", "banana")
	_ = ef.SetCellInt("Sheet1", "B1", 7)
	_ = ef.SetCellInt("Sheet1", "B2", 12)
	_ = ef.SetCellFormula("Sheet1", "C1", `_xlfn.XLOOKUP("apple",A1:A2,B1:B2)`)
	_ = ef.SetCellFormula("Sheet1", "D1", `_xlfn._xlws.SORT(B1:B2,1,-1)`)
	if err := ef.SaveAs(srcPath); err != nil {
		t.Fatalf("excelize SaveAs: %v", err)
	}
	_ = ef.Close()

	wb, err := ReadFile(srcPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	eng := dag.NewEngine(nil)
	wb.Recalc = eng
	eng.RecalcAll(wb)

	sh := wb.ActiveSheet()
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 2}); got != value.Number(7) {
		t.Fatalf("C1 (_xlfn.XLOOKUP) = %v, want 7 (must not be #NAME?)", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 3}); got != value.Number(12) {
		t.Fatalf("D1 (_xlfn._xlws.SORT desc) = %v, want 12", got)
	}
	if raw := sh.RawInputAt(coord.CellRef{Row: 0, Col: 2}); strings.Contains(raw, "_xlfn.") {
		t.Fatalf("imported formula should strip _xlfn. for display, got %q", raw)
	}

	// 2. Write Russian formula =СУММ(B1:B2) and modern =XLOOKUP(...), then inspect raw saved .xlsx!
	hist := command.NewHistory(20)
	_, _ = hist.Execute(wb, &command.SetCellInputCommand{SheetID: sh.ID, Ref: coord.CellRef{Row: 3, Col: 0}, Raw: "=СУММ(B1:B2)"})
	sh.TabColor = "#B45309"

	outPath := filepath.Join(t.TempDir(), "exported.xlsx")
	if err := WriteFileAtomic(outPath, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	// Verify file permissions are 0644 (not 0600!).
	st, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("stat outPath: %v", err)
	}
	if perm := st.Mode().Perm(); perm != 0o644 {
		t.Fatalf("exported file permissions = %o, want 0644", perm)
	}

	// Verify existing file permissions are preserved on overwrite.
	_ = os.Chmod(outPath, 0o640)
	if err := WriteFileAtomic(outPath, wb); err != nil {
		t.Fatalf("WriteFileAtomic overwrite: %v", err)
	}
	st2, _ := os.Stat(outPath)
	if perm := st2.Mode().Perm(); perm != 0o640 {
		t.Fatalf("overwritten file permissions = %o, want 0640", perm)
	}

	// Inspect raw OOXML via excelize directly (simulating Excel / pandas / openpyxl / Quick Look).
	check, err := excelize.OpenFile(outPath)
	if err != nil {
		t.Fatalf("excelize OpenFile exported: %v", err)
	}
	defer func() { _ = check.Close() }()

	// Russian СУММ must be exported as English SUM!
	fA4, _ := check.GetCellFormula("Sheet1", "A4")
	if !strings.HasPrefix(strings.ToUpper(fA4), "SUM(") {
		t.Fatalf("exported A4 formula = %q, want English SUM(...)", fA4)
	}
	// Cached value must be present for Quick Look / pandas / openpyxl!
	vA4, _ := check.GetCellValue("Sheet1", "A4", excelize.Options{RawCellValue: true})
	if vA4 != "19" {
		t.Fatalf("exported A4 cached value = %q, want '19'", vA4)
	}
	// XLOOKUP must carry _xlfn. prefix for Excel!
	fC1, _ := check.GetCellFormula("Sheet1", "C1")
	if !strings.HasPrefix(fC1, "_xlfn.XLOOKUP(") {
		t.Fatalf("exported C1 formula = %q, want _xlfn.XLOOKUP(...)", fC1)
	}
	vC1, _ := check.GetCellValue("Sheet1", "C1", excelize.Options{RawCellValue: true})
	if vC1 != "7" {
		t.Fatalf("exported C1 cached value = %q, want '7'", vC1)
	}
	// TabColor round-trip
	reloaded, err := ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile reloaded: %v", err)
	}
	if reloaded.ActiveSheet().TabColor != "#B45309" {
		t.Fatalf("TabColor lost on round-trip: got %q, want #B45309", reloaded.ActiveSheet().TabColor)
	}
}
