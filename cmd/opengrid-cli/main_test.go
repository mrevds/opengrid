package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/parquet-go/parquet-go"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/odsio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func writeSampleFormulaXLSX(t *testing.T, dir, name string) string {
	t.Helper()
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(10))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(20))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(30))

	b1 := coord.CellRef{Row: 0, Col: 1}
	rec := sh.Grid.GetRecord(b1)
	rec.FormulaID = sh.InternFormula("=SUM(A1:A3)")
	sh.Grid.SetRecord(b1, rec)
	sh.Touch()

	sh2, err := wb.AddSheet("Summary")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	sh2.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Total"))
	b1s2 := coord.CellRef{Row: 0, Col: 1}
	rec2 := sh2.Grid.GetRecord(b1s2)
	rec2.FormulaID = sh2.InternFormula("=Sheet1!B1*2")
	sh2.Grid.SetRecord(b1s2, rec2)
	sh2.Touch()

	path := filepath.Join(dir, name)
	if err := xlsxio.WriteFileAtomic(path, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	return path
}

func writeMultiSheetJoinXLSX(t *testing.T, dir, name string) string {
	t.Helper()
	wb := workbook.New()
	orders := wb.ActiveSheet()
	orders.Name = "orders"
	orders.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("order_id"))
	orders.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("customer_id"))
	orders.Grid.SetValue(coord.CellRef{Row: 0, Col: 2}, value.String("amount"))

	orders.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(101))
	orders.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.Number(1))
	orders.Grid.SetValue(coord.CellRef{Row: 1, Col: 2}, value.Number(250))

	orders.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(102))
	orders.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.Number(2))
	orders.Grid.SetValue(coord.CellRef{Row: 2, Col: 2}, value.Number(90))
	orders.Touch()

	customers, err := wb.AddSheet("customers")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	customers.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("id"))
	customers.Grid.SetValue(coord.CellRef{Row: 0, Col: 1}, value.String("name"))
	customers.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.Number(1))
	customers.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.String("Alice"))
	customers.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.Number(2))
	customers.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.String("Bob"))
	customers.Touch()

	path := filepath.Join(dir, name)
	if err := xlsxio.WriteFileAtomic(path, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	return path
}

func runCLIForTest(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runCLI(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestHelpFlags(t *testing.T) {
	for _, flagArg := range []string{"-h", "--help", "help"} {
		code, out, errOut := runCLIForTest(flagArg)
		if code != 0 {
			t.Fatalf("%s exit code = %d, want 0 (stderr=%s)", flagArg, code, errOut)
		}
		if !strings.Contains(out, "Usage: opengrid-cli") {
			t.Fatalf("%s output missing usage: %q", flagArg, out)
		}
	}
}

func TestConvertFormats(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := writeSampleFormulaXLSX(t, dir, "book.xlsx")

	t.Run("xlsx_to_csv", func(t *testing.T) {
		csvPath := filepath.Join(dir, "out.csv")
		code, out, errOut := runCLIForTest("convert", xlsxPath, csvPath)
		if code != 0 {
			t.Fatalf("convert failed (%d): %s", code, errOut)
		}
		if !strings.Contains(out, "converted") {
			t.Fatalf("unexpected stdout: %q", out)
		}
		raw, err := os.ReadFile(csvPath)
		if err != nil {
			t.Fatalf("ReadFile csv: %v", err)
		}
		rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
		if err != nil {
			t.Fatalf("parse csv: %v", err)
		}
		if len(rows) < 3 || rows[0][0] != "10" || rows[0][1] != "60" {
			t.Fatalf("unexpected csv rows: %+v", rows)
		}
	})

	t.Run("csv_to_xlsx", func(t *testing.T) {
		srcCSV := filepath.Join(dir, "input.csv")
		if err := os.WriteFile(srcCSV, []byte("Item,Qty\nApple,5\nPear,7\n"), 0o644); err != nil {
			t.Fatalf("WriteFile csv: %v", err)
		}
		outXLSX := filepath.Join(dir, "from_csv.xlsx")
		code, _, errOut := runCLIForTest("convert", srcCSV, outXLSX)
		if code != 0 {
			t.Fatalf("convert failed (%d): %s", code, errOut)
		}
		wb, err := xlsxio.ReadFile(outXLSX)
		if err != nil {
			t.Fatalf("ReadFile xlsx: %v", err)
		}
		sh := wb.ActiveSheet()
		if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}).DisplayString(); got != "Apple" {
			t.Fatalf("A2 = %q, want Apple", got)
		}
		if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 1}).DisplayString(); got != "7" {
			t.Fatalf("B3 = %q, want 7", got)
		}
	})

	t.Run("xlsx_to_ods", func(t *testing.T) {
		outODS := filepath.Join(dir, "out.ods")
		code, _, errOut := runCLIForTest("convert", xlsxPath, outODS)
		if code != 0 {
			t.Fatalf("convert failed (%d): %s", code, errOut)
		}
		wb, err := odsio.ReadFile(outODS)
		if err != nil {
			t.Fatalf("odsio.ReadFile: %v", err)
		}
		sh := wb.ActiveSheet()
		if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 1}).DisplayString(); got != "60" {
			t.Fatalf("ods B1 = %q, want 60", got)
		}
	})

	t.Run("xlsx_to_pdf", func(t *testing.T) {
		outPDF := filepath.Join(dir, "out.pdf")
		code, _, errOut := runCLIForTest("convert", xlsxPath, outPDF)
		if code != 0 {
			t.Fatalf("convert failed (%d): %s", code, errOut)
		}
		raw, err := os.ReadFile(outPDF)
		if err != nil {
			t.Fatalf("ReadFile pdf: %v", err)
		}
		if !bytes.HasPrefix(raw, []byte("%PDF-")) {
			t.Fatalf("pdf missing %%PDF- header: %q", raw[:min(16, len(raw))])
		}
		if !bytes.Contains(raw, []byte("%%EOF")) {
			t.Fatalf("pdf missing %s trailer", "%%EOF")
		}
	})

	t.Run("parquet_to_xlsx", func(t *testing.T) {
		type pqRow struct {
			SKU   string `parquet:"sku"`
			Units int64  `parquet:"units"`
		}
		var buf bytes.Buffer
		pw := parquet.NewGenericWriter[pqRow](&buf)
		if _, err := pw.Write([]pqRow{{SKU: "W1", Units: 12}, {SKU: "W2", Units: 8}}); err != nil {
			t.Fatalf("parquet write: %v", err)
		}
		if err := pw.Close(); err != nil {
			t.Fatalf("parquet close: %v", err)
		}
		pqPath := filepath.Join(dir, "inventory.parquet")
		if err := os.WriteFile(pqPath, buf.Bytes(), 0o644); err != nil {
			t.Fatalf("write parquet: %v", err)
		}
		outXLSX := filepath.Join(dir, "inventory.xlsx")
		code, _, errOut := runCLIForTest("convert", pqPath, outXLSX)
		if code != 0 {
			t.Fatalf("convert parquet failed (%d): %s", code, errOut)
		}
		wb, err := xlsxio.ReadFile(outXLSX)
		if err != nil {
			t.Fatalf("xlsxio.ReadFile: %v", err)
		}
		sh := wb.ActiveSheet()
		if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}).DisplayString(); got != "W1" {
			t.Fatalf("A2 = %q, want W1", got)
		}
		if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 1}).DisplayString(); got != "8" {
			t.Fatalf("B3 = %q, want 8", got)
		}
	})
}

func TestCalcCommand(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := writeSampleFormulaXLSX(t, dir, "calc.xlsx")

	t.Run("cell_plain", func(t *testing.T) {
		code, out, errOut := runCLIForTest("calc", xlsxPath, "--cell", "B1")
		if code != 0 {
			t.Fatalf("calc failed (%d): %s", code, errOut)
		}
		if strings.TrimSpace(out) != "60" {
			t.Fatalf("calc B1 = %q, want 60", out)
		}
	})

	t.Run("cell_json_and_sheet_flag", func(t *testing.T) {
		code, out, errOut := runCLIForTest("calc", xlsxPath, "--sheet", "Summary", "--cell", "b1", "--json")
		if code != 0 {
			t.Fatalf("calc failed (%d): %s", code, errOut)
		}
		var got calcCellOutput
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("json.Unmarshal: %v\nraw=%s", err, out)
		}
		if got.Sheet != "Summary" || got.Cell != "B1" || got.Value != "120" || got.Raw != "=Sheet1!B1*2" {
			t.Fatalf("unexpected calc json: %+v", got)
		}
	})

	t.Run("full_sheet_json", func(t *testing.T) {
		code, out, errOut := runCLIForTest("calc", xlsxPath, "--json")
		if code != 0 {
			t.Fatalf("calc failed (%d): %s", code, errOut)
		}
		var got calcSheetOutput
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if got.Sheet != "Sheet1" || len(got.Rows) != 3 {
			t.Fatalf("unexpected sheet json: %+v", got)
		}
		if got.Rows[0][0] != "10" || got.Rows[0][1] != "60" || got.Rows[2][0] != "30" {
			t.Fatalf("unexpected rows: %+v", got.Rows)
		}
	})

	t.Run("full_sheet_csv", func(t *testing.T) {
		code, out, errOut := runCLIForTest("calc", xlsxPath)
		if code != 0 {
			t.Fatalf("calc failed (%d): %s", code, errOut)
		}
		rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
		if err != nil {
			t.Fatalf("parse csv: %v", err)
		}
		if len(rows) != 3 || rows[0][1] != "60" || rows[1][0] != "20" {
			t.Fatalf("unexpected csv output: %+v", rows)
		}
	})
}

func TestSQLCommand(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := writeMultiSheetJoinXLSX(t, dir, "sales.xlsx")
	query := "SELECT c.name, o.amount FROM orders o JOIN customers c ON o.customer_id = c.id WHERE o.amount > 100"

	t.Run("table", func(t *testing.T) {
		code, out, errOut := runCLIForTest("sql", xlsxPath, query)
		if code != 0 {
			t.Fatalf("sql table failed (%d): %s", code, errOut)
		}
		if !strings.Contains(out, "name") || !strings.Contains(out, "|") || !strings.Contains(out, "-+-") {
			t.Fatalf("expected aligned table, got:\n%s", out)
		}
		if !strings.Contains(out, "Alice") || !strings.Contains(out, "250") || strings.Contains(out, "Bob") {
			t.Fatalf("unexpected filtered rows:\n%s", out)
		}
	})

	t.Run("csv", func(t *testing.T) {
		code, out, errOut := runCLIForTest("sql", xlsxPath, query, "--format", "csv")
		if code != 0 {
			t.Fatalf("sql csv failed (%d): %s", code, errOut)
		}
		rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
		if err != nil {
			t.Fatalf("parse csv: %v", err)
		}
		if len(rows) != 2 || rows[0][0] != "name" || rows[1][0] != "Alice" || rows[1][1] != "250" {
			t.Fatalf("unexpected csv rows: %+v", rows)
		}
	})

	t.Run("json", func(t *testing.T) {
		code, out, errOut := runCLIForTest("sql", xlsxPath, query, "--format", "json")
		if code != 0 {
			t.Fatalf("sql json failed (%d): %s", code, errOut)
		}
		var rows []map[string]string
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatalf("json.Unmarshal: %v\nraw=%s", err, out)
		}
		if len(rows) != 1 || rows[0]["name"] != "Alice" || rows[0]["amount"] != "250" {
			t.Fatalf("unexpected json rows: %+v", rows)
		}
	})
}

func TestErrorHandling(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := writeSampleFormulaXLSX(t, dir, "valid.xlsx")

	cases := []struct {
		name string
		args []string
	}{
		{name: "no_args", args: nil},
		{name: "bad_subcommand", args: []string{"bogus"}},
		{name: "convert_missing_args", args: []string{"convert", xlsxPath}},
		{name: "convert_missing_file", args: []string{"convert", filepath.Join(dir, "nope.xlsx"), filepath.Join(dir, "o.csv")}},
		{name: "convert_bad_ext", args: []string{"convert", xlsxPath, filepath.Join(dir, "o.txt")}},
		{name: "calc_missing_args", args: []string{"calc"}},
		{name: "calc_missing_file", args: []string{"calc", filepath.Join(dir, "nope.xlsx")}},
		{name: "calc_bad_sheet", args: []string{"calc", xlsxPath, "--sheet", "Missing"}},
		{name: "calc_bad_cell", args: []string{"calc", xlsxPath, "--cell", "NOT_A_CELL"}},
		{name: "sql_missing_args", args: []string{"sql", xlsxPath}},
		{name: "sql_bad_format", args: []string{"sql", xlsxPath, "SELECT 1", "--format", "xml"}},
		{name: "sql_missing_file", args: []string{"sql", filepath.Join(dir, "nope.xlsx"), "SELECT 1"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runCLIForTest(tc.args...)
			if code != 1 {
				t.Fatalf("%s exit code = %d, want 1", tc.name, code)
			}
			if strings.TrimSpace(errOut) == "" {
				t.Fatalf("%s expected error output on stderr", tc.name)
			}
		})
	}
}
