package xlsxio

import (
	"reflect"
	"strings"
	"testing"

	"opengrid/internal/core/workbook"
)

func TestDashboardCustomXMLRoundtrip(t *testing.T) {
	plain := workbook.New()
	if hasDashboards(nil) {
		t.Fatal("hasDashboards(nil) = true, want false")
	}
	if hasDashboards(plain) {
		t.Fatal("hasDashboards(plain) = true, want false")
	}
	if raw, ok := buildDashboardCustomXML(plain); ok || raw != nil {
		t.Fatalf("buildDashboardCustomXML(plain) = (%q, %v), want (nil, false)", raw, ok)
	}

	wb := workbook.New()
	wb.Sheets[0].Name = "Sales"
	dash, err := wb.AddSheet("Executive Dashboard")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	dash.IsDashboard = true
	dash.KPICards = []workbook.KPICardSpec{
		{
			ID:             "kpi-rev",
			Title:          `Revenue & "ARR" <Q1>`,
			ValueRef:       "Sales!B10",
			PrevRef:        "Sales!B9",
			SparklineRange: "Sales!B2:B10",
			NumFmt:         "$#,##0.00",
			X:              16.5,
			Y:              24.25,
			Width:          260,
			Height:         128.5,
			Accent:         "#2563EB",
		},
		{
			ID:       "kpi-users",
			Title:    "Active Users",
			ValueRef: "B4",
			X:        300,
			Y:        24.25,
			Width:    220,
			Height:   128.5,
		},
	}

	if !hasDashboards(wb) {
		t.Fatal("hasDashboards(wb) = false, want true")
	}

	xmlBytes, ok := buildDashboardCustomXML(wb)
	if !ok || len(xmlBytes) == 0 {
		t.Fatal("buildDashboardCustomXML(wb) returned false/empty")
	}
	xmlStr := string(xmlBytes)
	if !strings.Contains(xmlStr, `<opengridDashboards xmlns="urn:opengrid:dashboard:v1">`) {
		t.Fatalf("missing root namespace element in:\n%s", xmlStr)
	}

	// Restore onto a fresh workbook with the same sheets.
	restored := workbook.New()
	restored.Sheets[0].Name = "Sales"
	if _, err := restored.AddSheet("Executive Dashboard"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	if err := applyDashboardCustomXML(xmlBytes, restored); err != nil {
		t.Fatalf("applyDashboardCustomXML: %v", err)
	}

	if restored.Sheets[0].IsDashboard || len(restored.Sheets[0].KPICards) != 0 {
		t.Fatalf("plain sheet modified: IsDashboard=%v KPICards=%+v", restored.Sheets[0].IsDashboard, restored.Sheets[0].KPICards)
	}
	gotDash := restored.Sheets[1]
	if !gotDash.IsDashboard {
		t.Fatal("restored dashboard sheet IsDashboard = false, want true")
	}
	if !reflect.DeepEqual(gotDash.KPICards, dash.KPICards) {
		t.Fatalf("restored KPICards mismatch:\ngot:  %+v\nwant: %+v", gotDash.KPICards, dash.KPICards)
	}
}

func TestDashboardCustomXMLSheetResolutionAndErrors(t *testing.T) {
	wb := workbook.New()
	wb.Sheets[0].Name = "Data"
	d, err := wb.AddSheet("KPIs")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	d.IsDashboard = false
	d.KPICards = []workbook.KPICardSpec{
		{
			ID:       "k1",
			Title:    "Margin",
			ValueRef: "Data!C5",
			NumFmt:   "0.0%",
			X:        10,
			Y:        20,
			Width:    180,
			Height:   90,
			Accent:   "#16A34A",
		},
	}

	xmlBytes, ok := buildDashboardCustomXML(wb)
	if !ok {
		t.Fatal("expected buildDashboardCustomXML to succeed when KPICards is non-empty")
	}

	// Reordered sheets should still match by sheet name.
	reordered := workbook.New()
	reordered.Sheets[0].Name = "KPIs"
	if _, err := reordered.AddSheet("Data"); err != nil {
		t.Fatalf("AddSheet: %v", err)
	}
	if err := applyDashboardCustomXML(xmlBytes, reordered); err != nil {
		t.Fatalf("applyDashboardCustomXML(reordered): %v", err)
	}
	if len(reordered.Sheets[0].KPICards) != 1 || reordered.Sheets[0].KPICards[0] != d.KPICards[0] {
		t.Fatalf("reordered KPICards = %+v, want %+v", reordered.Sheets[0].KPICards, d.KPICards)
	}

	// Index-only fallback when name attribute is empty.
	indexOnly := []byte(`<opengridDashboards xmlns="urn:opengrid:dashboard:v1"><sheet index="1" isDashboard="true"><kpiCard id="c2" title="Cost" valueRef="B2" x="1" y="2" width="100" height="50"/></sheet></opengridDashboards>`)
	if err := applyDashboardCustomXML(indexOnly, reordered); err != nil {
		t.Fatalf("applyDashboardCustomXML(indexOnly): %v", err)
	}
	if !reordered.Sheets[1].IsDashboard || len(reordered.Sheets[1].KPICards) != 1 || reordered.Sheets[1].KPICards[0].ID != "c2" {
		t.Fatalf("index-only restore mismatch: %+v", reordered.Sheets[1])
	}

	// Empty payload is a no-op; invalid XML or wrong root/namespace returns an error.
	if err := applyDashboardCustomXML(nil, reordered); err != nil {
		t.Fatalf("empty payload should succeed: %v", err)
	}
	if err := applyDashboardCustomXML([]byte("<broken"), reordered); err == nil {
		t.Fatal("expected error for malformed XML")
	}
	if err := applyDashboardCustomXML([]byte(`<other xmlns="urn:other"/>`), reordered); err == nil {
		t.Fatal("expected error for unexpected root element")
	}
	if err := applyDashboardCustomXML([]byte(`<opengridDashboards xmlns="urn:wrong"/>`), reordered); err == nil {
		t.Fatal("expected error for unexpected namespace")
	}
}
