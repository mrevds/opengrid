package xlsxio

import (
	"path/filepath"
	"testing"

	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

func TestCustomCellStylesRoundtrip(t *testing.T) {
	wb := workbook.New()
	wb.CellStyles = []workbook.NamedCellStyle{
		{
			ID:       "custom-1",
			Name:     "KPI Accent",
			Category: "Custom",
			BuiltIn:  false,
			Style: style.Style{
				Font: style.Font{
					Family: "Inter",
					Size:   12,
					Bold:   true,
					Color:  "#1E3A8A",
				},
				FillColor: "#DBEAFE",
				Borders: style.Borders{
					Bottom: style.BorderSide{Line: style.BorderMedium, Color: "#1D4ED8"},
				},
				Align:  style.Alignment{Horizontal: style.HAlignCenter},
				NumFmt: "$#,##0.00",
			},
		},
	}

	out := filepath.Join(t.TempDir(), "cellstyles.xlsx")
	if err := WriteFileAtomic(out, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	gotWB, err := ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(gotWB.CellStyles) != 1 {
		t.Fatalf("CellStyles count = %d, want 1 (%+v)", len(gotWB.CellStyles), gotWB.CellStyles)
	}
	got := gotWB.CellStyles[0]
	if got.Name != "KPI Accent" || got.Style.FillColor != "#DBEAFE" || !got.Style.Font.Bold || got.Style.NumFmt != "$#,##0.00" {
		t.Fatalf("custom style mismatch: %+v", got)
	}
	if got.Style.Borders.Bottom.Line != style.BorderMedium {
		t.Fatalf("bottom border mismatch: %+v", got.Style.Borders)
	}
}

func TestCustomCellStylesSingleUnderlineRoundtripAndBareTag(t *testing.T) {
	wb := workbook.New()
	wb.CellStyles = []workbook.NamedCellStyle{
		{
			ID:       "custom-u",
			Name:     "Underlined Heading",
			Category: "Custom",
			Style: style.Style{
				Font: style.Font{
					Family:         "Calibri",
					Size:           11,
					Underline:      true,
					UnderlineStyle: style.UnderlineSingle,
				},
			},
		},
	}

	out := filepath.Join(t.TempDir(), "cellstyles_underline.xlsx")
	if err := WriteFileAtomic(out, wb); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	gotWB, err := ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(gotWB.CellStyles) != 1 {
		t.Fatalf("CellStyles count = %d, want 1", len(gotWB.CellStyles))
	}
	gotFont := gotWB.CellStyles[0].Style.Font
	if !gotFont.Underline || gotFont.UnderlineStyle != style.UnderlineSingle {
		t.Fatalf("single underline roundtrip lost: %+v", gotFont)
	}

	// Verify OOXML <u/> (empty val attribute) parses as single underline.
	rawStyles := []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><u/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="1"><fill><patternFill patternType="none"/></fill></fills>` +
		`<borders count="1"><border/></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="1" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellStyles count="1"><cellStyle name="BareU" xfId="0"/></cellStyles>` +
		`</styleSheet>`)
	parsed := parseCustomCellStylesXML(rawStyles, workbook.Theme{})
	if len(parsed) != 1 {
		t.Fatalf("parsed custom styles = %d, want 1", len(parsed))
	}
	if !parsed[0].Style.Font.Underline || parsed[0].Style.Font.UnderlineStyle != style.UnderlineSingle {
		t.Fatalf("bare <u/> underline = %+v, want Underline=true UnderlineStyle=%q", parsed[0].Style.Font, style.UnderlineSingle)
	}
}
