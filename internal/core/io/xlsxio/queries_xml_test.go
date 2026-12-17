package xlsxio

import (
	"archive/zip"
	"bytes"
	"io"
	"reflect"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestQueriesCustomXMLRoundtrip(t *testing.T) {
	if hasPowerQueries(nil) {
		t.Fatal("hasPowerQueries(nil) = true, want false")
	}
	wb := workbook.New()
	if hasPowerQueries(wb) {
		t.Fatal("hasPowerQueries(empty) = true, want false")
	}
	if _, ok := buildQueriesCustomXML(wb); ok {
		t.Fatal("buildQueriesCustomXML(empty) = true, want false")
	}

	wb.Queries = []workbook.PowerQuery{
		{
			ID:          "pq-1",
			Name:        `Sales & "Margin" <2026>`,
			SourceTable: "SalesTable",
			TargetSheet: "Summary",
			Steps: []workbook.QueryStep{
				{Kind: "filter", Column: "Region", Operator: "!=", Value: "East & West"},
				{Kind: "computed_col", NewCol: "Margin", Expr: "(Revenue - Cost) * 1.1"},
				{Kind: "join", RightSheet: "Targets", LeftKey: "Region", RightKey: "RegionID", JoinType: "left"},
				{Kind: "group", GroupCol: "Region", AggCol: "Margin", AggFunc: "SUM", NewCol: "TotalMargin"},
				{Kind: "sort", Column: "TotalMargin", Desc: true},
				{Kind: "column_types", Column: "TotalMargin", Value: "number"},
			},
		},
		{
			ID:          "pq-2",
			Name:        "Wide Unpivot",
			SourceSheet: "Sheet1",
			SourceRange: "A1:E20",
			Steps: []workbook.QueryStep{
				{Kind: "select_cols", Columns: []string{"City, State", "Jan", "Feb"}},
				{Kind: "dedup", Columns: []string{"City, State"}},
				{Kind: "unpivot", IDCols: 1},
			},
		},
	}

	if !hasPowerQueries(wb) {
		t.Fatal("hasPowerQueries = false, want true")
	}

	raw, ok := buildQueriesCustomXML(wb)
	if !ok {
		t.Fatal("buildQueriesCustomXML = false, want true")
	}
	if !strings.Contains(string(raw), `<opengridQueries xmlns="urn:opengrid:queries:v1">`) {
		t.Fatalf("unexpected root XML:\n%s", string(raw))
	}

	got, err := parseQueriesCustomXML(raw)
	if err != nil {
		t.Fatalf("parseQueriesCustomXML: %v", err)
	}
	if !reflect.DeepEqual(got, wb.Queries) {
		t.Fatalf("roundtrip mismatch:\ngot:  %+v\nwant: %+v", got, wb.Queries)
	}
}

func TestParseQueriesCustomXMLErrors(t *testing.T) {
	if got, err := parseQueriesCustomXML([]byte("   ")); err != nil || got != nil {
		t.Fatalf("empty xml: got (%v, %v), want (nil, nil)", got, err)
	}
	if _, err := parseQueriesCustomXML([]byte("<opengridQueries><broken>")); err == nil {
		t.Fatal("expected error for malformed XML")
	}
	if _, err := parseQueriesCustomXML([]byte(`<opengridQueries xmlns="urn:other:ns"/>`)); err == nil {
		t.Fatal("expected error for unexpected namespace")
	}
}

func TestQueriesPackagePatchAndZipReadRoundtrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("Item"))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Widget"))
	wb.Queries = []workbook.PowerQuery{
		{
			ID:          "q1",
			Name:        "Active Items",
			SourceSheet: sh.ID,
			Steps: []workbook.QueryStep{
				{Kind: "filter", Column: "Item", Operator: "not_empty"},
			},
		},
	}

	var baseBuf bytes.Buffer
	if err := Write(&baseBuf, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}

	// Apply buildQueriesPackagePatch to the generated zip (same mechanics as datatable.go patchSheetExtras).
	patch := buildQueriesPackagePatch(wb)
	if len(patch.extraFiles[queriesXMLPath]) == 0 || patch.contentTypeOvds == "" || patch.workbookRelEntry == "" {
		t.Fatalf("incomplete package patch: %+v", patch)
	}

	zr, err := zip.NewReader(bytes.NewReader(baseBuf.Bytes()), int64(baseBuf.Len()))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}

	var patchedBuf bytes.Buffer
	zw := zip.NewWriter(&patchedBuf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		switch f.Name {
		case "[Content_Types].xml":
			raw = injectXMLBeforeClosing(raw, "</Types>", patch.contentTypeOvds)
		case "xl/_rels/workbook.xml.rels":
			raw = injectXMLBeforeClosing(raw, "</Relationships>", patch.workbookRelEntry)
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatalf("create %s: %v", f.Name, err)
		}
		if _, err := w.Write(raw); err != nil {
			t.Fatalf("write %s: %v", f.Name, err)
		}
	}
	for name, data := range patch.extraFiles {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create extra %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("write extra %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zw.Close: %v", err)
	}

	// Verify Read decodes customXml/opengrid_queries.xml directly into reopened.Queries
	// without keeping stale XML in PreservedParts.
	reopened, err := Read(bytes.NewReader(patchedBuf.Bytes()))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if _, stale := reopened.PreservedParts[queriesXMLPath]; stale {
		t.Fatalf("did not expect stale %s in PreservedParts", queriesXMLPath)
	}
	if !reflect.DeepEqual(reopened.Queries, wb.Queries) {
		t.Fatalf("reopened Queries mismatch:\ngot:  %+v\nwant: %+v", reopened.Queries, wb.Queries)
	}
}
