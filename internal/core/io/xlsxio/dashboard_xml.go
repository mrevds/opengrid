package xlsxio

import (
	"bytes"
	"encoding/xml"
	"fmt"

	"opengrid/internal/core/workbook"
)

const dashboardCustomXMLNS = "urn:opengrid:dashboard:v1"

type dashboardCustomXML struct {
	XMLName xml.Name            `xml:"opengridDashboards"`
	Xmlns   string              `xml:"xmlns,attr,omitempty"`
	Sheets  []dashboardSheetXML `xml:"sheet"`
}

type dashboardSheetXML struct {
	Index       *int               `xml:"index,attr,omitempty"`
	Name        string             `xml:"name,attr"`
	IsDashboard bool               `xml:"isDashboard,attr"`
	KPICards    []dashboardCardXML `xml:"kpiCard"`
}

type dashboardCardXML struct {
	ID             string  `xml:"id,attr"`
	Title          string  `xml:"title,attr"`
	ValueRef       string  `xml:"valueRef,attr"`
	PrevRef        string  `xml:"prevRef,attr,omitempty"`
	SparklineRange string  `xml:"sparklineRange,attr,omitempty"`
	NumFmt         string  `xml:"numFmt,attr,omitempty"`
	X              float64 `xml:"x,attr"`
	Y              float64 `xml:"y,attr"`
	Width          float64 `xml:"width,attr"`
	Height         float64 `xml:"height,attr"`
	Accent         string  `xml:"accent,attr,omitempty"`
}

// hasDashboards reports whether any sheet in wb is marked as a dashboard or defines KPI cards.
func hasDashboards(wb *workbook.Workbook) bool {
	if wb == nil {
		return false
	}
	for _, sh := range wb.Sheets {
		if sh != nil && (sh.IsDashboard || len(sh.KPICards) > 0) {
			return true
		}
	}
	return false
}

// buildDashboardCustomXML serializes every sheet's IsDashboard flag and KPICards
// into an OpenGrid customXml payload.
func buildDashboardCustomXML(wb *workbook.Workbook) ([]byte, bool) {
	if !hasDashboards(wb) {
		return nil, false
	}
	doc := dashboardCustomXML{
		Xmlns:  dashboardCustomXMLNS,
		Sheets: make([]dashboardSheetXML, 0, len(wb.Sheets)),
	}
	for i, sh := range wb.Sheets {
		if sh == nil {
			continue
		}
		idx := i
		entry := dashboardSheetXML{
			Index:       &idx,
			Name:        sh.Name,
			IsDashboard: sh.IsDashboard,
		}
		if len(sh.KPICards) > 0 {
			entry.KPICards = make([]dashboardCardXML, len(sh.KPICards))
			for j, c := range sh.KPICards {
				entry.KPICards[j] = dashboardCardXML{
					ID:             c.ID,
					Title:          c.Title,
					ValueRef:       c.ValueRef,
					PrevRef:        c.PrevRef,
					SparklineRange: c.SparklineRange,
					NumFmt:         c.NumFmt,
					X:              c.X,
					Y:              c.Y,
					Width:          c.Width,
					Height:         c.Height,
					Accent:         c.Accent,
				}
			}
		}
		doc.Sheets = append(doc.Sheets, entry)
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, false
	}
	var out bytes.Buffer
	out.WriteString(xml.Header)
	out.Write(body)
	return out.Bytes(), true
}

// applyDashboardCustomXML restores IsDashboard and KPICards from customXml onto wb.Sheets.
func applyDashboardCustomXML(data []byte, wb *workbook.Workbook) error {
	if wb == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var doc dashboardCustomXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("xlsxio: decode dashboard xml: %w", err)
	}
	if doc.XMLName.Local != "opengridDashboards" {
		return fmt.Errorf("xlsxio: unexpected dashboard xml root %q", doc.XMLName.Local)
	}
	if doc.XMLName.Space != "" && doc.XMLName.Space != dashboardCustomXMLNS {
		return fmt.Errorf("xlsxio: unexpected dashboard xml namespace %q", doc.XMLName.Space)
	}

	byName := make(map[string]*workbook.Sheet, len(wb.Sheets))
	for _, sh := range wb.Sheets {
		if sh != nil {
			byName[sh.Name] = sh
		}
	}

	for _, entry := range doc.Sheets {
		sh := resolveDashboardTargetSheet(wb, byName, entry)
		if sh == nil {
			continue
		}
		sh.IsDashboard = entry.IsDashboard
		if len(entry.KPICards) == 0 {
			sh.KPICards = nil
			continue
		}
		cards := make([]workbook.KPICardSpec, len(entry.KPICards))
		for i, c := range entry.KPICards {
			cards[i] = workbook.KPICardSpec{
				ID:             c.ID,
				Title:          c.Title,
				ValueRef:       c.ValueRef,
				PrevRef:        c.PrevRef,
				SparklineRange: c.SparklineRange,
				NumFmt:         c.NumFmt,
				X:              c.X,
				Y:              c.Y,
				Width:          c.Width,
				Height:         c.Height,
				Accent:         c.Accent,
			}
		}
		sh.KPICards = cards
	}
	return nil
}

func resolveDashboardTargetSheet(wb *workbook.Workbook, byName map[string]*workbook.Sheet, entry dashboardSheetXML) *workbook.Sheet {
	if entry.Index != nil {
		idx := *entry.Index
		if idx >= 0 && idx < len(wb.Sheets) && wb.Sheets[idx] != nil {
			if entry.Name == "" || wb.Sheets[idx].Name == entry.Name {
				return wb.Sheets[idx]
			}
		}
	}
	if entry.Name != "" {
		if sh := byName[entry.Name]; sh != nil {
			return sh
		}
	}
	if entry.Name == "" && entry.Index != nil {
		idx := *entry.Index
		if idx >= 0 && idx < len(wb.Sheets) {
			return wb.Sheets[idx]
		}
	}
	return nil
}
