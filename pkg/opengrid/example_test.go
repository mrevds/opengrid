package opengrid_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/parquet-go/parquet-go"

	"opengrid/pkg/opengrid"
)

func ExampleNew() {
	wb := opengrid.New()
	sh := wb.ActiveSheet()

	_ = sh.Set("A1", "10")
	_ = sh.Set("A2", "20")
	_ = sh.Set("A3", "=SUM(A1:A2)")
	wb.Recalc()

	total, _ := sh.Get("A3")
	raw, _ := sh.Raw("A3")
	fmt.Println(total, raw)
	// Output: 30 =SUM(A1:A2)
}

func ExampleWorkbook_RunSQL() {
	wb := opengrid.New()
	sh := wb.ActiveSheet()

	_ = sh.Set("A1", "Region")
	_ = sh.Set("B1", "Amount")
	_ = sh.Set("A2", "North")
	_ = sh.Set("B2", "100")
	_ = sh.Set("A3", "North")
	_ = sh.Set("B3", "50")
	_ = sh.Set("A4", "South")
	_ = sh.Set("B4", "75")

	res, err := wb.RunSQL(`SELECT Region, SUM(Amount) AS Total FROM Sheet1 GROUP BY Region ORDER BY Region`)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(res.Columns)
	for _, row := range res.Rows {
		fmt.Println(row)
	}
	// Output:
	// [Region Total]
	// [North 150]
	// [South 75]
}

func TestWorkbookFormulasAndCells(t *testing.T) {
	wb := opengrid.New()
	sh := wb.ActiveSheet()
	if sh == nil || sh.Name() != "Sheet1" {
		t.Fatalf("unexpected active sheet: %v", sh)
	}

	if err := sh.Set("A1", "12.5"); err != nil {
		t.Fatalf("Set A1: %v", err)
	}
	if err := sh.Set("A2", "7.5"); err != nil {
		t.Fatalf("Set A2: %v", err)
	}
	if err := sh.Set("A3", "=A1+A2"); err != nil {
		t.Fatalf("Set A3: %v", err)
	}
	if err := sh.Set("B1", "25%"); err != nil {
		t.Fatalf("Set B1: %v", err)
	}
	if err := sh.Set("C1", "=1/0"); err != nil {
		t.Fatalf("Set C1: %v", err)
	}
	wb.Recalc()

	n, err := sh.Float("A3")
	if err != nil || n != 20 {
		t.Fatalf("Float(A3) = (%v, %v), want (20, nil)", n, err)
	}
	if raw, err := sh.Raw("A3"); err != nil || raw != "=A1+A2" {
		t.Fatalf("Raw(A3) = (%q, %v), want (=A1+A2, nil)", raw, err)
	}
	if got, err := sh.Get("B1"); err != nil || got != "25%" {
		t.Fatalf("Get(B1) = (%q, %v), want (25%%, nil)", got, err)
	}
	if pct, err := sh.Float("B1"); err != nil || pct != 0.25 {
		t.Fatalf("Float(B1) = (%v, %v), want (0.25, nil)", pct, err)
	}
	if _, err := sh.Float("C1"); err == nil {
		t.Fatal("expected error from Float on #DIV/0! cell")
	}
	if _, err := sh.Float("Z99"); err == nil {
		t.Fatal("expected error from Float on empty cell")
	}
	if _, err := sh.Get("NOT_A_CELL"); err == nil {
		t.Fatal("expected error from Get on invalid cell ref")
	}
}

func TestWorkbookSheetsAndUndoRedo(t *testing.T) {
	wb := opengrid.New()
	if wb.Undo() {
		t.Fatal("Undo on fresh workbook should return false")
	}
	if wb.Redo() {
		t.Fatal("Redo on fresh workbook should return false")
	}

	s1 := wb.ActiveSheet()
	if err := s1.Set("A1", "10"); err != nil {
		t.Fatalf("Set A1: %v", err)
	}
	if err := s1.Set("A2", "=A1*2"); err != nil {
		t.Fatalf("Set A2: %v", err)
	}
	if err := s1.Set("A1", "15"); err != nil {
		t.Fatalf("Set A1=15: %v", err)
	}
	if v, err := s1.Float("A2"); err != nil || v != 30 {
		t.Fatalf("Float(A2) = (%v, %v), want (30, nil)", v, err)
	}

	if !wb.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	if v, err := s1.Float("A2"); err != nil || v != 20 {
		t.Fatalf("after Undo Float(A2) = (%v, %v), want (20, nil)", v, err)
	}
	if !wb.Redo() {
		t.Fatal("expected Redo to succeed")
	}
	if v, err := s1.Float("A2"); err != nil || v != 30 {
		t.Fatalf("after Redo Float(A2) = (%v, %v), want (30, nil)", v, err)
	}

	s2, err := wb.AddSheet("Budget")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	if s2.Name() != "Budget" {
		t.Fatalf("AddSheet name = %q, want Budget", s2.Name())
	}
	if got := wb.SheetNames(); !reflect.DeepEqual(got, []string{"Sheet1", "Budget"}) {
		t.Fatalf("SheetNames = %v, want [Sheet1 Budget]", got)
	}
	found, err := wb.Sheet("budget")
	if err != nil || found.Name() != "Budget" {
		t.Fatalf("Sheet(budget) = (%v, %v)", found, err)
	}
	if _, err := wb.Sheet("Missing"); err == nil {
		t.Fatal("expected error for missing sheet")
	}

	if !wb.Undo() {
		t.Fatal("expected Undo of AddSheet to succeed")
	}
	if got := wb.SheetNames(); !reflect.DeepEqual(got, []string{"Sheet1"}) {
		t.Fatalf("after Undo AddSheet SheetNames = %v, want [Sheet1]", got)
	}
	if !wb.Redo() {
		t.Fatal("expected Redo of AddSheet to succeed")
	}
	if got := wb.SheetNames(); !reflect.DeepEqual(got, []string{"Sheet1", "Budget"}) {
		t.Fatalf("after Redo AddSheet SheetNames = %v, want [Sheet1 Budget]", got)
	}
}

func TestSaveXLSXAndOpenRoundtrip(t *testing.T) {
	wb := opengrid.New()
	sh := wb.ActiveSheet()
	_ = sh.Set("A1", "100")
	_ = sh.Set("A2", "250")
	_ = sh.Set("A3", "=SUM(A1:A2)")
	wb.Recalc()

	path := filepath.Join(t.TempDir(), "roundtrip.xlsx")
	if err := wb.SaveXLSX(path); err != nil {
		t.Fatalf("SaveXLSX: %v", err)
	}

	loaded, err := opengrid.Open(path)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	lsh := loaded.ActiveSheet()
	if got, err := lsh.Float("A3"); err != nil || got != 350 {
		t.Fatalf("loaded Float(A3) = (%v, %v), want (350, nil)", got, err)
	}
	if raw, err := lsh.Raw("A3"); err != nil || raw != "=SUM(A1:A2)" {
		t.Fatalf("loaded Raw(A3) = (%q, %v), want (=SUM(A1:A2), nil)", raw, err)
	}

	var buf bytes.Buffer
	if err := wb.WriteXLSX(&buf); err != nil {
		t.Fatalf("WriteXLSX: %v", err)
	}
	streamed, err := opengrid.OpenXLSX(&buf)
	if err != nil {
		t.Fatalf("OpenXLSX: %v", err)
	}
	if got, err := streamed.ActiveSheet().Float("A3"); err != nil || got != 350 {
		t.Fatalf("streamed Float(A3) = (%v, %v), want (350, nil)", got, err)
	}
}

func TestOpenCSVAndParquet(t *testing.T) {
	dir := t.TempDir()

	csvPath := filepath.Join(dir, "sales.csv")
	if err := os.WriteFile(csvPath, []byte("Item,Qty,Price\nApple,3,2.5\n"), 0o600); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	csvWB, err := opengrid.Open(csvPath)
	if err != nil {
		t.Fatalf("Open csv: %v", err)
	}
	if got, err := csvWB.ActiveSheet().Get("A2"); err != nil || got != "Apple" {
		t.Fatalf("csv A2 = (%q, %v), want (Apple, nil)", got, err)
	}
	if got, err := csvWB.ActiveSheet().Float("C2"); err != nil || got != 2.5 {
		t.Fatalf("csv C2 = (%v, %v), want (2.5, nil)", got, err)
	}

	type row struct {
		Name  string  `parquet:"name"`
		Score float64 `parquet:"score"`
	}
	var pqBuf bytes.Buffer
	pw := parquet.NewGenericWriter[row](&pqBuf)
	if _, err := pw.Write([]row{{Name: "Alice", Score: 95.5}}); err != nil {
		t.Fatalf("parquet write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("parquet close: %v", err)
	}
	pqPath := filepath.Join(dir, "scores.parquet")
	if err := os.WriteFile(pqPath, pqBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write parquet: %v", err)
	}
	pqWB, err := opengrid.Open(pqPath)
	if err != nil {
		t.Fatalf("Open parquet: %v", err)
	}
	if got, err := pqWB.ActiveSheet().Get("A2"); err != nil || got != "Alice" {
		t.Fatalf("parquet A2 = (%q, %v), want (Alice, nil)", got, err)
	}
	if got, err := pqWB.ActiveSheet().Float("B2"); err != nil || got != 95.5 {
		t.Fatalf("parquet B2 = (%v, %v), want (95.5, nil)", got, err)
	}

	if _, err := opengrid.Open(filepath.Join(dir, "bad.unknown")); err == nil {
		t.Fatal("expected error for unsupported extension")
	}
}

func TestRunSQLAndRunMacro(t *testing.T) {
	wb := opengrid.New()
	res, err := wb.RunMacro("Sheet1", "SET A1 = Product\nSET B1 = Price\nSET A2 = Pen\nSET B2 = 42\nLOG populated")
	if err != nil {
		t.Fatalf("RunMacro: %v", err)
	}
	if res.CommandsApplied != 4 {
		t.Fatalf("CommandsApplied = %d, want 4", res.CommandsApplied)
	}
	if !reflect.DeepEqual(res.Logs, []string{"populated"}) {
		t.Fatalf("Logs = %v, want [populated]", res.Logs)
	}
	if v, err := wb.ActiveSheet().Float("B2"); err != nil || v != 42 {
		t.Fatalf("after macro B2 = (%v, %v), want (42, nil)", v, err)
	}

	sqlRes, err := wb.RunSQL(`SELECT Product, Price FROM Sheet1`)
	if err != nil {
		t.Fatalf("RunSQL: %v", err)
	}
	if !reflect.DeepEqual(sqlRes.Columns, []string{"Product", "Price"}) {
		t.Fatalf("SQL Columns = %v, want [Product Price]", sqlRes.Columns)
	}
	if !reflect.DeepEqual(sqlRes.Rows, [][]string{{"Pen", "42"}}) {
		t.Fatalf("SQL Rows = %v, want [[Pen 42]]", sqlRes.Rows)
	}

	if !wb.Undo() {
		t.Fatal("expected Undo of RunMacro to succeed")
	}
	if got, err := wb.ActiveSheet().Get("B2"); err != nil || got != "" {
		t.Fatalf("after Undo RunMacro B2 = (%q, %v), want empty", got, err)
	}
}
