package xlsxio

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

// Theme-colour export: fonts are written natively by excelize (ColorTheme/ColorTint);
// fills and borders have no excelize equivalent, so their literal RGB colours are
// rewritten into theme palette references inside xl/styles.xml after export.

var (
	reThemeFgColor = regexp.MustCompile(`<fgColor\b[^>]*>`)
	reThemeColor   = regexp.MustCompile(`<color\b[^>]*>`)
	reThemeRGBAttr = regexp.MustCompile(`\brgb="(?:[0-9A-Fa-f]{2})?([0-9A-Fa-f]{6})"`)
)

// themeLiteral returns the RGB colour a theme reference resolves to under th.
// It returns "" when the palette slot is unknown, in which case the reference is kept.
func themeLiteral(th workbook.Theme, ref style.ThemeColor) string {
	idx := int(ref.Slot) - 1
	var base string
	if idx >= 4 && idx-4 < len(th.Accents) && th.Accents[idx-4] != "" {
		base = strings.TrimPrefix(th.Accents[idx-4], "#")
	} else if idx >= 0 && idx < len(officeThemePalette) {
		base = officeThemePalette[idx]
	}
	if base == "" {
		return ""
	}
	return normalizeHexColor(excelize.ThemeColor(base, ref.Tint))
}

// themeRefStillMatches reports whether the literal colour is explained by the theme
// reference. Stale references (left over after a literal colour edit) must not win on export.
func themeRefStillMatches(th workbook.Theme, ref style.ThemeColor, literal string) bool {
	if literal == "" {
		return true
	}
	resolved := themeLiteral(th, ref)
	return resolved == "" || strings.EqualFold(resolved, normalizeHexColor(literal))
}

func hasThemedFills(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, st := range wb.Styles.All() {
		if st.FillTheme.Set() && st.FillColor != "" && themeRefStillMatches(wb.Theme, st.FillTheme, st.FillColor) {
			return true
		}
	}
	for _, cs := range wb.CellStyles {
		if cs.Style.FillTheme.Set() && cs.Style.FillColor != "" && themeRefStillMatches(wb.Theme, cs.Style.FillTheme, cs.Style.FillColor) {
			return true
		}
	}
	return false
}

func hasThemedBorders(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	has := func(b style.Borders) bool {
		for _, side := range [...]style.BorderSide{b.Top, b.Right, b.Bottom, b.Left} {
			if side.Theme.Set() && side.Color != "" && themeRefStillMatches(wb.Theme, side.Theme, side.Color) {
				return true
			}
		}
		return false
	}
	for _, st := range wb.Styles.All() {
		if has(st.Borders) {
			return true
		}
	}
	for _, cs := range wb.CellStyles {
		if has(cs.Style.Borders) {
			return true
		}
	}
	return false
}

// themedFillColors maps literal RGB colours to their theme references for fills.
func themedFillColors(wb *workbook.Workbook) map[string]style.ThemeColor {
	themes := make(map[string]style.ThemeColor)
	add := func(st style.Style) {
		if st.FillTheme.Set() && st.FillColor != "" && themeRefStillMatches(wb.Theme, st.FillTheme, st.FillColor) {
			themes[hex6(st.FillColor, "")] = st.FillTheme
		}
	}
	for _, st := range wb.Styles.All() {
		add(st)
	}
	for _, cs := range wb.CellStyles {
		add(cs.Style)
	}
	return themes
}

// themedBorderColors maps literal RGB colours to their theme references for borders.
func themedBorderColors(wb *workbook.Workbook) map[string]style.ThemeColor {
	themes := make(map[string]style.ThemeColor)
	add := func(b style.Borders) {
		for _, side := range [...]style.BorderSide{b.Top, b.Right, b.Bottom, b.Left} {
			if side.Theme.Set() && side.Color != "" && themeRefStillMatches(wb.Theme, side.Theme, side.Color) {
				themes[hex6(side.Color, "")] = side.Theme
			}
		}
	}
	for _, st := range wb.Styles.All() {
		add(st.Borders)
	}
	for _, cs := range wb.CellStyles {
		add(cs.Style.Borders)
	}
	return themes
}

// patchThemedFillsXML turns solid-fill RGB colours back into theme references with tint.
// excelize has no theme support for fills, so the palette slot would otherwise be frozen to RGB.
func patchThemedFillsXML(stylesRaw []byte, wb *workbook.Workbook) []byte {
	if len(stylesRaw) == 0 || wb == nil {
		return stylesRaw
	}
	return rewriteThemeBlock(stylesRaw, reCSFillsBlock, reThemeFgColor, themedFillColors(wb))
}

// patchThemedBordersXML turns border RGB colours back into theme references with tint.
func patchThemedBordersXML(stylesRaw []byte, wb *workbook.Workbook) []byte {
	if len(stylesRaw) == 0 || wb == nil {
		return stylesRaw
	}
	return rewriteThemeBlock(stylesRaw, reCSBordersBlock, reThemeColor, themedBorderColors(wb))
}

// rewriteThemeBlock replaces every colour tag matching tagRe inside the first block
// matched by blockRe, preserving whether the tag was self-closing.
func rewriteThemeBlock(stylesRaw []byte, blockRe, tagRe *regexp.Regexp, themes map[string]style.ThemeColor) []byte {
	if len(themes) == 0 {
		return stylesRaw
	}
	m := blockRe.FindSubmatchIndex(stylesRaw)
	if m == nil {
		return stylesRaw
	}
	block := stylesRaw[m[2]:m[3]]
	patched := tagRe.ReplaceAllFunc(block, func(tag []byte) []byte {
		rm := reThemeRGBAttr.FindSubmatch(tag)
		if len(rm) != 2 {
			return tag
		}
		theme, ok := themes[strings.ToUpper(string(rm[1]))]
		if !ok {
			return tag
		}
		tagName := "fgColor"
		if bytes.HasPrefix(tag, []byte("<color")) {
			tagName = "color"
		}
		var b strings.Builder
		b.WriteByte('<')
		b.WriteString(tagName)
		b.WriteString(` theme="`)
		b.WriteString(strconv.Itoa(int(theme.Slot - 1)))
		b.WriteByte('"')
		if theme.Tint != 0 {
			b.WriteString(` tint="`)
			b.WriteString(strconv.FormatFloat(theme.Tint, 'g', -1, 64))
			b.WriteByte('"')
		}
		if bytes.HasSuffix(tag, []byte("/>")) {
			b.WriteString("/>")
		} else {
			b.WriteByte('>')
		}
		return []byte(b.String())
	})

	var out strings.Builder
	out.Grow(len(stylesRaw))
	out.Write(stylesRaw[:m[2]])
	out.Write(patched)
	out.Write(stylesRaw[m[3]:])
	return []byte(out.String())
}
