package app

import (
	"strings"
	"testing"

	"opengrid/internal/app/dto"
)

func TestEmbeddedPivotsExistingWorksheet(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.wb.ActiveSheetID
	data := [][]string{{"Dept", "Sales"}, {"A", "10"}, {"B", "20"}, {"A", "30"}}
	for r, row := range data {
		for c, v := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), v); err != nil {
				t.Fatal(err)
			}
		}
	}
	req := dto.PivotRequest{SourceSheetID: sid, R1: 0, C1: 0, R2: 3, C2: 1, RowFieldCol: 0,
		SubRowFieldCol: -1, ColFieldCol: -1, ValueFieldCol: 1, FilterFieldCol: -1, Agg: "SUM"}

	if _, err := a.CreatePivotAt(req, sid, 0, 4); err != nil {
		t.Fatalf("CreatePivotAt: %v", err)
	}
	if len(a.wb.Sheets) != 1 {
		t.Fatalf("existing-worksheet pivot must not add a sheet, got %d", len(a.wb.Sheets))
	}
	raw := func(r, c int32) string { s, _ := a.GetCellRaw(sid, r, c); return s }
	if raw(1, 4) != "A" || raw(1, 5) != "40" {
		t.Fatalf("unexpected pivot output: %q %q", raw(1, 4), raw(1, 5))
	}
	if !a.EmbeddedPivotAt(sid, 1, 4) || a.EmbeddedPivotAt(sid, 1, 0) {
		t.Fatal("EmbeddedPivotAt wrong")
	}
	// overlap rejected
	if _, err := a.CreatePivotAt(req, sid, 1, 5); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("expected overlap error, got %v", err)
	}
	// second pivot on the same sheet
	req2 := req
	req2.Agg = "COUNT"
	if _, err := a.CreatePivotAt(req2, sid, 10, 4); err != nil {
		t.Fatalf("second pivot: %v", err)
	}
	if len(a.wb.ActiveSheet().EmbeddedPivots) != 2 {
		t.Fatal("want 2 pivots")
	}
	// change source, refresh
	if _, err := a.SetCellInput(sid, 2, 1, "100"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RefreshEmbeddedPivots(sid); err != nil {
		t.Fatal(err)
	}
	if raw(2, 5) != "100" {
		t.Fatalf("refresh did not update, got %q", raw(2, 5))
	}
	// undo refresh, then undo second create, then first create
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if raw(2, 5) != "20" {
		t.Fatalf("undo refresh: %q", raw(2, 5))
	}
	if _, err := a.Redo(); err != nil {
		t.Fatal(err)
	}
	if raw(2, 5) != "100" {
		t.Fatalf("redo refresh: %q", raw(2, 5))
	}
	for i := 0; i < 4; i++ {
		if _, err := a.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if raw(1, 4) != "" || len(a.wb.ActiveSheet().EmbeddedPivots) != 0 {
		t.Fatalf("pivots not removed by undo: %q", raw(1, 4))
	}
}

func TestDefinedNameKeepsCase(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	if _, err := a.DefineName("TaxRate", "0.2"); err != nil {
		t.Fatal(err)
	}
	got := a.ListNames()
	if len(got) != 1 || got[0].Name != "TaxRate" {
		t.Fatalf("name spelling lost: %+v", got)
	}
	if v, ok := a.wb.ResolveName("taxrate"); !ok || v != "0.2" {
		t.Fatal("case-insensitive lookup broken")
	}
}
