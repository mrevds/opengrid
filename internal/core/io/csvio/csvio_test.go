package csvio

import (
	"bytes"
	"strings"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func TestCSVAutoDetectAndRoundTrip(t *testing.T) {
	input := "\xEF\xBB\xBFItem;Price;Qty\nApple;12.5;4\nPear;20;2\n"
	wb, err := Read(strings.NewReader(input), ReadOptions{SheetName: "Products"})
	if err != nil {
		t.Fatalf("Read error: %v", err)
	}
	sh := wb.ActiveSheet()
	if sh.Name != "Products" {
		t.Errorf("sheet name = %q, want Products", sh.Name)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 1}); got != value.Number(12.5) {
		t.Errorf("B2 = %+v, want 12.5", got)
	}

	var out bytes.Buffer
	if err := Write(&out, sh, ','); err != nil {
		t.Fatalf("Write error: %v", err)
	}
	want := "Item,Price,Qty\nApple,12.5,4\nPear,20,2\n"
	if out.String() != want {
		t.Errorf("CSV output =\n%q\nwant:\n%q", out.String(), want)
	}
}

func TestCSVWindows1251AutoDetect(t *testing.T) {
	// "Товар;Цена\nЯблоко;150\n" encoded in Windows-1251.
	cp1251 := []byte{
		0xD2, 0xEE, 0xE2, 0xE0, 0xF0, ';', 0xD6, 0xE5, 0xED, 0xE0, '\n',
		0xDF, 0xE1, 0xEB, 0xEE, 0xEA, 0xEE, ';', '1', '5', '0', '\n',
	}
	wb, err := Read(bytes.NewReader(cp1251), ReadOptions{})
	if err != nil {
		t.Fatalf("Read CP1251 error: %v", err)
	}
	sh := wb.ActiveSheet()
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.String("Товар") {
		t.Errorf("A1 = %+v, want Товар", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}); got != value.String("Яблоко") {
		t.Errorf("A2 = %+v, want Яблоко", got)
	}
}
