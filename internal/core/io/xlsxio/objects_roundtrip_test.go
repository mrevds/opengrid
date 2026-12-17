package xlsxio

import (
	"bytes"
	"math"
	"testing"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func rng(a1 string) coord.RangeRef {
	rg, err := coord.ParseRangeA1(a1)
	if err != nil {
		panic(err)
	}
	return rg.Normalize()
}

func cell(a1 string) coord.CellRef {
	ref, err := coord.ParseA1(a1)
	if err != nil {
		panic(err)
	}
	return ref
}

// Everything the Insert tab creates must survive save → open: charts of every type at their
// position, shapes and text boxes, a table slicer, a timeline, sparklines and header/footer.
func TestInsertObjectsRoundTrip(t *testing.T) {
	wb := workbook.New()
	sh := wb.Sheets[0]
	rows := [][]any{
		{"Месяц", "Приход", "Расход", "Отдел"},
		{"Янв", 100.0, 80.0, "Продажи"},
		{"Фев", 120.0, -40.0, "Склад"},
		{"Мар", 90.0, 70.0, "Продажи"},
	}
	for r, row := range rows {
		for c, v := range row {
			ref := coord.CellRef{Row: int32(r), Col: int32(c)}
			switch x := v.(type) {
			case string:
				sh.Grid.SetValue(ref, value.String(x))
			case float64:
				sh.Grid.SetValue(ref, value.Number(x))
			}
		}
	}
	sh.Tables = append(sh.Tables, workbook.TableSpec{Name: "Sales", Range: rng("A1:D4"), HasHeaderRow: true, ShowRowStripes: true})

	types := []workbook.ChartType{
		workbook.ChartColumn, workbook.ChartColumnStacked, workbook.ChartBar, workbook.ChartBarStacked,
		workbook.ChartLine, workbook.ChartArea, workbook.ChartPie, workbook.ChartDoughnut,
		workbook.ChartColumnStacked100, workbook.ChartBarStacked100, workbook.ChartAreaStacked, workbook.ChartRadar,
	}
	for i, ct := range types {
		sh.Charts = append(sh.Charts, workbook.ChartSpec{
			ID: "c", SheetID: sh.ID, Title: string(ct), Type: ct, DataRange: rng("A1:C4"),
			X: rowHeaderPx + 5*workbook.DefaultColWidth + 10, Y: colHeaderPx + float64(i*20)*workbook.DefaultRowHeight + 6,
			Width: 400, Height: 250,
		})
	}
	sh.Shapes = []workbook.ShapeSpec{
		{ID: "s1", Kind: workbook.ShapeTextBox, X: rowHeaderPx + 2*workbook.DefaultColWidth, Y: colHeaderPx + 10*workbook.DefaultRowHeight,
			Width: 200, Height: 60, Text: "Проверено бухгалтером", Fill: "#FFFFFF", Line: "#000000", FontSize: 14, Bold: true},
		{ID: "s3", Kind: workbook.ShapeTextBox, X: 300, Y: 300, Width: 300, Height: 50, Text: "Без заливки", FontSize: 24},
		{ID: "s2", Kind: workbook.ShapeArrow, X: rowHeaderPx, Y: colHeaderPx + 14*workbook.DefaultRowHeight, Width: 120, Height: 40, Fill: "#2563EB"},
		{ID: "s4", Kind: "star5", X: 500, Y: 300, Width: 90, Height: 90, Fill: "#FDE68A", Text: "★"},
		{ID: "s5", Kind: "wedgeRoundRectCallout", X: 620, Y: 300, Width: 180, Height: 100, Fill: "#FEF08A", Text: "Уточнить"},
	}
	sh.Slicers = []workbook.SlicerSpec{
		{ID: "sl1", Kind: workbook.SlicerValues, TableName: "Sales", Field: "Отдел", Caption: "Отдел", X: 700, Y: 100, Width: 190, Height: 250},
		{ID: "tl1", Kind: workbook.SlicerTimeline, TableName: "Sales", Field: "Месяц", Caption: "Месяц", X: 700, Y: 400, Width: 420, Height: 130, From: "2026-01", To: "2026-03", Level: "month"},
	}
	sh.Sparklines[cell("E2")] = workbook.SparklineSpec{Cell: cell("E2"), DataRange: rng("B2:C2"), Type: workbook.SparklineColumn, Color: "#10B981"}
	sh.Sparklines[cell("E3")] = workbook.SparklineSpec{Cell: cell("E3"), DataRange: rng("B3:C3"), Type: workbook.SparklineWinLoss}
	sh.PageHF = workbook.PageHeaderFooter{Header: "&LООО Ромашка&RЛист &P из &N", Footer: "&C&D"}

	var buf bytes.Buffer
	if err := Write(&buf, wb); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	g := got.Sheets[0]

	if len(g.Charts) != len(types) {
		t.Fatalf("charts after reopen = %d, want %d", len(g.Charts), len(types))
	}
	byTitle := map[string]workbook.ChartSpec{}
	for _, ch := range g.Charts {
		byTitle[ch.Title] = ch
	}
	for i, ct := range types {
		ch, ok := byTitle[string(ct)]
		if !ok {
			t.Errorf("chart %s lost", ct)
			continue
		}
		if ch.Type != ct {
			t.Errorf("chart %s came back as %s", ct, ch.Type)
		}
		if ch.DataRange != rng("A1:C4") {
			t.Errorf("chart %s range = %s", ct, ch.DataRange)
		}
		want := sh.Charts[i]
		if math.Abs(ch.X-want.X) > 2 || math.Abs(ch.Y-want.Y) > 2 || math.Abs(ch.Width-want.Width) > 3 || math.Abs(ch.Height-want.Height) > 3 {
			t.Errorf("chart %s geometry = (%.0f,%.0f %.0fx%.0f), want (%.0f,%.0f %.0fx%.0f)",
				ct, ch.X, ch.Y, ch.Width, ch.Height, want.X, want.Y, want.Width, want.Height)
		}
	}

	if len(g.Shapes) != 5 {
		t.Fatalf("shapes = %+v", g.Shapes)
	}
	tb := g.Shapes[0]
	if tb.Kind != workbook.ShapeTextBox || tb.Text != "Проверено бухгалтером" || !tb.Bold || tb.FontSize != 14 {
		t.Errorf("text box = %+v", tb)
	}
	if g.Shapes[1].Fill != "" || g.Shapes[1].Text != "Без заливки" {
		t.Errorf("text box without fill came back as %+v", g.Shapes[1])
	}
	if g.Shapes[2].Kind != workbook.ShapeArrow || g.Shapes[2].Fill != "#2563EB" {
		t.Errorf("arrow = %+v", g.Shapes[2])
	}
	if g.Shapes[3].Kind != "star5" || g.Shapes[4].Kind != "wedgeRoundRectCallout" || g.Shapes[4].Text != "Уточнить" {
		t.Errorf("gallery shapes came back as %+v / %+v", g.Shapes[3], g.Shapes[4])
	}

	var slicer, timeline *workbook.SlicerSpec
	for i := range g.Slicers {
		switch g.Slicers[i].Kind {
		case workbook.SlicerValues:
			slicer = &g.Slicers[i]
		case workbook.SlicerTimeline:
			timeline = &g.Slicers[i]
		}
	}
	if slicer == nil || slicer.TableName != "Sales" || slicer.Field != "Отдел" {
		t.Errorf("slicer = %+v", slicer)
	}
	if timeline == nil || timeline.From != "2026-01" || timeline.Field != "Месяц" {
		t.Errorf("timeline = %+v", timeline)
	}

	if sp := g.Sparklines[cell("E2")]; sp.Type != workbook.SparklineColumn || sp.DataRange != rng("B2:C2") || sp.Color != "#10B981" {
		t.Errorf("column sparkline = %+v", sp)
	}
	if sp := g.Sparklines[cell("E3")]; sp.Type != workbook.SparklineWinLoss {
		t.Errorf("win/loss sparkline = %+v", sp)
	}
	if g.PageHF != sh.PageHF {
		t.Errorf("header/footer = %+v", g.PageHF)
	}
}

// A chart made in Excel on a regular data block opens as a live chart.
func TestImportExcelChart(t *testing.T) {
	f := excelize.NewFile()
	for i, row := range [][]any{{"", "Выручка"}, {"Q1", 10}, {"Q2", 30}, {"Q3", 20}} {
		_ = f.SetSheetRow("Sheet1", coord.CellRef{Row: int32(i), Col: 0}.String(), &row)
	}
	if err := f.AddChart("Sheet1", "D2", &excelize.Chart{
		Type: excelize.Line,
		Series: []excelize.ChartSeries{{
			Name: "Sheet1!$B$1", Categories: "Sheet1!$A$2:$A$4", Values: "Sheet1!$B$2:$B$4",
		}},
		Title: excelize.ChartTitle{Paragraph: []excelize.RichTextRun{{Text: "Выручка"}}},
	}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	wb, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	chs := wb.Sheets[0].Charts
	if len(chs) != 1 || chs[0].Type != workbook.ChartLine || chs[0].DataRange != rng("A1:B4") || chs[0].Title != "Выручка" {
		t.Fatalf("imported charts = %+v", chs)
	}
	if chs[0].SheetID != wb.Sheets[0].ID {
		t.Errorf("chart sheet id = %q", chs[0].SheetID)
	}
}
