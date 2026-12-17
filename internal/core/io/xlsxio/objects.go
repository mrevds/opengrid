package xlsxio

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// Floating objects (charts, shapes, slicers, timelines), sparklines and print header/footer.
//
// Object X/Y are pixels in the grid overlay, whose origin is the top-left corner of the grid
// including the row/column headers, so cell A1 starts at (rowHeaderPx, colHeaderPx).

const (
	rowHeaderPx = 54.0
	colHeaderPx = 26.0
	emuPerPx    = 9525.0
	// timelinesProp is the custom document property that carries OpenGrid timelines, which have
	// no table-based equivalent in the .xlsx format (Excel timelines only filter pivot tables).
	timelinesProp   = "OpenGrid.Timelines"
	watchesProp     = "OpenGrid.Watches"
	shapeGroupsProp = "OpenGrid.ShapeGroups"
	chartExtrasProp = "OpenGrid.ChartExtras"
)

func colLeftPx(sh *workbook.Sheet, col int32) float64 {
	x := 0.0
	for c := int32(0); c < col && c < coord.MaxCols; c++ {
		x += sh.ColWidth(c)
	}
	return x
}

func rowTopPx(sh *workbook.Sheet, row int32) float64 {
	y := 0.0
	for r := int32(0); r < row && r < coord.MaxRows; r++ {
		y += sh.RowHeight(r)
	}
	return y
}

// pixelToAnchor converts overlay pixels into the cell under them plus the pixel offset inside it.
func pixelToAnchor(sh *workbook.Sheet, x, y float64) (coord.CellRef, int, int) {
	x = max(0, x-rowHeaderPx)
	y = max(0, y-colHeaderPx)
	var col, row int32
	for col < coord.MaxCols-1 {
		w := sh.ColWidth(col)
		if x < w {
			break
		}
		x -= w
		col++
	}
	for row < coord.MaxRows-1 {
		h := sh.RowHeight(row)
		if y < h {
			break
		}
		y -= h
		row++
	}
	return coord.CellRef{Row: row, Col: col}, int(x), int(y)
}

// Excel's default column width and row height in pixels. Columns and rows without an explicit
// size in the file use these in Excel, while OpenGrid draws them wider/taller; object sizes are
// measured the way Excel lays them out so a 400×250 chart stays 400×250.
const (
	excelDefaultColPx = 64.0
	excelDefaultRowPx = 20.0
)

func excelColPx(sh *workbook.Sheet, c int32) float64 {
	if p, ok := sh.ColMeta[c]; ok && p.Width > 0 {
		return p.Width
	}
	return excelDefaultColPx
}

func excelRowPx(sh *workbook.Sheet, r int32) float64 {
	if p, ok := sh.RowMeta[r]; ok && p.Height > 0 {
		return p.Height
	}
	return excelDefaultRowPx
}

// excelizeRowScale compensates excelize measuring a default row as 18 px when it turns a height into
// an end anchor, while Excel draws that row 20 px tall: without it charts open 11% taller in Excel.
const excelizeRowScale = 18.0 / excelDefaultRowPx

// excelSpanPx measures the distance between two anchor points with Excel's geometry.
func excelSpanPx(sh *workbook.Sheet, ch xmlChart) (float64, float64) {
	w := ch.toColOff - ch.fromColOff
	for c := ch.fromCol; c < ch.toCol && c < coord.MaxCols; c++ {
		w += excelColPx(sh, c)
	}
	h := ch.toRowOff - ch.fromRowOff
	for r := ch.fromRow; r < ch.toRow && r < coord.MaxRows; r++ {
		h += excelRowPx(sh, r)
	}
	return w, h
}

// anchorToPixel is the inverse of pixelToAnchor.
func anchorToPixel(sh *workbook.Sheet, ref coord.CellRef, offX, offY float64) (float64, float64) {
	return rowHeaderPx + colLeftPx(sh, ref.Col) + offX, colHeaderPx + rowTopPx(sh, ref.Row) + offY
}

func hexColor(c string) string {
	return strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(c), "#"))
}

func excelChartType(t workbook.ChartType) excelize.ChartType {
	switch t {
	case workbook.ChartLine:
		return excelize.Line
	case workbook.ChartBar:
		return excelize.Bar
	case workbook.ChartBarStacked:
		return excelize.BarStacked
	case workbook.ChartColumnStacked:
		return excelize.ColStacked
	case workbook.ChartArea:
		return excelize.Area
	case workbook.ChartAreaStacked:
		return excelize.AreaStacked
	case workbook.ChartColumnStacked100:
		return excelize.ColPercentStacked
	case workbook.ChartBarStacked100:
		return excelize.BarPercentStacked
	case workbook.ChartRadar:
		return excelize.Radar
	case workbook.ChartBubble:
		return excelize.Bubble
	case workbook.ChartFunnel:
		return excelize.Bar
	case workbook.ChartPie:
		return excelize.Pie
	case workbook.ChartDoughnut:
		return excelize.Doughnut
	case workbook.ChartScatter:
		return excelize.Scatter
	default:
		return excelize.Col
	}
}

func exportCharts(f *excelize.File, sh *workbook.Sheet) {
	q := coord.QuoteSheetName(sh.Name)
	for _, ch := range sh.Charts {
		rg := ch.DataRange.Normalize()
		row0, col0 := rg.Start.Row+1, rg.Start.Col+1
		if ch.FirstRowData {
			row0 = rg.Start.Row
		}
		if ch.FirstColData {
			col0 = rg.Start.Col
		}
		if row0 > rg.End.Row || col0 > rg.End.Col {
			continue
		}
		catRange := ""
		if !ch.FirstColData {
			catRange = fmt.Sprintf("%s!%s:%s", q,
				coord.CellRef{Row: row0, Col: rg.Start.Col}.String(),
				coord.CellRef{Row: rg.End.Row, Col: rg.Start.Col}.String())
		}
		var series []excelize.ChartSeries
		for c := col0; c <= rg.End.Col; c++ {
			name := ""
			if !ch.FirstRowData {
				name = fmt.Sprintf("%s!%s", q, coord.CellRef{Row: rg.Start.Row, Col: c}.String())
			}
			series = append(series, excelize.ChartSeries{
				Name:       name,
				Categories: catRange,
				Values: fmt.Sprintf("%s!%s:%s", q,
					coord.CellRef{Row: row0, Col: c}.String(),
					coord.CellRef{Row: rg.End.Row, Col: c}.String()),
			})
		}
		if ch.Type == workbook.ChartBubble && len(series) >= 2 {
			// Our layout: label column, then X, Y and (optionally) size columns.
			bs := excelize.ChartSeries{Name: series[1].Name, Categories: series[0].Values, Values: series[1].Values}
			if len(series) >= 3 {
				bs.Sizes = series[2].Values
			} else {
				bs.Sizes = series[1].Values
			}
			series = []excelize.ChartSeries{bs}
		}
		anchor, offX, offY := pixelToAnchor(sh, ch.X, ch.Y)
		if ch.X == 0 && ch.Y == 0 {
			anchor, offX, offY = coord.CellRef{Row: rg.Start.Row, Col: min(coord.MaxCols-1, rg.End.Col+2)}, 0, 0
		}
		spec := &excelize.Chart{
			Type:      excelChartType(ch.Type),
			Series:    series,
			Title:     excelize.ChartTitle{Paragraph: []excelize.RichTextRun{{Text: ch.Title}}},
			Format:    excelize.GraphicOptions{OffsetX: offX, OffsetY: offY},
			Dimension: excelize.ChartDimension{Width: uint(max(120, ch.Width)), Height: uint(max(90, ch.Height) * excelizeRowScale)},
			PlotArea:  excelize.ChartPlotArea{ShowVal: ch.ShowDataLabels},
		}
		if ch.Type == workbook.ChartDoughnut {
			spec.HoleSize = 55
		}
		if (ch.Type == workbook.ChartCombo || ch.SecondaryAxis) && len(series) >= 2 {
			spec.Type = excelize.Col
			spec.Series = series[:len(series)-1]
			secSpec := &excelize.Chart{
				Type:     excelize.Line,
				Series:   series[len(series)-1:],
				PlotArea: excelize.ChartPlotArea{ShowVal: ch.ShowDataLabels},
			}
			_ = f.AddChart(sh.Name, anchor.String(), spec, secSpec)
		} else {
			_ = f.AddChart(sh.Name, anchor.String(), spec)
		}
	}
}

func exportShapes(f *excelize.File, sh *workbook.Sheet) {
	for i, sp := range sh.Shapes {
		anchor, offX, offY := pixelToAnchor(sh, sp.X, sp.Y)
		kind := string(sp.Kind)
		name := fmt.Sprintf("Shape %d", i+1)
		fill, line := sp.Fill, sp.Line
		if sp.Kind == workbook.ShapeTextBox {
			kind, name = "rect", fmt.Sprintf("TextBox %d", i+1)
		}
		shape := &excelize.Shape{
			Cell:   anchor.String(),
			Type:   kind,
			Width:  uint(max(1, sp.Width)),
			Height: uint(max(1, sp.Height)),
			Format: excelize.GraphicOptions{Name: name, OffsetX: offX, OffsetY: offY},
		}
		// A non-zero transparency makes excelize write an explicit solidFill, which is also what it reads
		// back (a colour given only through the style reference is lost on reopen). "No fill" is written
		// as a fully transparent fill, since excelize would otherwise apply the theme's accent colour.
		if fill != "" {
			shape.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{hexColor(fill)}, Transparency: 1}
		} else if sp.Kind != workbook.ShapeLine {
			shape.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFFFFF"}, Transparency: 100}
		}
		if line != "" {
			shape.Line = excelize.LineOptions{Width: 1, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{hexColor(line)}}}
		}
		if sp.Text != "" {
			font := &excelize.Font{Size: sp.FontSize, Bold: sp.Bold, Italic: sp.Italic, Color: hexColor(sp.Color)}
			if font.Color == "" {
				font.Color = "000000"
			}
			shape.Paragraph = []excelize.RichTextRun{{Text: sp.Text, Font: font}}
		}
		_ = f.AddShape(sh.Name, shape)
	}
}

func exportSlicers(f *excelize.File, sh *workbook.Sheet) {
	for _, sl := range sh.Slicers {
		if sl.Kind != workbook.SlicerValues {
			continue
		}
		tableSheet := ""
		for _, t := range sh.Tables {
			if strings.EqualFold(t.Name, sl.TableName) {
				tableSheet = sh.Name
			}
		}
		if tableSheet == "" {
			continue
		}
		anchor, offX, offY := pixelToAnchor(sh, sl.X, sl.Y)
		_ = f.AddSlicer(sh.Name, &excelize.SlicerOptions{
			Name:       sl.Field,
			Cell:       anchor.String(),
			TableSheet: tableSheet,
			TableName:  sl.TableName,
			Caption:    sl.Caption,
			Width:      uint(max(100, sl.Width)),
			Height:     uint(max(80, sl.Height)),
			Format:     excelize.GraphicOptions{OffsetX: offX, OffsetY: offY},
		})
	}
}

func exportSparklines(f *excelize.File, sh *workbook.Sheet) {
	q := coord.QuoteSheetName(sh.Name)
	for _, sp := range sh.Sparklines {
		typ := "line"
		switch sp.Type {
		case workbook.SparklineColumn:
			typ = "column"
		case workbook.SparklineWinLoss:
			typ = "win_loss"
		}
		rg := sp.DataRange.Normalize()
		_ = f.AddSparkline(sh.Name, &excelize.SparklineOptions{
			Location:    []string{sp.Cell.String()},
			Range:       []string{q + "!" + rg.String()},
			Type:        typ,
			SeriesColor: hexColor(sp.Color),
			Negative:    typ != "line",
		})
	}
}

func exportHeaderFooter(f *excelize.File, sh *workbook.Sheet) {
	if sh.PageHF.Header == "" && sh.PageHF.Footer == "" {
		return
	}
	_ = f.SetHeaderFooter(sh.Name, &excelize.HeaderFooterOptions{
		OddHeader: sh.PageHF.Header,
		OddFooter: sh.PageHF.Footer,
	})
}

type timelineRecord struct {
	Sheet string              `json:"sheet"`
	Spec  workbook.SlicerSpec `json:"spec"`
}

func exportTimelines(f *excelize.File, wb *workbook.Workbook) {
	var recs []timelineRecord
	for _, sh := range wb.Sheets {
		for _, sl := range sh.Slicers {
			if sl.Kind == workbook.SlicerTimeline {
				recs = append(recs, timelineRecord{Sheet: sh.Name, Spec: sl})
			}
		}
	}
	if len(recs) == 0 {
		return
	}
	if raw, err := json.Marshal(recs); err == nil {
		_ = f.SetCustomProps(excelize.CustomProperty{Name: timelinesProp, Value: string(raw)})
	}
}

type watchRecord struct {
	ID    string `json:"id"`
	Sheet string `json:"sheet"`
	Cell  string `json:"cell"`
}

func exportWatches(f *excelize.File, wb *workbook.Workbook) {
	if len(wb.Watches) == 0 {
		return
	}
	recs := make([]watchRecord, 0, len(wb.Watches))
	for _, w := range wb.Watches {
		sh, err := wb.SheetByID(w.SheetID)
		if err != nil {
			continue
		}
		recs = append(recs, watchRecord{
			ID:    w.ID,
			Sheet: sh.Name,
			Cell:  coord.CellRef{Row: w.Row, Col: w.Col}.String(),
		})
	}
	if len(recs) == 0 {
		return
	}
	if raw, err := json.Marshal(recs); err == nil {
		_ = f.SetCustomProps(excelize.CustomProperty{Name: watchesProp, Value: string(raw)})
	}
}

type shapeGroupRecord struct {
	Sheet   string `json:"sheet"`
	Index   int    `json:"index"`
	GroupID string `json:"groupId"`
}

func exportShapeGroups(f *excelize.File, wb *workbook.Workbook) {
	var recs []shapeGroupRecord
	for _, sh := range wb.Sheets {
		for idx, sp := range sh.Shapes {
			if sp.GroupID != "" {
				recs = append(recs, shapeGroupRecord{Sheet: sh.Name, Index: idx, GroupID: sp.GroupID})
			}
		}
	}
	if len(recs) == 0 {
		return
	}
	if raw, err := json.Marshal(recs); err == nil {
		_ = f.SetCustomProps(excelize.CustomProperty{Name: shapeGroupsProp, Value: string(raw)})
	}
}

func importShapeGroups(f *excelize.File, wb *workbook.Workbook) {
	props, err := f.GetCustomProps()
	if err != nil {
		return
	}
	for _, p := range props {
		if p.Name != shapeGroupsProp {
			continue
		}
		raw, ok := p.Value.(string)
		if !ok {
			continue
		}
		var recs []shapeGroupRecord
		if json.Unmarshal([]byte(raw), &recs) != nil {
			continue
		}
		for _, rec := range recs {
			sh, err := wb.SheetByName(rec.Sheet)
			if err != nil || rec.Index < 0 || rec.Index >= len(sh.Shapes) || rec.GroupID == "" {
				continue
			}
			sh.Shapes[rec.Index].GroupID = rec.GroupID
		}
	}
}

type chartExtraRecord struct {
	Sheet          string             `json:"sheet"`
	Index          int                `json:"index"`
	Type           workbook.ChartType `json:"type"`
	ShowDataLabels bool               `json:"showDataLabels,omitempty"`
	ShowTrendline  bool               `json:"showTrendline,omitempty"`
	SecondaryAxis  bool               `json:"secondaryAxis,omitempty"`
}

func exportChartExtras(f *excelize.File, wb *workbook.Workbook) {
	var recs []chartExtraRecord
	for _, sh := range wb.Sheets {
		for idx, ch := range sh.Charts {
			isExtendedType := ch.Type == workbook.ChartCombo || ch.Type == workbook.ChartWaterfall ||
				ch.Type == workbook.ChartPareto || ch.Type == workbook.ChartHistogram || ch.Type == workbook.ChartBoxWhisker
			if isExtendedType || ch.ShowDataLabels || ch.ShowTrendline || ch.SecondaryAxis {
				recs = append(recs, chartExtraRecord{
					Sheet:          sh.Name,
					Index:          idx,
					Type:           ch.Type,
					ShowDataLabels: ch.ShowDataLabels,
					ShowTrendline:  ch.ShowTrendline,
					SecondaryAxis:  ch.SecondaryAxis,
				})
			}
		}
	}
	if len(recs) == 0 {
		return
	}
	if raw, err := json.Marshal(recs); err == nil {
		_ = f.SetCustomProps(excelize.CustomProperty{Name: chartExtrasProp, Value: string(raw)})
	}
}

func importChartExtras(f *excelize.File, wb *workbook.Workbook) {
	props, err := f.GetCustomProps()
	if err != nil {
		return
	}
	for _, p := range props {
		if p.Name != chartExtrasProp {
			continue
		}
		raw, ok := p.Value.(string)
		if !ok {
			continue
		}
		var recs []chartExtraRecord
		if json.Unmarshal([]byte(raw), &recs) != nil {
			continue
		}
		for _, rec := range recs {
			sh, err := wb.SheetByName(rec.Sheet)
			if err != nil || rec.Index < 0 || rec.Index >= len(sh.Charts) {
				continue
			}
			if workbook.ValidChartType(rec.Type) {
				sh.Charts[rec.Index].Type = rec.Type
			}
			sh.Charts[rec.Index].ShowDataLabels = rec.ShowDataLabels
			sh.Charts[rec.Index].ShowTrendline = rec.ShowTrendline
			sh.Charts[rec.Index].SecondaryAxis = rec.SecondaryAxis
		}
	}
}

// exportSheetObjects writes every floating object of sh. Tables must already be exported (slicers bind to them).
func exportSheetObjects(f *excelize.File, sh *workbook.Sheet) {
	exportCharts(f, sh)
	exportShapes(f, sh)
	exportSlicers(f, sh)
	exportSparklines(f, sh)
	exportHeaderFooter(f, sh)
}

// --- import ---

func importShapes(f *excelize.File, sh *workbook.Sheet, nextID *int) {
	shapes, err := f.GetShapes(sh.Name)
	if err != nil {
		return
	}
	for _, s := range shapes {
		ref, err := coord.ParseA1(s.Cell)
		if err != nil {
			continue
		}
		kind := workbook.ShapeKind(s.Type)
		if s.Type == "rect" && strings.HasPrefix(s.Format.Name, "TextBox") {
			kind = workbook.ShapeTextBox
		}
		if !workbook.ValidShapeKind(kind) {
			kind = workbook.ShapeRect // other preset geometries degrade to a rectangle with their text
		}
		x, y := anchorToPixel(sh, ref, 0, 0)
		*nextID++
		sp := workbook.ShapeSpec{
			ID:       fmt.Sprintf("shape-imp-%d", *nextID),
			Kind:     kind,
			X:        x,
			Y:        y,
			Width:    float64(s.Width),
			Height:   float64(s.Height),
			FontSize: 11,
		}
		if len(s.Fill.Color) > 0 && s.Fill.Color[0] != "" && s.Fill.Transparency < 100 {
			sp.Fill = "#" + hexColor(s.Fill.Color[0])
		}
		if len(s.Line.Fill.Color) > 0 && s.Line.Fill.Color[0] != "" {
			sp.Line = "#" + hexColor(s.Line.Fill.Color[0])
		}
		var text strings.Builder
		for _, run := range s.Paragraph {
			text.WriteString(run.Text)
			if run.Font != nil {
				if run.Font.Size > 0 {
					sp.FontSize = run.Font.Size
				}
				sp.Bold = sp.Bold || run.Font.Bold
				sp.Italic = sp.Italic || run.Font.Italic
				if run.Font.Color != "" && sp.Color == "" {
					sp.Color = "#" + hexColor(run.Font.Color)
				}
			}
		}
		sp.Text = text.String()
		sh.Shapes = append(sh.Shapes, sp)
	}
}

func importSlicers(f *excelize.File, sh *workbook.Sheet, nextID *int) {
	slicers, err := f.GetSlicers(sh.Name)
	if err != nil {
		return
	}
	for i, s := range slicers {
		if s.TableName == "" {
			continue // pivot-table slicers have no OpenGrid equivalent yet
		}
		field := s.Caption
		if field == "" {
			field = s.Name
		}
		x, y := rowHeaderPx+float64(i)*24, colHeaderPx+float64(i)*24
		if ref, err := coord.ParseA1(s.Cell); err == nil {
			x, y = anchorToPixel(sh, ref, 0, 0)
		}
		*nextID++
		sh.Slicers = append(sh.Slicers, workbook.SlicerSpec{
			ID:        fmt.Sprintf("slicer-imp-%d", *nextID),
			Kind:      workbook.SlicerValues,
			TableName: s.TableName,
			Field:     field,
			Caption:   s.Caption,
			X:         x,
			Y:         y,
			Width:     190,
			Height:    250,
			Level:     "month",
		})
	}
}

func importTimelines(f *excelize.File, wb *workbook.Workbook) {
	props, err := f.GetCustomProps()
	if err != nil {
		return
	}
	for _, p := range props {
		raw, ok := p.Value.(string)
		if p.Name != timelinesProp || !ok {
			continue
		}
		var recs []timelineRecord
		if json.Unmarshal([]byte(raw), &recs) != nil {
			return
		}
		for _, rec := range recs {
			if sh, err := wb.SheetByName(rec.Sheet); err == nil && rec.Spec.Kind == workbook.SlicerTimeline {
				sh.Slicers = append(sh.Slicers, rec.Spec)
			}
		}
	}
}

func importWatches(f *excelize.File, wb *workbook.Workbook) {
	props, err := f.GetCustomProps()
	if err != nil {
		return
	}
	for _, p := range props {
		raw, ok := p.Value.(string)
		if p.Name != watchesProp || !ok {
			continue
		}
		var recs []watchRecord
		if json.Unmarshal([]byte(raw), &recs) != nil {
			return
		}
		for idx, rec := range recs {
			sh, err := wb.SheetByName(rec.Sheet)
			if err != nil {
				continue
			}
			ref, err := coord.ParseA1(rec.Cell)
			if err != nil {
				continue
			}
			id := rec.ID
			if id == "" {
				id = fmt.Sprintf("watch-%d", idx+1)
			}
			wb.Watches = append(wb.Watches, workbook.WatchEntry{
				ID:      id,
				SheetID: sh.ID,
				Row:     ref.Row,
				Col:     ref.Col,
			})
		}
	}
}

// importXMLObjects turns charts and sparklines found in the raw worksheet XML into sheet objects.
// Only charts whose data is a contiguous block on the same sheet (categories in the first column,
// one series per following column) can be represented; others are skipped.
func importXMLObjects(sh *workbook.Sheet, meta worksheetXMLMeta, nextID *int) {
	for _, sp := range meta.sparklines {
		sheetName, rg, err := splitSheetRef(sp.ref)
		if err != nil || (sheetName != "" && !strings.EqualFold(sheetName, sh.Name)) {
			continue
		}
		cell, err := coord.ParseA1(sp.cell)
		if err != nil {
			continue
		}
		typ := workbook.SparklineLine
		switch sp.typ {
		case "column":
			typ = workbook.SparklineColumn
		case "stacked":
			typ = workbook.SparklineWinLoss
		}
		color := ""
		if len(sp.color) >= 6 {
			color = "#" + sp.color[len(sp.color)-6:]
		}
		sh.Sparklines[cell] = workbook.SparklineSpec{Cell: cell, DataRange: rg, Type: typ, Color: color}
	}
	for _, ch := range meta.charts {
		rg, firstRowData, firstColData, ok := chartDataRange(sh.Name, ch)
		if !ok {
			continue
		}
		x, y := anchorToPixel(sh, coord.CellRef{Row: ch.fromRow, Col: ch.fromCol}, ch.fromColOff, ch.fromRowOff)
		w, h := excelSpanPx(sh, ch)
		if ch.cx > 0 && ch.cy > 0 {
			w, h = ch.cx, ch.cy
		}
		*nextID++
		sh.Charts = append(sh.Charts, workbook.ChartSpec{
			ID:           fmt.Sprintf("chart-imp-%d", *nextID),
			SheetID:      sh.ID,
			Title:        ch.title,
			Type:         ch.typ,
			DataRange:    rg,
			FirstRowData: firstRowData,
			FirstColData: firstColData,
			X:            x,
			Y:            y,
			Width:        max(240, w),
			Height:       max(160, h),
		})
	}
}

// splitSheetRef parses "'My Sheet'!$A$1:$B$5" into the sheet name and range.
func splitSheetRef(ref string) (string, coord.RangeRef, error) {
	ref = strings.TrimSpace(strings.TrimPrefix(ref, "="))
	sheet := ""
	if i := strings.LastIndex(ref, "!"); i >= 0 {
		sheet = ref[:i]
		ref = ref[i+1:]
		if strings.HasPrefix(sheet, "'") && strings.HasSuffix(sheet, "'") && len(sheet) >= 2 {
			sheet = strings.ReplaceAll(sheet[1:len(sheet)-1], "''", "'")
		}
	}
	ref = strings.ReplaceAll(ref, "$", "")
	if !strings.Contains(ref, ":") {
		ref = ref + ":" + ref
	}
	rg, err := coord.ParseRangeA1(ref)
	return sheet, rg.Normalize(), err
}

func chartDataRange(sheetName string, ch xmlChart) (rg coord.RangeRef, firstRowData, firstColData, ok bool) {
	fail := func() (coord.RangeRef, bool, bool, bool) { return coord.RangeRef{}, false, false, false }
	if len(ch.values) == 0 || !workbook.ValidChartType(ch.typ) {
		return fail()
	}
	same := func(s string) bool { return s == "" || strings.EqualFold(s, sheetName) }
	var first coord.RangeRef
	for i, v := range ch.values {
		s, r, err := splitSheetRef(v)
		if err != nil || !same(s) || r.Start.Col != r.End.Col {
			return fail()
		}
		if i == 0 {
			first = r
		} else if r.Start.Row != first.Start.Row || r.End.Row != first.End.Row || r.Start.Col != first.Start.Col+int32(i) {
			return fail()
		}
	}
	firstRowData = !ch.hasNames
	firstColData = ch.categories == ""
	startRow := first.Start.Row
	if !firstRowData {
		startRow--
	}
	startCol := first.Start.Col
	if !firstColData {
		startCol--
	}
	if startRow < 0 || startCol < 0 {
		return fail()
	}
	if !firstColData {
		s, r, err := splitSheetRef(ch.categories)
		if err != nil || !same(s) || r.Start.Col != startCol || r.End.Col != startCol ||
			r.Start.Row != first.Start.Row || r.End.Row != first.End.Row {
			return fail()
		}
	}
	return coord.RangeRef{
		Start: coord.CellRef{Row: startRow, Col: startCol},
		End:   coord.CellRef{Row: first.End.Row, Col: first.Start.Col + int32(len(ch.values)-1)},
	}, firstRowData, firstColData, true
}
