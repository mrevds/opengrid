package xlsxio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"strings"

	"opengrid/internal/core/workbook"
)

// Raw-XML readers for objects excelize cannot read back: charts (drawing → chart parts)
// and sparklines (x14 extension inside the worksheet).

type xmlSparkline struct {
	typ   string // "", "line", "column", "stacked"
	color string // ARGB
	ref   string // Sheet1!A2:E2
	cell  string // F2
}

type xmlChart struct {
	typ        workbook.ChartType
	title      string
	categories string
	values     []string
	hasNames   bool // series carry a name reference (a header row above the values)
	fromCol    int32
	fromRow    int32
	toCol      int32
	toRow      int32
	fromColOff float64 // px
	fromRowOff float64
	toColOff   float64
	toRowOff   float64
	cx, cy     float64 // px, oneCellAnchor only
}

const (
	nsSparklineX14 = "http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"
	nsExcelXM      = "http://schemas.microsoft.com/office/excel/2006/main"
	nsRelations    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

func readZipEntry(zr *zip.Reader, name string) []byte {
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil
			}
			data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
			_ = rc.Close()
			if err != nil {
				return nil
			}
			return data
		}
	}
	return nil
}

type xmlRels struct {
	Rel []struct {
		ID     string `xml:"Id,attr"`
		Type   string `xml:"Type,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

// relsOf returns rId -> resolved part path for the relationships of part partPath.
func relsOf(zr *zip.Reader, partPath string, typeSuffix string) map[string]string {
	dir, base := path.Split(partPath)
	data := readZipEntry(zr, dir+"_rels/"+base+".rels")
	out := map[string]string{}
	if data == nil {
		return out
	}
	var rels xmlRels
	if xml.Unmarshal(data, &rels) != nil {
		return out
	}
	for _, r := range rels.Rel {
		if !strings.HasSuffix(r.Type, typeSuffix) {
			continue
		}
		target := r.Target
		if strings.HasPrefix(target, "/") {
			target = strings.TrimPrefix(target, "/")
		} else {
			target = path.Clean(path.Join(dir, target))
		}
		out[r.ID] = target
	}
	return out
}

type xdrPos struct {
	Col    int32 `xml:"col"`
	ColOff int64 `xml:"colOff"`
	Row    int32 `xml:"row"`
	RowOff int64 `xml:"rowOff"`
}

type xdrAnchor struct {
	From *xdrPos `xml:"from"`
	To   *xdrPos `xml:"to"`
	Ext  *struct {
		Cx int64 `xml:"cx,attr"`
		Cy int64 `xml:"cy,attr"`
	} `xml:"ext"`
	Chart *struct {
		RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	} `xml:"graphicFrame>graphic>graphicData>chart"`
}

type xdrWsDr struct {
	Two []xdrAnchor `xml:"twoCellAnchor"`
	One []xdrAnchor `xml:"oneCellAnchor"`
}

type cRef struct {
	Str string `xml:"strRef>f"`
	Num string `xml:"numRef>f"`
}

func (r cRef) f() string {
	if r.Num != "" {
		return r.Num
	}
	return r.Str
}

type cSer struct {
	Tx   cRef `xml:"tx"`
	Cat  cRef `xml:"cat"`
	Val  cRef `xml:"val"`
	XVal cRef `xml:"xVal"`
	YVal cRef `xml:"yVal"`
}

type cVal struct {
	Val string `xml:"val,attr"`
}

type cTyped struct {
	XMLName  xml.Name
	BarDir   cVal   `xml:"barDir"`
	Grouping cVal   `xml:"grouping"`
	Ser      []cSer `xml:"ser"`
}

type cSpace struct {
	Chart struct {
		Title *struct {
			Runs []string `xml:"tx>rich>p>r>t"`
		} `xml:"title"`
		PlotArea struct {
			Items []cTyped `xml:",any"`
		} `xml:"plotArea"`
	} `xml:"chart"`
}

// parseChartPart reads the first plot of a chart part into an xmlChart (without anchor).
func parseChartPart(data []byte) (xmlChart, bool) {
	var cs cSpace
	if xml.Unmarshal(data, &cs) != nil {
		return xmlChart{}, false
	}
	var out xmlChart
	if t := cs.Chart.Title; t != nil {
		out.title = strings.Join(t.Runs, "")
	}
	for _, it := range cs.Chart.PlotArea.Items {
		stacked := it.Grouping.Val == "stacked" || it.Grouping.Val == "percentStacked"
		switch it.XMLName.Local {
		case "barChart", "bar3DChart":
			switch {
			case it.BarDir.Val == "bar" && it.Grouping.Val == "percentStacked":
				out.typ = workbook.ChartBarStacked100
			case it.BarDir.Val == "bar" && stacked:
				out.typ = workbook.ChartBarStacked
			case it.Grouping.Val == "percentStacked":
				out.typ = workbook.ChartColumnStacked100
			case it.BarDir.Val == "bar":
				out.typ = workbook.ChartBar
			case stacked:
				out.typ = workbook.ChartColumnStacked
			default:
				out.typ = workbook.ChartColumn
			}
		case "lineChart", "line3DChart":
			out.typ = workbook.ChartLine
		case "areaChart", "area3DChart":
			out.typ = workbook.ChartArea
			if stacked && it.Grouping.Val == "stacked" {
				out.typ = workbook.ChartAreaStacked
			}
		case "radarChart":
			out.typ = workbook.ChartRadar
		case "bubbleChart":
			out.typ = workbook.ChartBubble
		case "pieChart", "pie3DChart", "ofPieChart":
			out.typ = workbook.ChartPie
		case "doughnutChart":
			out.typ = workbook.ChartDoughnut
		case "scatterChart":
			out.typ = workbook.ChartScatter
		default:
			continue
		}
		for _, s := range it.Ser {
			cat, val := s.Cat.f(), s.Val.f()
			if out.typ == workbook.ChartScatter || out.typ == workbook.ChartBubble {
				cat, val = s.XVal.f(), s.YVal.f()
			}
			if val == "" {
				return xmlChart{}, false
			}
			if out.categories == "" {
				out.categories = cat
			}
			out.values = append(out.values, val)
			if s.Tx.f() != "" {
				out.hasNames = true
			}
		}
		return out, len(out.values) > 0
	}
	return xmlChart{}, false
}

// readSheetCharts follows worksheet → drawing → chart relationships and returns the sheet's charts.
func readSheetCharts(zr *zip.Reader, sheetPath string) []xmlChart {
	var out []xmlChart
	for _, drawingPath := range relsOf(zr, sheetPath, "/drawing") {
		data := readZipEntry(zr, drawingPath)
		if data == nil {
			continue
		}
		var dr xdrWsDr
		if xml.Unmarshal(data, &dr) != nil {
			continue
		}
		charts := relsOf(zr, drawingPath, "/chart")
		for _, a := range append(dr.Two, dr.One...) {
			if a.Chart == nil || a.From == nil {
				continue
			}
			partPath, ok := charts[a.Chart.RID]
			if !ok {
				continue
			}
			part := readZipEntry(zr, partPath)
			if part == nil {
				continue
			}
			ch, ok := parseChartPart(part)
			if !ok {
				continue
			}
			ch.fromCol, ch.fromRow = a.From.Col, a.From.Row
			ch.fromColOff, ch.fromRowOff = float64(a.From.ColOff)/emuPerPx, float64(a.From.RowOff)/emuPerPx
			if a.To != nil {
				ch.toCol, ch.toRow = a.To.Col, a.To.Row
				ch.toColOff, ch.toRowOff = float64(a.To.ColOff)/emuPerPx, float64(a.To.RowOff)/emuPerPx
			} else if a.Ext != nil {
				ch.cx, ch.cy = float64(a.Ext.Cx)/emuPerPx, float64(a.Ext.Cy)/emuPerPx
			}
			out = append(out, ch)
		}
	}
	return out
}

// sparklineScanner collects x14 sparklines while the worksheet XML is tokenized.
type sparklineScanner struct {
	typ, color string
	capture    *strings.Builder
	f, sqref   strings.Builder
	out        []xmlSparkline
}

func (s *sparklineScanner) start(el xml.StartElement) bool {
	switch {
	case el.Name.Space == nsSparklineX14 && el.Name.Local == "sparklineGroup":
		s.typ, s.color = "", ""
		for _, a := range el.Attr {
			if a.Name.Local == "type" {
				s.typ = a.Value
			}
		}
	case el.Name.Space == nsSparklineX14 && el.Name.Local == "colorSeries":
		for _, a := range el.Attr {
			if a.Name.Local == "rgb" {
				s.color = a.Value
			}
		}
	case el.Name.Space == nsSparklineX14 && el.Name.Local == "sparkline":
		s.f.Reset()
		s.sqref.Reset()
	case el.Name.Space == nsExcelXM && el.Name.Local == "f":
		s.capture = &s.f
	case el.Name.Space == nsExcelXM && el.Name.Local == "sqref":
		s.capture = &s.sqref
	default:
		return false
	}
	return true
}

func (s *sparklineScanner) text(b []byte) {
	if s.capture != nil {
		s.capture.Write(bytes.TrimSpace(b))
	}
}

func (s *sparklineScanner) end(el xml.EndElement) {
	switch {
	case el.Name.Space == nsExcelXM:
		s.capture = nil
	case el.Name.Space == nsSparklineX14 && el.Name.Local == "sparkline":
		if s.f.Len() > 0 && s.sqref.Len() > 0 {
			for _, cell := range strings.Fields(s.sqref.String()) {
				s.out = append(s.out, xmlSparkline{typ: s.typ, color: s.color, ref: s.f.String(), cell: cell})
			}
		}
	}
}
