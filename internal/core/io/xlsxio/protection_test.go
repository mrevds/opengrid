package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/workbook"
)

func TestSheetProtectionRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	sh.Protected = true
	sh.Protection = workbook.SheetProtection{AllowSort: true, AllowInsertRows: true, AllowFormatCells: true, NoSelectLocked: true}
	sh.Protection.SetPassword("test")

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	wb2, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	got := wb2.Sheets[0]
	if !got.Protected {
		t.Fatal("protection lost")
	}
	p := got.Protection
	if !p.AllowSort || !p.AllowInsertRows || !p.AllowFormatCells || p.AllowDeleteRows || !p.NoSelectLocked || p.NoSelectUnlocked {
		t.Errorf("flags: %+v", p)
	}
	if !p.CheckPassword("test") || p.CheckPassword("nope") {
		t.Errorf("password lost: %+v", p)
	}
}
