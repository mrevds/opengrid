package xlsxio

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

func hasCustomCellStyles(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, cs := range wb.CellStyles {
		if !cs.BuiltIn && strings.TrimSpace(cs.Name) != "" {
			return true
		}
	}
	return false
}

var (
	reCSNumFmtsBlock = regexp.MustCompile(`<numFmts\b[^>]*>([\s\S]*?)</numFmts>`)
	reCSNumFmtItem   = regexp.MustCompile(`<numFmt\b[^>]*numFmtId="(\d+)"`)
	reCSFontsBlock   = regexp.MustCompile(`<fonts\b[^>]*>([\s\S]*?)</fonts>`)
	reCSFontElem     = regexp.MustCompile(`<font\b[^>]*?(?:/>|>[\s\S]*?</font>)`)
	reCSFillsBlock   = regexp.MustCompile(`<fills\b[^>]*>([\s\S]*?)</fills>`)
	reCSFillElem     = regexp.MustCompile(`<fill\b[^>]*?(?:/>|>[\s\S]*?</fill>)`)
	reCSBordersBlock = regexp.MustCompile(`<borders\b[^>]*>([\s\S]*?)</borders>`)
	reCSBorderElem   = regexp.MustCompile(`<border\b[^>]*?(?:/>|>[\s\S]*?</border>)`)
	reCellStyleXfs   = regexp.MustCompile(`<cellStyleXfs\b[^>]*>([\s\S]*?)</cellStyleXfs>`)
	reCellStyleXfs0  = regexp.MustCompile(`<cellStyleXfs\b[^>]*/>`)
	reCellStylesBlk  = regexp.MustCompile(`<cellStyles\b[^>]*>([\s\S]*?)</cellStyles>`)
	reCellStyles0    = regexp.MustCompile(`<cellStyles\b[^>]*/>`)
	reCSXfElem       = regexp.MustCompile(`<xf\b[^>]*?(?:/>|>[\s\S]*?</xf>)`)
	reCellStyleElem  = regexp.MustCompile(`<cellStyle\b[^>]*/>`)
)

func countRegexMatches(blockRe, itemRe *regexp.Regexp, xmlBytes []byte) int {
	m := blockRe.FindSubmatch(xmlBytes)
	if m == nil {
		return 0
	}
	return len(itemRe.FindAll(m[1], -1))
}

func appendXMLSection(s, tag string, blockRe, emptyRe, itemRe *regexp.Regexp, extraXML string, extraCount int, beforeAnchors []string) string {
	if extraCount == 0 || extraXML == "" {
		return s
	}
	if m := blockRe.FindStringSubmatchIndex(s); m != nil {
		existing := len(itemRe.FindAllString(s[m[2]:m[3]], -1))
		total := existing + extraCount
		repl := fmt.Sprintf(`<%s count="%d">%s%s</%s>`, tag, total, s[m[2]:m[3]], extraXML, tag)
		return s[:m[0]] + repl + s[m[1]:]
	}
	if emptyRe != nil && emptyRe.MatchString(s) {
		repl := fmt.Sprintf(`<%s count="%d">%s</%s>`, tag, extraCount, extraXML, tag)
		return emptyRe.ReplaceAllString(s, repl)
	}
	block := fmt.Sprintf(`<%s count="%d">%s</%s>`, tag, extraCount, extraXML, tag)
	for _, anchor := range beforeAnchors {
		if idx := strings.Index(s, anchor); idx >= 0 {
			return s[:idx] + block + s[idx:]
		}
	}
	return s
}

func borderLineToOOXML(l style.BorderLine) string {
	switch l {
	case style.BorderThin:
		return "thin"
	case style.BorderMedium:
		return "medium"
	case style.BorderThick:
		return "thick"
	case style.BorderDashed:
		return "dashed"
	case style.BorderDotted:
		return "dotted"
	case style.BorderDouble:
		return "double"
	default:
		return ""
	}
}

func ooxmlToBorderLine(s string) style.BorderLine {
	switch s {
	case "thin":
		return style.BorderThin
	case "medium":
		return style.BorderMedium
	case "thick":
		return style.BorderThick
	case "dashed":
		return style.BorderDashed
	case "dotted":
		return style.BorderDotted
	case "double":
		return style.BorderDouble
	default:
		return style.BorderNone
	}
}

func borderStyleToXML(b style.BorderSide, side string) string {
	st := borderLineToOOXML(b.Line)
	if st == "" {
		return "<" + side + "/>"
	}
	color := ""
	if b.Theme.Set() {
		color = fmt.Sprintf(`<color theme="%d"%s/>`, int(b.Theme.Slot)-1, tintAttrXML(b.Theme.Tint))
	} else if b.Color != "" {
		color = fmt.Sprintf(`<color rgb="FF%s"/>`, hex6(b.Color, "000000"))
	}
	return fmt.Sprintf(`<%s style="%s">%s</%s>`, side, xmlEscapeAttr(st), color, side)
}

// tintAttrXML renders the optional OOXML tint attribute for a theme colour.
func tintAttrXML(tint float64) string {
	if tint == 0 {
		return ""
	}
	return ` tint="` + strconv.FormatFloat(tint, 'g', -1, 64) + `"`
}

func patchCustomCellStylesXML(stylesRaw []byte, wb *workbook.Workbook) []byte {
	if len(stylesRaw) == 0 || !hasCustomCellStyles(wb) {
		return stylesRaw
	}
	s := string(stylesRaw)

	// Existing counts for new index calculation.
	fontBase := countRegexMatches(reCSFontsBlock, reCSFontElem, stylesRaw)
	fillBase := countRegexMatches(reCSFillsBlock, reCSFillElem, stylesRaw)
	borderBase := countRegexMatches(reCSBordersBlock, reCSBorderElem, stylesRaw)
	csXfBase := countRegexMatches(reCellStyleXfs, reCSXfElem, stylesRaw)

	nextNumFmtID := 164
	for _, m := range reCSNumFmtItem.FindAllStringSubmatch(s, -1) {
		if id, err := strconv.Atoi(m[1]); err == nil && id >= nextNumFmtID {
			nextNumFmtID = id + 1
		}
	}

	var numFmtsXML, fontsXML, fillsXML, bordersXML, xfsXML, stylesXML strings.Builder
	var numFmtsAdded, fontsAdded, fillsAdded, bordersAdded, stylesAdded int

	for _, cs := range wb.CellStyles {
		if cs.BuiltIn || strings.TrimSpace(cs.Name) == "" {
			continue
		}
		st := cs.Style
		numFmtID := 0
		if st.NumFmt != "" {
			numFmtID = nextNumFmtID
			nextNumFmtID++
			fmt.Fprintf(&numFmtsXML, `<numFmt numFmtId="%d" formatCode="%s"/>`, numFmtID, xmlEscapeAttr(st.NumFmt))
			numFmtsAdded++
		}

		fontID := 0
		if st.Font != (style.Font{}) {
			fontID = fontBase + fontsAdded
			fontsAdded++
			fontsXML.WriteString(`<font>`)
			if st.Font.Bold {
				fontsXML.WriteString(`<b/>`)
			}
			if st.Font.Italic {
				fontsXML.WriteString(`<i/>`)
			}
			if st.Font.Strikethrough {
				fontsXML.WriteString(`<strike/>`)
			}
			if u := st.Font.EffectiveUnderline(); u != "" && u != style.UnderlineNone {
				fmt.Fprintf(&fontsXML, `<u val="%s"/>`, xmlEscapeAttr(u))
			}
			sz := st.Font.Size
			if sz <= 0 {
				sz = 11
			}
			fmt.Fprintf(&fontsXML, `<sz val="%g"/>`, sz)
			if st.Font.Theme.Set() {
				fmt.Fprintf(&fontsXML, `<color theme="%d"%s/>`, int(st.Font.Theme.Slot)-1, tintAttrXML(st.Font.Theme.Tint))
			} else if st.Font.Color != "" {
				fmt.Fprintf(&fontsXML, `<color rgb="FF%s"/>`, hex6(st.Font.Color, "000000"))
			}
			fam := strings.TrimSpace(st.Font.Family)
			if fam == "" {
				fam = "Calibri"
			}
			fmt.Fprintf(&fontsXML, `<name val="%s"/>`, xmlEscapeAttr(fam))
			fontsXML.WriteString(`</font>`)
		}

		fillID := 0
		if st.FillColor != "" {
			fillID = fillBase + fillsAdded
			fillsAdded++
			if st.FillTheme.Set() {
				fmt.Fprintf(&fillsXML, `<fill><patternFill patternType="solid"><fgColor theme="%d"%s/><bgColor indexed="64"/></patternFill></fill>`,
					int(st.FillTheme.Slot)-1, tintAttrXML(st.FillTheme.Tint))
			} else {
				c := hex6(st.FillColor, "FFFFFF")
				fmt.Fprintf(&fillsXML, `<fill><patternFill patternType="solid"><fgColor rgb="FF%s"/><bgColor indexed="64"/></patternFill></fill>`, c)
			}
		}

		borderID := 0
		if st.Borders != (style.Borders{}) {
			borderID = borderBase + bordersAdded
			bordersAdded++
			fmt.Fprintf(&bordersXML, `<border>%s%s%s%s<diagonal/></border>`,
				borderStyleToXML(st.Borders.Left, "left"),
				borderStyleToXML(st.Borders.Right, "right"),
				borderStyleToXML(st.Borders.Top, "top"),
				borderStyleToXML(st.Borders.Bottom, "bottom"))
		}

		xfID := csXfBase + stylesAdded
		stylesAdded++
		var alignAttr strings.Builder
		alignXML := ""
		if st.Align != (style.Alignment{}) {
			var parts []string
			switch st.Align.Horizontal {
			case style.HAlignLeft:
				parts = append(parts, `horizontal="left"`)
			case style.HAlignCenter:
				parts = append(parts, `horizontal="center"`)
			case style.HAlignRight:
				parts = append(parts, `horizontal="right"`)
			}
			switch st.Align.Vertical {
			case style.VAlignTop:
				parts = append(parts, `vertical="top"`)
			case style.VAlignBottom:
				parts = append(parts, `vertical="bottom"`)
			case style.VAlignMiddle:
				parts = append(parts, `vertical="center"`)
			}
			if st.Align.WrapText {
				parts = append(parts, `wrapText="1"`)
			}
			if st.Align.Rotation != 0 {
				rot := int(st.Align.Rotation)
				if rot < 0 {
					rot = 90 + (-rot)
				}
				parts = append(parts, fmt.Sprintf(`textRotation="%d"`, rot))
			}
			if len(parts) > 0 {
				alignAttr.WriteString(` applyAlignment="1"`)
				alignXML = fmt.Sprintf(`<alignment %s/>`, strings.Join(parts, " "))
			}
		}
		if alignXML != "" {
			fmt.Fprintf(&xfsXML, `<xf numFmtId="%d" fontId="%d" fillId="%d" borderId="%d"%s>%s</xf>`,
				numFmtID, fontID, fillID, borderID, alignAttr.String(), alignXML)
		} else {
			fmt.Fprintf(&xfsXML, `<xf numFmtId="%d" fontId="%d" fillId="%d" borderId="%d"/>`,
				numFmtID, fontID, fillID, borderID)
		}
		fmt.Fprintf(&stylesXML, `<cellStyle name="%s" xfId="%d"/>`, xmlEscapeAttr(cs.Name), xfID)
	}

	if stylesAdded == 0 {
		return stylesRaw
	}
	s = appendXMLSection(s, "numFmts", reCSNumFmtsBlock, nil, reCSNumFmtItem, numFmtsXML.String(), numFmtsAdded, []string{"<fonts", "</styleSheet>"})
	s = appendXMLSection(s, "fonts", reCSFontsBlock, nil, reCSFontElem, fontsXML.String(), fontsAdded, []string{"<fills", "</styleSheet>"})
	s = appendXMLSection(s, "fills", reCSFillsBlock, nil, reCSFillElem, fillsXML.String(), fillsAdded, []string{"<borders", "</styleSheet>"})
	s = appendXMLSection(s, "borders", reCSBordersBlock, nil, reCSBorderElem, bordersXML.String(), bordersAdded, []string{"<cellStyleXfs", "<cellXfs", "</styleSheet>"})
	s = appendXMLSection(s, "cellStyleXfs", reCellStyleXfs, reCellStyleXfs0, reCSXfElem, xfsXML.String(), stylesAdded, []string{"<cellXfs", "<cellStyles", "</styleSheet>"})
	s = appendXMLSection(s, "cellStyles", reCellStylesBlk, reCellStyles0, reCellStyleElem, stylesXML.String(), stylesAdded, []string{"<dxfs", "<tableStyles", "<extLst", "</styleSheet>"})
	return []byte(s)
}

// parseCustomCellStylesXML extracts non-built-in <cellStyle> entries (via <cellStyleXfs>) from xl/styles.xml.
func parseCustomCellStylesXML(data []byte, th workbook.Theme) []workbook.NamedCellStyle {
	if len(data) == 0 {
		return nil
	}
	type xmlBorderSide struct {
		Style string    `xml:"style,attr"`
		Color *xmlColor `xml:"color"`
	}
	type xmlAlign struct {
		Horizontal   string `xml:"horizontal,attr"`
		Vertical     string `xml:"vertical,attr"`
		WrapText     bool   `xml:"wrapText,attr"`
		TextRotation int    `xml:"textRotation,attr"`
	}
	var ss struct {
		NumFmts struct {
			Items []struct {
				ID   int    `xml:"numFmtId,attr"`
				Code string `xml:"formatCode,attr"`
			} `xml:"numFmt"`
		} `xml:"numFmts"`
		Fonts struct {
			Items []struct {
				Name *struct {
					Val string `xml:"val,attr"`
				} `xml:"name"`
				Sz *struct {
					Val float64 `xml:"val,attr"`
				} `xml:"sz"`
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
				Color *xmlColor `xml:"color"`
			} `xml:"font"`
		} `xml:"fonts"`
		Fills struct {
			Items []struct {
				PatternFill *struct {
					PatternType string    `xml:"patternType,attr"`
					FgColor     *xmlColor `xml:"fgColor"`
				} `xml:"patternFill"`
			} `xml:"fill"`
		} `xml:"fills"`
		Borders struct {
			Items []struct {
				Left   *xmlBorderSide `xml:"left"`
				Right  *xmlBorderSide `xml:"right"`
				Top    *xmlBorderSide `xml:"top"`
				Bottom *xmlBorderSide `xml:"bottom"`
			} `xml:"border"`
		} `xml:"borders"`
		CellStyleXfs struct {
			Items []struct {
				NumFmtID int       `xml:"numFmtId,attr"`
				FontID   int       `xml:"fontId,attr"`
				FillID   int       `xml:"fillId,attr"`
				BorderID int       `xml:"borderId,attr"`
				Align    *xmlAlign `xml:"alignment"`
			} `xml:"xf"`
		} `xml:"cellStyleXfs"`
		CellStyles struct {
			Items []struct {
				Name      string `xml:"name,attr"`
				XfID      int    `xml:"xfId,attr"`
				BuiltinID *int   `xml:"builtinId,attr"`
			} `xml:"cellStyle"`
		} `xml:"cellStyles"`
	}
	if xml.Unmarshal(data, &ss) != nil || len(ss.CellStyles.Items) == 0 {
		return nil
	}

	customFmts := make(map[int]string, len(ss.NumFmts.Items))
	for _, nf := range ss.NumFmts.Items {
		customFmts[nf.ID] = nf.Code
	}
	fonts := make([]style.Font, len(ss.Fonts.Items))
	for i, fn := range ss.Fonts.Items {
		var f style.Font
		if fn.Name != nil {
			f.Family = fn.Name.Val
		}
		if fn.Sz != nil {
			f.Size = float32(fn.Sz.Val)
		}
		if fn.B != nil {
			f.Bold = fn.B.Val == nil || *fn.B.Val
		}
		if fn.I != nil {
			f.Italic = fn.I.Val == nil || *fn.I.Val
		}
		if fn.Strike != nil {
			f.Strikethrough = fn.Strike.Val == nil || *fn.Strike.Val
		}
		if fn.U != nil {
			if fn.U.Val == "" {
				f.UnderlineStyle = style.UnderlineSingle
				f.Underline = true
			} else {
				f.UnderlineStyle = normalizeExcelUnderline(fn.U.Val)
				f.Underline = f.UnderlineStyle != style.UnderlineNone
			}
		}
		if fn.Color != nil {
			f.Color = resolveXMLColor(fn.Color, th, true)
			f.Theme = themeOfXMLColor(fn.Color)
		}
		fonts[i] = f
	}
	fills := make([]string, len(ss.Fills.Items))
	fillThemes := make([]style.ThemeColor, len(ss.Fills.Items))
	for i, fl := range ss.Fills.Items {
		if fl.PatternFill != nil && fl.PatternFill.PatternType == "solid" && fl.PatternFill.FgColor != nil {
			fills[i] = resolveXMLColor(fl.PatternFill.FgColor, th, false)
			fillThemes[i] = themeOfXMLColor(fl.PatternFill.FgColor)
		}
	}
	borders := make([]style.Borders, len(ss.Borders.Items))
	toEdge := func(bs *xmlBorderSide) style.BorderSide {
		if bs == nil || bs.Style == "" || bs.Style == "none" {
			return style.BorderSide{}
		}
		line := ooxmlToBorderLine(bs.Style)
		if line == style.BorderNone {
			return style.BorderSide{}
		}
		c := "#000000"
		var thm style.ThemeColor
		if bs.Color != nil {
			if rc := resolveXMLColor(bs.Color, th, false); rc != "" {
				c = rc
			}
			thm = themeOfXMLColor(bs.Color)
		}
		return style.BorderSide{Line: line, Color: c, Theme: thm}
	}
	for i, bd := range ss.Borders.Items {
		borders[i] = style.Borders{
			Left:   toEdge(bd.Left),
			Right:  toEdge(bd.Right),
			Top:    toEdge(bd.Top),
			Bottom: toEdge(bd.Bottom),
		}
	}

	var out []workbook.NamedCellStyle
	for idx, item := range ss.CellStyles.Items {
		if item.BuiltinID != nil || strings.EqualFold(strings.TrimSpace(item.Name), "Normal") {
			continue
		}
		if item.XfID < 0 || item.XfID >= len(ss.CellStyleXfs.Items) {
			continue
		}
		xf := ss.CellStyleXfs.Items[item.XfID]
		var st style.Style
		if xf.FontID > 0 && xf.FontID < len(fonts) {
			st.Font = fonts[xf.FontID]
		}
		if xf.FillID > 0 && xf.FillID < len(fills) {
			st.FillColor = fills[xf.FillID]
			st.FillTheme = fillThemes[xf.FillID]
		}
		if xf.BorderID > 0 && xf.BorderID < len(borders) {
			st.Borders = borders[xf.BorderID]
		}
		if xf.Align != nil {
			switch xf.Align.Horizontal {
			case "left":
				st.Align.Horizontal = style.HAlignLeft
			case "center":
				st.Align.Horizontal = style.HAlignCenter
			case "right":
				st.Align.Horizontal = style.HAlignRight
			}
			switch xf.Align.Vertical {
			case "top":
				st.Align.Vertical = style.VAlignTop
			case "bottom":
				st.Align.Vertical = style.VAlignBottom
			case "center":
				st.Align.Vertical = style.VAlignMiddle
			}
			st.Align.WrapText = xf.Align.WrapText
			if rot := xf.Align.TextRotation; rot != 0 {
				if rot > 90 && rot <= 180 {
					st.Align.Rotation = int16(-(rot - 90))
				} else if rot >= -90 && rot <= 90 {
					st.Align.Rotation = int16(rot)
				}
			}
		}
		if code, ok := customFmts[xf.NumFmtID]; ok && code != "" {
			st.NumFmt = code
		} else if builtin := builtinNumFmt(xf.NumFmtID); builtin != "" {
			st.NumFmt = builtin
		}
		out = append(out, workbook.NamedCellStyle{
			ID:       fmt.Sprintf("imp-style-%d", idx+1),
			Name:     item.Name,
			Category: "Custom",
			BuiltIn:  false,
			Style:    st,
		})
	}
	return out
}
