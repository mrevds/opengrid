package app

import (
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/printio"
	"opengrid/internal/core/workbook"
)

func TestPageSetupUndoShiftAndPrint(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := ledger(t, a)
	area := coord.RangeRef{End: coord.CellRef{Row: 6, Col: 3}}
	ps := workbook.PageSetup{Paper: "A4", PrintArea: &area, TitleRows: &[2]int32{0, 0}, RowBreaks: []int32{4, 4, 0}, PrintHeadings: true}
	if _, err := a.SetPageSetup(sid, ps); err != nil {
		t.Fatal(err)
	}
	got, _ := a.GetPageSetup(sid)
	if !got.Custom || len(got.RowBreaks) != 1 || got.RowBreaks[0] != 4 {
		t.Fatalf("breaks must be cleaned (dedupe, drop row 0): %+v", got.RowBreaks)
	}

	// Inserting two rows above the break moves the break, the print area and keeps the title row.
	if _, err := a.InsertRows(sid, 2, 2); err != nil {
		t.Fatal(err)
	}
	got, _ = a.GetPageSetup(sid)
	if got.RowBreaks[0] != 6 || got.PrintArea.End.Row != 8 || got.TitleRows[0] != 0 {
		t.Fatalf("after insert: breaks %v area %v titles %v", got.RowBreaks, got.PrintArea, got.TitleRows)
	}
	_, _ = a.Undo() // insert
	_, _ = a.Undo() // page setup
	got, _ = a.GetPageSetup(sid)
	if got.Custom || got.PrintArea != nil {
		t.Fatalf("undo must restore defaults: %+v", got)
	}
	_, _ = a.Redo()
	_, _ = a.Redo()

	if _, err := a.SetPageSetup(sid, workbook.PageSetup{Scale: 5}); err == nil {
		t.Fatal("5% scale must be refused")
	}
	if _, err := a.SetPageSetup(sid, workbook.PageSetup{Paper: "B9"}); err == nil {
		t.Fatal("unknown paper must be refused")
	}

	html, err := a.ExportPrintHTMLWithOptions(sid, printio.PrintOptions{ShowGridlines: true, RepeatHeaderRow: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(html, "<table>") != 2 {
		t.Fatalf("a manual break must start a second page table, got %d tables", strings.Count(html, "<table>"))
	}
	if strings.Count(html, "<thead>") != 2 || !strings.Contains(html, `<th class="og-hd">A</th>`) {
		t.Fatal("title row and headings must repeat on each page")
	}
	if !strings.Contains(html, "size: A4 portrait") {
		t.Fatal("paper and orientation must reach @page")
	}
	html, _ = a.ExportPrintHTMLWithOptions(sid, printio.PrintOptions{Landscape: true, FitToPageWidth: true})
	if !strings.Contains(html, "size: A4 landscape") {
		t.Fatal("the preview dialog's orientation wins")
	}
}

func TestSubtotalsApplyAndRemove(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	rows := [][]string{
		{"Party", "Amount", "Qty"},
		{"Alpha", "100", "1"},
		{"Alpha", "-40", "2"},
		{"Beta", "250", "3"},
		{"Gamma", "30", "4"},
		{"Gamma", "70", "5"},
	}
	for r, row := range rows {
		for c, v := range row {
			_, _ = a.SetCellInput(sid, int32(r), int32(c), v)
		}
	}
	fields, err := a.SubtotalFields(sid, 0, 0, 5, 2)
	if err != nil || len(fields) != 3 || !fields[1].Numeric || fields[0].Numeric {
		t.Fatalf("fields %+v %v", fields, err)
	}
	if _, err := a.ApplySubtotals(sid, 0, 0, 5, 2, 0, "SUM", []int32{1}); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(sid)
	at := func(r, c int32) string { return sh.ValueAt(coord.CellRef{Row: r, Col: c}).DisplayString() }
	// Alpha 100, -40, "Alpha Total" 60, Beta 250, "Beta Total" 250, Gamma 30, 70, "Gamma Total" 100, "Grand Total" 410
	want := map[int32][2]string{3: {"Alpha Total", "60"}, 5: {"Beta Total", "250"}, 8: {"Gamma Total", "100"}, 9: {"Grand Total", "410"}}
	for r, w := range want {
		if at(r, 0) != w[0] || at(r, 1) != w[1] {
			t.Fatalf("row %d = %q %q, want %v", r+1, at(r, 0), at(r, 1), w)
		}
	}
	if len(sh.RowGroups) != 4 {
		t.Fatalf("outline groups = %+v", sh.RowGroups)
	}
	if _, err := a.RemoveSubtotals(sid, 0, 0, 9, 2); err != nil {
		t.Fatal(err)
	}
	if at(3, 0) != "Beta" || at(5, 1) != "70" || at(6, 0) != "" || len(sh.RowGroups) != 0 {
		t.Fatalf("after remove: %q %q %q groups %v", at(3, 0), at(5, 1), at(6, 0), sh.RowGroups)
	}
	_, _ = a.Undo()
	if at(9, 0) != "Grand Total" {
		t.Fatal("undo of remove must bring subtotals back")
	}
	_, _ = a.Undo()
	if at(3, 0) != "Beta" || at(6, 0) != "" || len(sh.RowGroups) != 0 {
		t.Fatalf("undo of apply must restore the table: row4=%q row7=%q", at(3, 0), at(6, 0))
	}
}
