package dataio

import (
	"testing"

	"golang.org/x/text/encoding/charmap"

	"opengrid/internal/core/value"
)

func headers(t Table) []string { return t.Headers }

func TestParseJSONNestedArrayKeepsOrderAndTypes(t *testing.T) {
	raw := []byte(`{"meta":{"page":1},"data":{"items":[
		{"id":1,"name":"Альфа","inn":"0012345678","price":12.5,"active":true,"tags":["a","b"],"addr":{"city":"Бета","zip":"01001"},"day":"2026-03-01"},
		{"id":2,"name":"Гамма","price":null,"extra":"x"}
	]}}`)
	tb, err := ParseJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "name", "inn", "price", "active", "tags", "addr.city", "addr.zip", "day", "extra"}
	got := headers(tb)
	if len(got) != len(want) {
		t.Fatalf("headers %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("headers %v, want %v", got, want)
		}
	}
	if tb.Path != "data.items" || len(tb.Rows) != 2 {
		t.Fatalf("path %q rows %d", tb.Path, len(tb.Rows))
	}
	r := tb.Rows[0]
	if r[0].Num != 1 || r[2].Kind != value.KindString || r[2].Str != "0012345678" || r[3].Num != 12.5 {
		t.Fatalf("row %+v", r)
	}
	if r[4].Kind != value.KindBool || r[5].Str != "a; b" || r[7].Str != "01001" || r[8].Kind != value.KindNumber {
		t.Fatalf("row %+v", r)
	}
	if !tb.DateCols[8] || tb.DateCols[0] {
		t.Fatalf("date cols %v", tb.DateCols)
	}
	if !tb.Rows[1][3].IsEmpty() || tb.Rows[1][9].Str != "x" || !tb.Rows[0][9].IsEmpty() {
		t.Fatalf("row 2 %+v", tb.Rows[1])
	}
}

func TestParseJSONLinesAndErrors(t *testing.T) {
	tb, err := ParseJSON([]byte("{\"a\":1}\n{\"a\":2,\"b\":\"x\"}\n"))
	if err != nil || len(tb.Rows) != 2 || len(tb.Headers) != 2 || tb.Rows[1][0].Num != 2 {
		t.Fatalf("jsonl %+v %v", tb, err)
	}
	if _, err := ParseJSON([]byte("{oops")); err == nil {
		t.Fatal("bad JSON must fail")
	}
	if _, err := ParseJSON([]byte(`[1,2,3]`)); err != nil {
		t.Fatalf("array of numbers: %v", err)
	}
}

func TestParseXMLRepeatedElement(t *testing.T) {
	body := `<?xml version="1.0" encoding="windows-1251"?>
<catalog version="2">
  <info><title>Каталог</title></info>
  <book id="b1"><title>Альфа</title><price>10.50</price><code>007</code><author>Бета</author><author>Гамма</author></book>
  <book id="b2"><title>Дельта</title><price>3</price></book>
</catalog>`
	raw, err := charmap.Windows1251.NewEncoder().Bytes([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	tb, err := ParseXML(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Path != "catalog/book" || len(tb.Rows) != 2 {
		t.Fatalf("path %q rows %d", tb.Path, len(tb.Rows))
	}
	want := []string{"@id", "title", "price", "code", "author"}
	for i, h := range want {
		if tb.Headers[i] != h {
			t.Fatalf("headers %v", tb.Headers)
		}
	}
	r := tb.Rows[0]
	if r[1].Str != "Альфа" || r[2].Num != 10.5 || r[3].Str != "007" || r[4].Str != "Бета; Гамма" {
		t.Fatalf("row %+v", r)
	}
	if _, err := ParseXML([]byte("<a><b>")); err == nil {
		t.Fatal("broken XML must fail")
	}
}
