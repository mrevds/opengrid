package xlsxio

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"opengrid/internal/core/analysis"
	"opengrid/internal/core/workbook"
)

type parsedDxf struct {
	BgColor   string
	TextColor string
}

type cfDxfSpec struct {
	bgHex   string
	textHex string
}

func hasAnyCFRules(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, sh := range wb.Sheets {
		if len(sh.CFRules) > 0 {
			return true
		}
	}
	return false
}

func hex6(c, def string) string {
	s := strings.TrimSpace(c)
	if s == "" {
		s = def
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 8 {
		s = s[2:]
	}
	if len(s) != 6 {
		return strings.TrimPrefix(def, "#")
	}
	return strings.ToUpper(s)
}

// buildConditionalFormattingPatches generates per-sheet <conditionalFormatting> XML blocks
// and appends any needed <dxf> entries into xl/styles.xml.
func buildConditionalFormattingPatches(stylesRaw []byte, wb *workbook.Workbook) ([]byte, map[int]string) {
	if !hasAnyCFRules(wb) {
		return stylesRaw, nil
	}

	existingDxfCount := countExistingDxfs(stylesRaw)
	var newDxfs []cfDxfSpec
	addDxf := func(bg, fg string) int {
		id := existingDxfCount + len(newDxfs)
		newDxfs = append(newDxfs, cfDxfSpec{bgHex: hex6(bg, "DCFCE7"), textHex: hex6(fg, "166534")})
		return id
	}

	sheetCFXML := make(map[int]string)
	for i, sh := range wb.Sheets {
		if len(sh.CFRules) == 0 {
			continue
		}
		var sb strings.Builder
		for idx, r := range sh.CFRules {
			n := r.Range.Normalize()
			sqref := n.String()
			prio := r.Priority
			if prio <= 0 {
				prio = idx + 1
			}
			stopAttr := ""
			if r.StopIfTrue {
				stopAttr = ` stopIfTrue="1"`
			}
			fmt.Fprintf(&sb, `<conditionalFormatting sqref="%s">`, xmlEscapeAttr(sqref))
			switch r.Kind {
			case workbook.CFColorScale:
				fmt.Fprintf(&sb, `<cfRule type="colorScale" priority="%d"%s><colorScale>`+
					`<cfvo type="min"/><cfvo type="percentile" val="50"/><cfvo type="max"/>`+
					`<color rgb="FF%s"/><color rgb="FF%s"/><color rgb="FF%s"/>`+
					`</colorScale></cfRule>`,
					prio, stopAttr,
					hex6(r.MinColor, "FCA5A5"),
					hex6(r.MidColor, "FEF08A"),
					hex6(r.MaxColor, "86EFAC"))
			case workbook.CFDataBar:
				fmt.Fprintf(&sb, `<cfRule type="dataBar" priority="%d"%s><dataBar>`+
					`<cfvo type="min"/><cfvo type="max"/><color rgb="FF%s"/>`+
					`</dataBar></cfRule>`,
					prio, stopAttr, hex6(r.BarColor, "3B82F6"))
			case workbook.CFIconSet:
				fmt.Fprintf(&sb, `<cfRule type="iconSet" priority="%d"%s><iconSet iconSet="3Arrows">`+
					`<cfvo type="percent" val="0"/><cfvo type="percent" val="33"/><cfvo type="percent" val="67"/>`+
					`</iconSet></cfRule>`, prio, stopAttr)
			case workbook.CFDuplicates:
				dxfID := addDxf(nonEmptyStr(r.BgColor, "#FEE2E2"), nonEmptyStr(r.TextColor, "#991B1B"))
				fmt.Fprintf(&sb, `<cfRule type="duplicateValues" dxfId="%d" priority="%d"%s/>`, dxfID, prio, stopAttr)
			case workbook.CFGreater, workbook.CFLess, workbook.CFBetween, workbook.CFEqual:
				dxfID := addDxf(r.BgColor, r.TextColor)
				op := "greaterThan"
				switch r.Kind {
				case workbook.CFLess:
					op = "lessThan"
				case workbook.CFBetween:
					op = "between"
				case workbook.CFEqual:
					op = "equal"
				}
				formula1 := strconv.FormatFloat(r.Val1, 'g', -1, 64)
				if r.Kind == workbook.CFEqual && r.Text != "" {
					formula1 = `"` + strings.ReplaceAll(r.Text, `"`, `""`) + `"`
				}
				fmt.Fprintf(&sb, `<cfRule type="cellIs" dxfId="%d" priority="%d" operator="%s"%s><formula>%s</formula>`,
					dxfID, prio, op, stopAttr, xmlEscapeText(formula1))
				if r.Kind == workbook.CFBetween {
					fmt.Fprintf(&sb, `<formula>%s</formula>`, xmlEscapeText(strconv.FormatFloat(r.Val2, 'g', -1, 64)))
				}
				sb.WriteString(`</cfRule>`)
			case workbook.CFContains:
				dxfID := addDxf(r.BgColor, r.TextColor)
				topLeft := n.Start.String()
				fmt.Fprintf(&sb, `<cfRule type="containsText" dxfId="%d" priority="%d" operator="containsText" text="%s"%s>`+
					`<formula>NOT(ISERROR(SEARCH("%s",%s)))</formula></cfRule>`,
					dxfID, prio, xmlEscapeAttr(r.Text), stopAttr, xmlEscapeText(r.Text), topLeft)
			case workbook.CFTopN:
				defBg, defFg := "#DCFCE7", "#166534"
				if r.Bottom {
					defBg, defFg = "#FEE2E2", "#991B1B"
				}
				dxfID := addDxf(nonEmptyStr(r.BgColor, defBg), nonEmptyStr(r.TextColor, defFg))
				rank := int(r.Val1)
				if rank <= 0 {
					rank = 10
				}
				pctAttr := ""
				if r.Percent {
					pctAttr = ` percent="1"`
				}
				botAttr := ""
				if r.Bottom {
					botAttr = ` bottom="1"`
				}
				fmt.Fprintf(&sb, `<cfRule type="top10" dxfId="%d" priority="%d" rank="%d"%s%s%s/>`,
					dxfID, prio, rank, pctAttr, botAttr, stopAttr)
			case workbook.CFAboveAvg:
				defBg, defFg := "#DCFCE7", "#166534"
				if r.Below {
					defBg, defFg = "#FEE2E2", "#991B1B"
				}
				dxfID := addDxf(nonEmptyStr(r.BgColor, defBg), nonEmptyStr(r.TextColor, defFg))
				abv := "1"
				if r.Below {
					abv = "0"
				}
				eqAttr := ""
				if r.EqualAvg {
					eqAttr = ` equalAverage="1"`
				}
				fmt.Fprintf(&sb, `<cfRule type="aboveAverage" dxfId="%d" priority="%d" aboveAverage="%s"%s%s/>`,
					dxfID, prio, abv, eqAttr, stopAttr)
			case workbook.CFTimePeriod:
				dxfID := addDxf(nonEmptyStr(r.BgColor, "#FEF3C7"), nonEmptyStr(r.TextColor, "#92400E"))
				tp := nonEmptyStr(r.TimePeriod, "today")
				fmt.Fprintf(&sb, `<cfRule type="timePeriod" dxfId="%d" priority="%d" timePeriod="%s"%s/>`,
					dxfID, prio, xmlEscapeAttr(tp), stopAttr)
			case workbook.CFFormula:
				dxfID := addDxf(r.BgColor, r.TextColor)
				expr := strings.TrimPrefix(strings.TrimSpace(r.Text), "=")
				fmt.Fprintf(&sb, `<cfRule type="expression" dxfId="%d" priority="%d"%s><formula>%s</formula></cfRule>`,
					dxfID, prio, stopAttr, xmlEscapeText(expr))
			}
			sb.WriteString(`</conditionalFormatting>`)
		}
		if sb.Len() > 0 {
			sheetCFXML[i+1] = sb.String()
		}
	}

	if len(newDxfs) > 0 && len(stylesRaw) > 0 {
		stylesRaw = appendDxfsToStylesXML(stylesRaw, newDxfs)
	}
	return stylesRaw, sheetCFXML
}

func nonEmptyStr(s, def string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return def
}

var (
	reDxfsBlock    = regexp.MustCompile(`<dxfs\b[^>]*>([\s\S]*?)</dxfs>`)
	reDxfsEmpty    = regexp.MustCompile(`<dxfs\b[^>]*/>`)
	reDxfElem      = regexp.MustCompile(`<dxf\b[^>]*?(?:/>|>[\s\S]*?</dxf>)`)
	reWorksheetEnd = regexp.MustCompile(`(<dataValidations\b|<hyperlinks\b|<printOptions\b|<pageMargins\b|<pageSetup\b|<headerFooter\b|<drawing\b|<tableParts\b|<extLst\b|</worksheet>)`)
)

func countExistingDxfs(stylesRaw []byte) int {
	if len(stylesRaw) == 0 {
		return 0
	}
	if m := reDxfsBlock.FindSubmatch(stylesRaw); m != nil {
		return len(reDxfElem.FindAll(m[1], -1))
	}
	return 0
}

func appendDxfsToStylesXML(stylesRaw []byte, items []cfDxfSpec) []byte {
	var dxfXML strings.Builder
	for _, d := range items {
		fmt.Fprintf(&dxfXML,
			`<dxf><font><color rgb="FF%s"/></font><fill><patternFill patternType="solid"><fgColor rgb="FF%s"/><bgColor rgb="FF%s"/></patternFill></fill></dxf>`,
			d.textHex, d.bgHex, d.bgHex)
	}
	s := string(stylesRaw)
	if m := reDxfsBlock.FindStringSubmatchIndex(s); m != nil {
		inner := s[m[2]:m[3]]
		total := countExistingDxfs(stylesRaw) + len(items)
		replacement := fmt.Sprintf(`<dxfs count="%d">%s%s</dxfs>`, total, inner, dxfXML.String())
		return []byte(s[:m[0]] + replacement + s[m[1]:])
	}
	if reDxfsEmpty.MatchString(s) {
		replacement := fmt.Sprintf(`<dxfs count="%d">%s</dxfs>`, len(items), dxfXML.String())
		return []byte(reDxfsEmpty.ReplaceAllString(s, replacement))
	}
	block := fmt.Sprintf(`<dxfs count="%d">%s</dxfs>`, len(items), dxfXML.String())
	// CT_Stylesheet order: ... cellStyles, dxfs, tableStyles, extLst.
	for _, anchor := range []string{"<tableStyles", "<extLst", "</styleSheet>"} {
		if idx := strings.Index(s, anchor); idx >= 0 {
			return []byte(s[:idx] + block + s[idx:])
		}
	}
	return stylesRaw
}

func insertConditionalFormattingXML(wsRaw []byte, cfXML string) []byte {
	if cfXML == "" {
		return wsRaw
	}
	loc := reWorksheetEnd.FindIndex(wsRaw)
	if loc == nil {
		return wsRaw
	}
	out := make([]byte, 0, len(wsRaw)+len(cfXML))
	out = append(out, wsRaw[:loc[0]]...)
	out = append(out, cfXML...)
	out = append(out, wsRaw[loc[0]:]...)
	return out
}

// parseDxfsFromStylesXML extracts differential formatting entries (<dxfs>) from xl/styles.xml.
func parseDxfsFromStylesXML(zfData []byte, th workbook.Theme) []parsedDxf {
	if len(zfData) == 0 {
		return nil
	}
	var root struct {
		Dxfs struct {
			Items []struct {
				Font *struct {
					Color *xmlColor `xml:"color"`
				} `xml:"font"`
				Fill *struct {
					PatternFill *struct {
						BgColor *xmlColor `xml:"bgColor"`
						FgColor *xmlColor `xml:"fgColor"`
					} `xml:"patternFill"`
				} `xml:"fill"`
			} `xml:"dxf"`
		} `xml:"dxfs"`
	}
	if xml.Unmarshal(zfData, &root) != nil {
		return nil
	}
	out := make([]parsedDxf, len(root.Dxfs.Items))
	for i, d := range root.Dxfs.Items {
		var pd parsedDxf
		if d.Font != nil && d.Font.Color != nil {
			pd.TextColor = resolveXMLColor(d.Font.Color, th, true)
		}
		if d.Fill != nil && d.Fill.PatternFill != nil {
			// In Excel CF <dxf>, fill color can be stored in bgColor (Excel UI) or fgColor.
			if d.Fill.PatternFill.BgColor != nil {
				pd.BgColor = resolveXMLColor(d.Fill.PatternFill.BgColor, th, false)
			}
			if pd.BgColor == "" && d.Fill.PatternFill.FgColor != nil {
				pd.BgColor = resolveXMLColor(d.Fill.PatternFill.FgColor, th, false)
			}
		}
		out[i] = pd
	}
	return out
}

func xmlEscapeAttr(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func xmlEscapeText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// applyParsedCFRule converts one parsed OOXML <cfRule> element + nested formulas into workbook.CFRule.
func applyParsedCFRule(cur *workbook.CFRule, typ, op, textAttr string, dxfID int, formulas []string, dxfs []parsedDxf) bool {
	if dxfID >= 0 && dxfID < len(dxfs) {
		if dxfs[dxfID].BgColor != "" {
			cur.BgColor = dxfs[dxfID].BgColor
		}
		if dxfs[dxfID].TextColor != "" {
			cur.TextColor = dxfs[dxfID].TextColor
		}
	}
	switch typ {
	case "cellIs":
		switch op {
		case "greaterThan", "greaterThanOrEqual":
			cur.Kind = analysis.CFGreater
		case "lessThan", "lessThanOrEqual":
			cur.Kind = analysis.CFLess
		case "between":
			cur.Kind = analysis.CFBetween
		case "equal":
			cur.Kind = analysis.CFEqual
		default:
			return false
		}
		if len(formulas) >= 1 {
			f0 := strings.TrimSpace(formulas[0])
			if cur.Kind == analysis.CFEqual && len(f0) >= 2 && strings.HasPrefix(f0, `"`) && strings.HasSuffix(f0, `"`) {
				cur.Text = strings.ReplaceAll(f0[1:len(f0)-1], `""`, `"`)
			} else if v, err := strconv.ParseFloat(f0, 64); err == nil {
				cur.Val1 = v
			}
		}
		if len(formulas) >= 2 {
			if v, err := strconv.ParseFloat(strings.TrimSpace(formulas[1]), 64); err == nil {
				cur.Val2 = v
			}
		}
		return true
	case "containsText":
		cur.Kind = analysis.CFContains
		cur.Text = textAttr
		return cur.Text != ""
	case "top10":
		cur.Kind = analysis.CFTopN
		return true
	case "aboveAverage":
		cur.Kind = analysis.CFAboveAvg
		return true
	case "timePeriod":
		cur.Kind = analysis.CFTimePeriod
		return true
	case "expression":
		cur.Kind = analysis.CFFormula
		if len(formulas) >= 1 {
			f := strings.TrimSpace(formulas[0])
			if f != "" && !strings.HasPrefix(f, "=") {
				f = "=" + f
			}
			cur.Text = f
		}
		return cur.Text != ""
	case "colorScale", "dataBar", "iconSet", "duplicateValues":
		return true
	default:
		return false
	}
}
