package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestWave4_CSVImportWizard_NewSheetActiveCellUndoAndXLSXRoundtrip(t *testing.T) {
	dir := t.TempDir()
	csvText := "Отчёт по контрагентам\r\n" +
		"Компания;ИНН;Счёт;Лишнее;Дата;Сумма\r\n" +
		"ООО Альфа;0077012345;40702810900000012345;xxx;15.03.2025;12 345,67\r\n" +
		"ООО Бета;044525225;40702810100000098765;yyy;20.03.2025;999,50\r\n"

	cp1251, err := charmap.Windows1251.NewEncoder().Bytes([]byte(csvText))
	if err != nil {
		t.Fatal(err)
	}
	csvPath := filepath.Join(dir, "Платежи_2025.csv")
	if err := os.WriteFile(csvPath, cp1251, 0o644); err != nil {
		t.Fatal(err)
	}

	a := New(testEnv{dir: dir}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// 1. Preview without mutating workbook.
	prev, err := a.PreviewCSVFile(dto.CSVWizardOptions{
		Path:      csvPath,
		Encoding:  "auto",
		Delimiter: "auto",
		SkipRows:  1,
		HasHeader: true,
	})
	if err != nil {
		t.Fatalf("PreviewCSVFile: %v", err)
	}
	if prev.DetectedEncoding != "windows-1251" || prev.DetectedDelimiter != ";" {
		t.Fatalf("detected enc=%q delim=%q", prev.DetectedEncoding, prev.DetectedDelimiter)
	}
	if prev.TotalRows != 3 || prev.NumCols != 6 {
		t.Fatalf("rows=%d cols=%d", prev.TotalRows, prev.NumCols)
	}
	if prev.SuggestedTypes[1] != "text" || prev.SuggestedTypes[2] != "text" {
		t.Fatalf("expected text suggestion for INN and account, got %v", prev.SuggestedTypes)
	}
	if len(a.wb.Sheets) != 1 {
		t.Fatalf("preview modified workbook sheets: %d", len(a.wb.Sheets))
	}

	// 2. Import into a new sheet, skipping column 3.
	impOpts := dto.CSVWizardOptions{
		Path:        csvPath,
		Encoding:    "windows-1251",
		Delimiter:   ";",
		SkipRows:    1,
		DecimalSep:  ",",
		HasHeader:   true,
		ColumnTypes: []string{"text", "text", "text", "skip", "date", "number"},
		Destination: "newSheet",
	}
	imp, err := a.ImportCSVWithOptions(sid, impOpts)
	if err != nil {
		t.Fatalf("ImportCSVWithOptions newSheet: %v", err)
	}
	if imp.RowsImported != 3 || imp.ColsImported != 5 || imp.SheetName != "Платежи_2025" {
		t.Fatalf("unexpected import response: %+v", imp)
	}
	newSh, err := a.wb.SheetByName("Платежи_2025")
	if err != nil {
		t.Fatalf("imported sheet missing: %v", err)
	}
	innCell := newSh.ValueAt(coord.CellRef{Row: 1, Col: 1})
	accCell := newSh.ValueAt(coord.CellRef{Row: 1, Col: 2})
	sumCell := newSh.ValueAt(coord.CellRef{Row: 1, Col: 4})
	if innCell != value.String("0077012345") {
		t.Fatalf("INN = %+v, want string 0077012345", innCell)
	}
	if accCell != value.String("40702810900000012345") {
		t.Fatalf("Account = %+v, want exact 20-digit string", accCell)
	}
	if sumCell.Kind != value.KindNumber || math.Abs(sumCell.Num-12345.67) > 1e-9 {
		t.Fatalf("Sum = %+v, want 12345.67", sumCell)
	}
	if fmtCode := a.wb.Styles.Get(newSh.Grid.GetRecord(coord.CellRef{Row: 1, Col: 1}).StyleID).NumFmt; fmtCode != "@" {
		t.Fatalf("INN NumFmt = %q, want '@'", fmtCode)
	}

	// 3. Save to .xlsx and reopen: leading zeros & 20-digit account stay exact strings!
	xlsxPath := filepath.Join(dir, "imported.xlsx")
	if _, err := a.SaveFile(xlsxPath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	reopened := New(testEnv{dir: dir}, nil, "")
	if _, err := reopened.OpenFile(xlsxPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	reSh, err := reopened.wb.SheetByName("Платежи_2025")
	if err != nil {
		t.Fatalf("reopened sheet missing: %v", err)
	}
	if got := reSh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got != value.String("0077012345") {
		t.Fatalf("reopened INN = %+v, want string 0077012345", got)
	}
	if got := reSh.ValueAt(coord.CellRef{Row: 1, Col: 2}); got != value.String("40702810900000012345") {
		t.Fatalf("reopened Account = %+v, want exact 20-digit string", got)
	}

	// 4. Single Undo removes imported sheet; Redo brings it back.
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 1 {
		t.Fatalf("after undo newSheet: %d sheets", len(a.wb.Sheets))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatal(err)
	}
	if len(a.wb.Sheets) != 2 {
		t.Fatalf("after redo newSheet: %d sheets", len(a.wb.Sheets))
	}

	// 5. Import into activeCell (C3 = row 2, col 2) on original sheet, then Undo in one step.
	impOpts.Destination = "activeCell"
	impOpts.StartRow = 2
	impOpts.StartCol = 2
	if _, err := a.ImportCSVWithOptions(sid, impOpts); err != nil {
		t.Fatalf("ImportCSVWithOptions activeCell: %v", err)
	}
	origSh, _ := a.wb.SheetByID(sid)
	if got := origSh.ValueAt(coord.CellRef{Row: 3, Col: 3}); got != value.String("0077012345") {
		t.Fatalf("activeCell INN at D4 = %+v, want string 0077012345", got)
	}
	if fmtCode := a.wb.Styles.Get(origSh.Grid.GetRecord(coord.CellRef{Row: 3, Col: 3}).StyleID).NumFmt; fmtCode != "@" {
		t.Fatalf("activeCell INN NumFmt = %q, want '@'", fmtCode)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := origSh.ValueAt(coord.CellRef{Row: 3, Col: 3}); !got.IsEmpty() {
		t.Fatalf("after undo activeCell import: D4 = %+v, want empty", got)
	}

	// 6. Protected sheet blocks activeCell import.
	if _, err := a.SetSheetProtected(sid, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ImportCSVWithOptions(sid, impOpts); err == nil {
		t.Fatal("expected sheet protection error on activeCell CSV import")
	}
}
