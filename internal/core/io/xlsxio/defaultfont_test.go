package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

func TestDefaultFontRoundTrip(t *testing.T) {
	for _, f := range []style.Font{{Family: "Arial", Size: 10}, {Family: "Times New Roman", Size: 12.5}, {Family: "Calibri", Size: 11}} {
		wb := workbook.New()
		wb.DefaultFont = f
		var buf bytes.Buffer
		if err := Write(&buf, wb); err != nil {
			t.Fatal(err)
		}
		got, err := Read(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if got.DefaultFont != f {
			t.Fatalf("default font after round-trip = %+v, want %+v", got.DefaultFont, f)
		}
	}
}

func TestDocPropsRoundTrip(t *testing.T) {
	wb := workbook.New()
	wb.Author = "Альфа"
	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got.Creator != "Альфа" || got.LastModifiedBy != "Альфа" {
		t.Fatalf("creator=%q lastModifiedBy=%q", got.Creator, got.LastModifiedBy)
	}
}
