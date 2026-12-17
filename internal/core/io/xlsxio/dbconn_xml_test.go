package xlsxio

import (
	"reflect"
	"strings"
	"testing"

	"opengrid/internal/core/workbook"
)

func TestDBConnsCustomXMLRoundtrip(t *testing.T) {
	if hasDBConnections(nil) {
		t.Fatal("hasDBConnections(nil) = true, want false")
	}
	empty := workbook.New()
	if hasDBConnections(empty) {
		t.Fatal("hasDBConnections(empty) = true, want false")
	}
	if raw, ok := buildDBConnsCustomXML(empty); ok || raw != nil {
		t.Fatalf("buildDBConnsCustomXML(empty) = (%q, %v), want (nil, false)", raw, ok)
	}

	wb := workbook.New()
	wb.DBConnections = []workbook.DBConnectionSpec{
		{
			ID:          "db-1",
			Name:        `Prod & "Analytics" <CH>`,
			Driver:      "clickhouse",
			Host:        "ch.internal",
			Port:        8443,
			Database:    "warehouse",
			Username:    "bi_reader",
			SSLMode:     "require",
			TargetSheet: "CH_Sales",
			SavedQuery:  "SELECT region, sum(amount) AS total\nFROM sales\nWHERE amount > 0 AND name <> '<test>'\nGROUP BY region",
		},
		{
			ID:         "db-2",
			Name:       "Local SQLite",
			Driver:     "sqlite",
			FilePath:   "/data/archive.sqlite",
			SavedQuery: "SELECT id, title FROM items ORDER BY id",
		},
	}

	if !hasDBConnections(wb) {
		t.Fatal("hasDBConnections(wb) = false, want true")
	}

	raw, ok := buildDBConnsCustomXML(wb)
	if !ok || len(raw) == 0 {
		t.Fatal("buildDBConnsCustomXML(wb) returned false/empty")
	}
	xmlStr := string(raw)
	if !strings.Contains(xmlStr, `<opengridDBConnections xmlns="urn:opengrid:dbconns:v1">`) {
		t.Fatalf("missing root element/namespace in:\n%s", xmlStr)
	}
	if strings.Contains(strings.ToLower(xmlStr), "password") {
		t.Fatalf("did not expect any password field in serialized XML:\n%s", xmlStr)
	}

	restored := workbook.New()
	if err := applyDBConnsCustomXML(raw, restored); err != nil {
		t.Fatalf("applyDBConnsCustomXML: %v", err)
	}
	if !reflect.DeepEqual(restored.DBConnections, wb.DBConnections) {
		t.Fatalf("roundtrip mismatch:\ngot:  %+v\nwant: %+v", restored.DBConnections, wb.DBConnections)
	}
}

func TestDBConnsCustomXMLErrors(t *testing.T) {
	wb := workbook.New()
	if err := applyDBConnsCustomXML(nil, wb); err != nil {
		t.Fatalf("empty payload should succeed: %v", err)
	}
	if err := applyDBConnsCustomXML([]byte("   "), wb); err != nil {
		t.Fatalf("whitespace payload should succeed: %v", err)
	}
	if err := applyDBConnsCustomXML([]byte("<opengridDBConnections><broken"), wb); err == nil {
		t.Fatal("expected error for malformed XML")
	}
	if err := applyDBConnsCustomXML([]byte(`<other xmlns="urn:opengrid:dbconns:v1"/>`), wb); err == nil {
		t.Fatal("expected error for unexpected root element")
	}
	if err := applyDBConnsCustomXML([]byte(`<opengridDBConnections xmlns="urn:wrong:ns"/>`), wb); err == nil {
		t.Fatal("expected error for unexpected namespace")
	}
}
