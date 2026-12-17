package xlsxio

import (
	"bytes"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestRichTextRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	ref := coord.CellRef{Row: 0, Col: 0}
	const text = "Красный синий"
	sh.Grid.SetValue(ref, value.String(text))
	sh.SetRichText(ref, workbook.RichText{
		{Text: "Красный ", Font: &style.Font{Bold: true, Color: "#FF0000", Family: "Calibri", Size: 12}},
		{Text: "синий", Font: &style.Font{Italic: true, Color: "#0000FF", Underline: true, UnderlineStyle: style.UnderlineSingle}},
	})

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	gsh := got.Sheets[0]
	if v := gsh.ValueAt(ref).DisplayString(); v != text {
		t.Fatalf("plain text lost: %q", v)
	}
	runs := gsh.RichTextAt(ref, text)
	if len(runs) != 2 {
		t.Fatalf("expected 2 rich runs, got %d: %+v", len(runs), runs)
	}
	if runs[0].Text != "Красный " || runs[0].Font == nil || !runs[0].Font.Bold || runs[0].Font.Color != "#FF0000" {
		t.Fatalf("first run lost formatting: %+v", runs[0])
	}
	if runs[1].Text != "синий" || runs[1].Font == nil || !runs[1].Font.Italic || runs[1].Font.Color != "#0000FF" || !runs[1].Font.Underline {
		t.Fatalf("second run lost formatting: %+v", runs[1])
	}
}

func TestRichTextIgnoredAfterValueEdit(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	ref := coord.CellRef{Row: 0, Col: 0}
	sh.Grid.SetValue(ref, value.String("Новый текст"))
	sh.SetRichText(ref, workbook.RichText{
		{Text: "Старый", Font: &style.Font{Bold: true}},
		{Text: " текст"},
	})
	if runs := sh.RichTextAt(ref, sh.ValueAt(ref).DisplayString()); runs != nil {
		t.Fatalf("stale rich runs must not apply to an edited cell: %+v", runs)
	}
}

func TestRichTextShiftWithInsertedRow(t *testing.T) {
	sh := workbook.NewSheet("s", "S")
	ref := coord.CellRef{Row: 2, Col: 0}
	sh.Grid.SetValue(ref, value.String("Aкрасный"))
	sh.SetRichText(ref, workbook.RichText{
		{Text: "A", Font: &style.Font{Bold: true}},
		{Text: "красный"},
	})
	sh.ShiftMetadata(false, 0, 1)
	shifted := coord.CellRef{Row: 3, Col: 0}
	if runs := sh.RichTextAt(shifted, "Aкрасный"); len(runs) != 2 {
		t.Fatalf("rich text did not follow inserted row: %+v (map=%+v)", runs, sh.RichTexts)
	}
}
