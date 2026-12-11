package xlsxio

import (
	"bytes"
	"regexp"
	"strconv"

	"opengrid/internal/core/workbook"
)

// excelize can set the default font family but not its size, so the size of the first <font> in
// xl/styles.xml (the "Normal" style font) is patched after writing.

const excelDefaultFontSize = 11

var firstFontSize = regexp.MustCompile(`<sz val="[^"]*"\s*(?:/>|></sz>)`)

// defaultFontSizePatch returns the size to write, or "" when it is Excel's default.
func defaultFontSizePatch(wb *workbook.Workbook) string {
	sz := wb.DefaultFont.Size
	if sz <= 0 || sz == excelDefaultFontSize {
		return ""
	}
	return strconv.FormatFloat(float64(sz), 'f', -1, 32)
}

func patchDefaultFontSize(stylesXML []byte, size string) []byte {
	start := bytes.Index(stylesXML, []byte("<fonts"))
	if start < 0 {
		return stylesXML
	}
	end := bytes.Index(stylesXML[start:], []byte("</font>"))
	if end < 0 {
		return stylesXML
	}
	end += start
	loc := firstFontSize.FindIndex(stylesXML[start:end])
	if loc == nil {
		return stylesXML
	}
	out := make([]byte, 0, len(stylesXML)+8)
	out = append(out, stylesXML[:start+loc[0]]...)
	out = append(out, `<sz val="`+size+`"/>`...)
	return append(out, stylesXML[start+loc[1]:]...)
}
