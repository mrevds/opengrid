package xlsxio

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestThemeColorsRoundTrip(t *testing.T) {
	wb := workbook.New()
	wb.Theme, _ = workbook.FindTheme("office")
	sh := wb.Sheets[0]

	// accent1 (theme slot 5) with a negative tint for the font; dk1 (slot 2) tinted for the fill.
	fontTint := -0.25
	fontRGB := "#" + strings.TrimPrefix(excelize.ThemeColor("4472C4", fontTint), "FF")
	fillTint := 0.4
	fillRGB := "#" + strings.TrimPrefix(excelize.ThemeColor("000000", fillTint), "FF")
	borderTint := 0.6
	borderRGB := "#" + strings.TrimPrefix(excelize.ThemeColor("ED7D31", borderTint), "FF")

	sid := wb.Styles.Intern(style.Style{
		Font: style.Font{
			Family: "Calibri",
			Size:   11,
			Color:  strings.ToUpper(fontRGB),
			Theme:  style.ThemeColor{Slot: 5, Tint: fontTint},
		},
		FillColor: strings.ToUpper(fillRGB),
		FillTheme: style.ThemeColor{Slot: 2, Tint: fillTint},
		Borders: style.Borders{
			Top: style.BorderSide{Line: style.BorderThin, Color: strings.ToUpper(borderRGB), Theme: style.ThemeColor{Slot: 6, Tint: borderTint}},
		},
	})
	ref := coord.CellRef{Row: 0, Col: 0}
	rec := sh.Grid.GetRecord(ref)
	rec.StyleID = sid
	sh.Grid.SetValue(ref, value.String("Тема"))
	sh.Grid.SetRecord(ref, rec)

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}

	// The saved styles must reference the theme palette, not a frozen RGB colour.
	styles := readZipEntryString(t, buf.Bytes(), "xl/styles.xml")
	if !strings.Contains(styles, `theme="4" tint="-0.25"`) {
		t.Fatalf("font theme+tint not preserved in styles.xml: %s", styles)
	}
	if !strings.Contains(styles, `theme="1" tint="0.4"`) {
		t.Fatalf("fill theme+tint not preserved in styles.xml: %s", styles)
	}
	if !strings.Contains(styles, `theme="5" tint="0.6"`) {
		t.Fatalf("border theme+tint not preserved in styles.xml: %s", styles)
	}

	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	st := got.Styles.Get(got.Sheets[0].Grid.GetRecord(ref).StyleID)
	if st.Font.Theme != (style.ThemeColor{Slot: 5, Tint: fontTint}) {
		t.Fatalf("font theme lost: %+v", st.Font.Theme)
	}
	if !strings.EqualFold(st.Font.Color, fontRGB) {
		t.Fatalf("font resolved colour mismatch on reload: %q want %q", st.Font.Color, fontRGB)
	}
	if st.FillTheme != (style.ThemeColor{Slot: 2, Tint: fillTint}) {
		t.Fatalf("fill theme lost: %+v", st.FillTheme)
	}
	if !strings.EqualFold(st.FillColor, fillRGB) {
		t.Fatalf("fill resolved colour mismatch on reload: %q want %q", st.FillColor, fillRGB)
	}
	if st.Borders.Top.Theme != (style.ThemeColor{Slot: 6, Tint: borderTint}) {
		t.Fatalf("border theme lost: %+v", st.Borders.Top.Theme)
	}
	if !strings.EqualFold(st.Borders.Top.Color, borderRGB) {
		t.Fatalf("border resolved colour mismatch on reload: %q want %q", st.Borders.Top.Color, borderRGB)
	}
}

func TestThemedFillPatchHandlesBothTagForms(t *testing.T) {
	wb := workbook.New()
	wb.Styles.Intern(style.Style{FillColor: "666666", FillTheme: style.ThemeColor{Slot: 2, Tint: 0.4}})
	src := `<styleSheet><fills count="3"><fill><patternFill patternType="solid"><fgColor rgb="FF666666"/></patternFill></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FF666666"></fgColor></patternFill></fill></fills></styleSheet>`
	out := string(patchThemedFillsXML([]byte(src), wb))
	want := `<fgColor theme="1" tint="0.4"/>`
	if !strings.Contains(out, want) {
		t.Fatalf("self-closing fgColor not patched: %s", out)
	}
	if n := strings.Count(out, `theme="1"`); n != 2 {
		t.Fatalf("expected both tag forms patched, got %d: %s", n, out)
	}
	if strings.Contains(out, "FF666666") {
		t.Fatalf("literal RGB left behind: %s", out)
	}
}

func TestThemedBorderPatchHandlesBothTagForms(t *testing.T) {
	wb := workbook.New()
	wb.Styles.Intern(style.Style{
		Borders: style.Borders{
			Bottom: style.BorderSide{Line: style.BorderThin, Color: "ED7D31", Theme: style.ThemeColor{Slot: 6}},
		},
	})
	src := `<styleSheet><borders count="3"><border><bottom style="thin"><color rgb="FFED7D31"/></bottom></border>` +
		`<border><bottom style="thin"><color rgb="FFED7D31"></color></bottom></border></borders></styleSheet>`
	out := string(patchThemedBordersXML([]byte(src), wb))
	if !strings.Contains(out, `<color theme="5"/>`) {
		t.Fatalf("self-closing border colour not patched: %s", out)
	}
	if n := strings.Count(out, `theme="5"`); n != 2 {
		t.Fatalf("expected both border tag forms patched, got %d: %s", n, out)
	}
}

func TestStaleThemeDoesNotOverrideLiteralColors(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	// A literal colour edit leaves the old theme reference behind; export must prefer the literal.
	sid := wb.Styles.Intern(style.Style{
		Font:      style.Font{Color: "#DCF5E3", Theme: style.ThemeColor{Slot: 5}},
		FillColor: "DCF5E3",
		FillTheme: style.ThemeColor{Slot: 5},
	})
	ref := coord.CellRef{Row: 0, Col: 0}
	rec := sh.Grid.GetRecord(ref)
	rec.StyleID = sid
	sh.Grid.SetValue(ref, value.String("literal"))
	sh.Grid.SetRecord(ref, rec)

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatalf("Write: %v", err)
	}
	styles := readZipEntryString(t, buf.Bytes(), "xl/styles.xml")
	if strings.Contains(styles, `theme="4"`) {
		t.Fatalf("stale theme reference leaked into styles.xml: %s", styles)
	}
	if !strings.Contains(strings.ToUpper(styles), "DCF5E3") {
		t.Fatalf("literal colour missing from styles.xml: %s", styles)
	}

	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	st := got.Styles.Get(got.Sheets[0].Grid.GetRecord(ref).StyleID)
	if st.FillTheme.Set() || st.Font.Theme.Set() {
		t.Fatalf("stale theme survived round-trip: fill=%+v font=%+v", st.FillTheme, st.Font.Theme)
	}
	if !strings.EqualFold(st.FillColor, "#DCF5E3") || !strings.EqualFold(st.Font.Color, "#DCF5E3") {
		t.Fatalf("literal colours changed on reload: fill=%q font=%q", st.FillColor, st.Font.Color)
	}
}

func readZipEntryString(t *testing.T, zipBytes []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer func() { _ = rc.Close() }()
		raw, _ := io.ReadAll(rc)
		return string(raw)
	}
	t.Fatalf("%s not found in archive", name)
	return ""
}
