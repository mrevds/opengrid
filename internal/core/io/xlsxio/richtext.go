package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// Rich-text XML shapes (xl/sharedStrings.xml <si><r> and xl/styles.xml <rPr>).
type richFontXML struct {
	B *struct {
		Val *bool `xml:"val,attr"`
	} `xml:"b"`
	I *struct {
		Val *bool `xml:"val,attr"`
	} `xml:"i"`
	Strike *struct {
		Val *bool `xml:"val,attr"`
	} `xml:"strike"`
	U *struct {
		Val string `xml:"val,attr"`
	} `xml:"u"`
	Sz *struct {
		Val float64 `xml:"val,attr"`
	} `xml:"sz"`
	RFont *struct {
		Val string `xml:"val,attr"`
	} `xml:"rFont"`
	Color *xmlColor `xml:"color"`
}

type richRunXML struct {
	Text string       `xml:"t"`
	RPr  *richFontXML `xml:"rPr"`
}

type richSI struct {
	Runs []richRunXML `xml:"r"`
}

// readSharedStringsRichXML returns rich-text runs for every shared-string index that has them.
// Plain shared strings are omitted. The file is only deep-parsed when at least one run exists.
func readSharedStringsRichXML(zf *zip.File, th workbook.Theme) map[int]workbook.RichText {
	if zf == nil {
		return nil
	}
	rc, err := zf.Open()
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil || !bytes.Contains(data, []byte("<r>")) {
		return nil
	}
	var doc struct {
		SI []richSI `xml:"si"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	var out map[int]workbook.RichText
	for idx, si := range doc.SI {
		if len(si.Runs) < 2 {
			continue
		}
		runs := make(workbook.RichText, 0, len(si.Runs))
		for _, r := range si.Runs {
			runs = append(runs, workbook.RichTextRun{Text: r.Text, Font: richRunFont(r.RPr, th)})
		}
		if out == nil {
			out = make(map[int]workbook.RichText)
		}
		out[idx] = runs
	}
	return out
}

func richRunFont(r *richFontXML, th workbook.Theme) *style.Font {
	if r == nil {
		return nil
	}
	f := &style.Font{}
	if r.B != nil {
		f.Bold = r.B.Val == nil || *r.B.Val
	}
	if r.I != nil {
		f.Italic = r.I.Val == nil || *r.I.Val
	}
	if r.Strike != nil {
		f.Strikethrough = r.Strike.Val == nil || *r.Strike.Val
	}
	if r.U != nil {
		u := r.U.Val
		if u == "" {
			u = style.UnderlineSingle
		}
		f.UnderlineStyle = normalizeExcelUnderline(u)
		f.Underline = f.UnderlineStyle != style.UnderlineNone
	}
	if r.Sz != nil {
		f.Size = float32(r.Sz.Val)
	}
	if r.RFont != nil {
		f.Family = r.RFont.Val
	}
	if r.Color != nil {
		f.Color = resolveXMLColor(r.Color, th, true)
	}
	return f
}

// exportRichText writes runs for one string cell through the shared-string table.
func exportRichText(f *excelize.File, sh *workbook.Sheet, ref coord.CellRef, plain string) error {
	runs := sh.RichTextAt(ref, plain)
	if runs == nil {
		return nil
	}
	out := make([]excelize.RichTextRun, 0, len(runs))
	for _, run := range runs {
		er := excelize.RichTextRun{Text: run.Text}
		if run.Font != nil {
			fnt := &excelize.Font{
				Family:    run.Font.Family,
				Size:      float64(run.Font.Size),
				Bold:      run.Font.Bold,
				Italic:    run.Font.Italic,
				Strike:    run.Font.Strikethrough,
				Underline: run.Font.EffectiveUnderline(),
				Color:     hexColor(run.Font.Color),
			}
			er.Font = fnt
		}
		out = append(out, er)
	}
	return f.SetCellRichText(sh.Name, ref.String(), out)
}
