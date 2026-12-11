package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/workbook"
)

var (
	reClrSchemeTag = regexp.MustCompile(`<a:clrScheme\b[^>]*>`)
	reAccentTag    = [6]*regexp.Regexp{
		regexp.MustCompile(`<a:accent1\b[^>]*>[\s\S]*?</a:accent1>`),
		regexp.MustCompile(`<a:accent2\b[^>]*>[\s\S]*?</a:accent2>`),
		regexp.MustCompile(`<a:accent3\b[^>]*>[\s\S]*?</a:accent3>`),
		regexp.MustCompile(`<a:accent4\b[^>]*>[\s\S]*?</a:accent4>`),
		regexp.MustCompile(`<a:accent5\b[^>]*>[\s\S]*?</a:accent5>`),
		regexp.MustCompile(`<a:accent6\b[^>]*>[\s\S]*?</a:accent6>`),
	}
	reMajorLatin = regexp.MustCompile(`(<a:majorFont\b[^>]*>[\s\S]*?<a:latin\b[^>]*\btypeface=")[^"]*(")`)
	reMinorLatin = regexp.MustCompile(`(<a:minorFont\b[^>]*>[\s\S]*?<a:latin\b[^>]*\btypeface=")[^"]*(")`)
)

// patchThemeXML updates accent1..accent6, clrScheme name, and major/minor Latin fonts in xl/theme/theme1.xml.
func patchThemeXML(raw []byte, th workbook.Theme) []byte {
	if len(raw) == 0 {
		return raw
	}
	out := raw
	if th.Name != "" {
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(th.Name))
		out = reClrSchemeTag.ReplaceAll(out, []byte(`<a:clrScheme name="`+esc.String()+`">`))
	}
	for i := 0; i < len(th.Accents) && i < 6; i++ {
		hex := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(th.Accents[i]), "#"))
		if len(hex) != 6 {
			continue
		}
		tag := fmt.Sprintf("<a:accent%d><a:srgbClr val=\"%s\"/></a:accent%d>", i+1, hex, i+1)
		out = reAccentTag[i].ReplaceAll(out, []byte(tag))
	}
	if th.MajorFont != "" {
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(th.MajorFont))
		out = reMajorLatin.ReplaceAll(out, []byte("${1}"+esc.String()+"${2}"))
	}
	if th.MinorFont != "" {
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(th.MinorFont))
		out = reMinorLatin.ReplaceAll(out, []byte("${1}"+esc.String()+"${2}"))
	}
	return out
}

// extractThemeXML reads accent colors and major/minor fonts from xl/theme/theme1.xml.
func extractThemeXML(zr *zip.Reader) workbook.Theme {
	var data []byte
	for _, f := range zr.File {
		if f.Name == "xl/theme/theme1.xml" {
			rc, err := f.Open()
			if err != nil {
				return workbook.Theme{}
			}
			data, _ = io.ReadAll(rc)
			_ = rc.Close()
			break
		}
	}
	if len(data) == 0 {
		return workbook.Theme{}
	}

	var th workbook.Theme
	accents := make([]string, 6)
	dec := xml.NewDecoder(bytes.NewReader(data))
	inAccent := -1
	inMajor := false
	inMinor := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "clrScheme":
				for _, a := range el.Attr {
					if a.Name.Local == "name" {
						th.Name = a.Value
					}
				}
			case "accent1":
				inAccent = 0
			case "accent2":
				inAccent = 1
			case "accent3":
				inAccent = 2
			case "accent4":
				inAccent = 3
			case "accent5":
				inAccent = 4
			case "accent6":
				inAccent = 5
			case "srgbClr":
				if inAccent >= 0 && inAccent < 6 {
					for _, a := range el.Attr {
						if a.Name.Local == "val" && len(a.Value) == 6 {
							accents[inAccent] = "#" + strings.ToUpper(a.Value)
						}
					}
				}
			case "majorFont":
				inMajor = true
			case "minorFont":
				inMinor = true
			case "latin":
				for _, a := range el.Attr {
					if a.Name.Local == "typeface" && a.Value != "" {
						if inMajor && th.MajorFont == "" {
							th.MajorFont = a.Value
						} else if inMinor && th.MinorFont == "" {
							th.MinorFont = a.Value
						}
					}
				}
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "accent1", "accent2", "accent3", "accent4", "accent5", "accent6":
				inAccent = -1
			case "majorFont":
				inMajor = false
			case "minorFont":
				inMinor = false
			}
		}
	}

	hasAccent := false
	for _, a := range accents {
		if a != "" {
			hasAccent = true
			break
		}
	}
	if !hasAccent && th.MajorFont == "" && th.MinorFont == "" {
		return workbook.Theme{}
	}
	if hasAccent {
		th.Accents = accents
	}
	if preset, ok := workbook.FindTheme(th.Name); ok {
		th.ID = preset.ID
		th.Name = preset.Name
	} else if th.Name != "" {
		th.ID = strings.ToLower(strings.ReplaceAll(th.Name, " ", "_"))
	} else {
		th.ID = "custom"
		th.Name = "Пользовательская"
	}
	return th
}

// exportSheetBackground writes sh.Background into the worksheet via excelize.SetSheetBackgroundFromBytes.
func exportSheetBackground(f *excelize.File, sh *workbook.Sheet) {
	if sh.Background == "" {
		return
	}
	idx := strings.Index(sh.Background, ",")
	if idx < 0 {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(sh.Background[idx+1:])
	if err != nil || len(raw) == 0 {
		return
	}
	ext := sh.BackgroundExt
	if ext == "" {
		ext = ".png"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	_ = f.SetSheetBackgroundFromBytes(sh.Name, ext, raw)
}

// extractSheetBackground resolves <picture r:id="..."/> inside sheetPath via its .rels file.
func extractSheetBackground(zr *zip.Reader, sheetPath, picRID string) (dataURL, ext string) {
	if picRID == "" {
		return "", ""
	}
	dir := path.Dir(sheetPath)
	base := path.Base(sheetPath)
	relsPath := path.Join(dir, "_rels", base+".rels")

	var relsData []byte
	for _, f := range zr.File {
		if f.Name == relsPath {
			rc, err := f.Open()
			if err != nil {
				return "", ""
			}
			relsData, _ = io.ReadAll(rc)
			_ = rc.Close()
			break
		}
	}
	if len(relsData) == 0 {
		return "", ""
	}

	var target string
	dec := xml.NewDecoder(bytes.NewReader(relsData))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "Relationship" {
			var id, tgt string
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "Id":
					id = a.Value
				case "Target":
					tgt = a.Value
				}
			}
			if id == picRID {
				target = tgt
				break
			}
		}
	}
	if target == "" {
		return "", ""
	}
	mediaPath := strings.TrimPrefix(path.Clean(path.Join(dir, target)), "/")
	for _, f := range zr.File {
		if f.Name == mediaPath {
			rc, err := f.Open()
			if err != nil {
				return "", ""
			}
			imgBytes, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil || len(imgBytes) == 0 {
				return "", ""
			}
			ext = strings.ToLower(path.Ext(mediaPath))
			if ext == "" {
				ext = ".png"
			}
			return "data:" + mimeForExt(ext) + ";base64," + base64.StdEncoding.EncodeToString(imgBytes), ext
		}
	}
	return "", ""
}
