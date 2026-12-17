package app

import (
	"path/filepath"
	"testing"

	"opengrid/internal/core/coord"
)

func TestWave8_AppOpenSaveODSAndXLSM(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t)
	sid := a.GetWorkbookMeta().ActiveSheetID

	_, _ = a.SetCellInput(sid, 0, 0, "Item")
	_, _ = a.SetCellInput(sid, 0, 1, "Amount")
	_, _ = a.SetCellInput(sid, 1, 0, "Service 1")
	_, _ = a.SetCellInput(sid, 1, 1, "1200")
	_, _ = a.SetCellInput(sid, 2, 0, "Service 2")
	_, _ = a.SetCellInput(sid, 2, 1, "800")
	_, _ = a.SetCellInput(sid, 3, 0, "Total")
	_, _ = a.SetCellInput(sid, 3, 1, "=SUM(B2:B3)")

	// 1. Save as .ods and reopen in a fresh App
	odsPath := filepath.Join(dir, "report.ods")
	if _, err := a.SaveFile(odsPath); err != nil {
		t.Fatalf("SaveFile(.ods): %v", err)
	}
	b := newTestApp(t)
	if _, err := b.OpenFile(odsPath); err != nil {
		t.Fatalf("OpenFile(.ods): %v", err)
	}
	bsh := b.wb.ActiveSheet()
	if got := bsh.ValueAt(coord.CellRef{Row: 3, Col: 1}).Num; got != 2000 {
		t.Fatalf(".ods reopened SUM expected 2000, got %.2f", got)
	}

	// 2. Save as .xlsm with synthetic macro payload and reopen
	a.wb.IsMacroEnabled = true
	a.wb.PreservedParts = map[string][]byte{
		"xl/vbaProject.bin": []byte("FAKE-VBA-BIN-PAYLOAD"),
	}
	xlsmPath := filepath.Join(dir, "macros.xlsm")
	if _, err := a.SaveFile(xlsmPath); err != nil {
		t.Fatalf("SaveFile(.xlsm): %v", err)
	}
	c := newTestApp(t)
	if _, err := c.OpenFile(xlsmPath); err != nil {
		t.Fatalf("OpenFile(.xlsm): %v", err)
	}
	if !c.wb.IsMacroEnabled || string(c.wb.PreservedParts["xl/vbaProject.bin"]) != "FAKE-VBA-BIN-PAYLOAD" {
		t.Fatalf(".xlsm macro payload was not preserved through App OpenFile/SaveFile")
	}
}
