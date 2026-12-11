package app

import (
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/app/settings"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/numfmt"
)

func TestFindReplaceWorkbookRegex(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	s1 := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.AddSheet("Бета"); err != nil {
		t.Fatal(err)
	}
	meta := a.GetWorkbookMeta()
	s2 := meta.Sheets[1].ID
	inputs := map[string][]string{
		s1: {"ООО Альфа", "ооо Гамма", "=\"ООО \"&\"Дельта\""},
		s2: {"Заказ 2024-03-15", "ООО Бета"},
	}
	for sid, vals := range inputs {
		for i, v := range vals {
			if _, err := a.SetCellInput(sid, int32(i), 0, v); err != nil {
				t.Fatal(err)
			}
		}
	}

	hits, err := a.FindAll(dto.FindRequest{SheetID: s1, Query: "ооо", AllSheets: true})
	if err != nil {
		t.Fatal(err)
	}
	// A1, A2, A3 (formula value) on sheet 1, then A2 on Бета.
	if len(hits) != 4 || hits[3].SheetName != "Бета" || hits[3].Addr != "A2" {
		t.Fatalf("hits %+v", hits)
	}
	if hits, _ := a.FindAll(dto.FindRequest{SheetID: s1, Query: "ооо", MatchCase: true}); len(hits) != 1 {
		t.Fatalf("match case hits %+v", hits)
	}
	if _, err := a.FindAll(dto.FindRequest{SheetID: s1, Query: "(", Regex: true}); err == nil {
		t.Fatal("bad regex must fail")
	}

	// Regex replace with a group across the workbook: dates become dd.mm.yyyy.
	res, err := a.ReplaceAll(dto.FindRequest{SheetID: s1, Query: `(\d{4})-(\d{2})-(\d{2})`, Replace: "$3.$2.$1", Regex: true, AllSheets: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 {
		t.Fatalf("replaced %d", res.Count)
	}
	sh2, _ := a.wb.SheetByID(s2)
	if got := sh2.RawInputAt(coord.CellRef{Row: 0, Col: 0}); got != "Заказ 15.03.2024" {
		t.Fatalf("got %q", got)
	}

	// Case-insensitive plain replace also rewrites the formula text, in one undo step.
	res, err = a.ReplaceAll(dto.FindRequest{SheetID: s1, Query: "ооо", Replace: "АО", AllSheets: false})
	if err != nil {
		t.Fatal(err)
	}
	sh1, _ := a.wb.SheetByID(s1)
	if res.Count != 3 || sh1.RawInputAt(coord.CellRef{Row: 1, Col: 0}) != "АО Гамма" ||
		sh1.RawInputAt(coord.CellRef{Row: 2, Col: 0}) != `="АО "&"Дельта"` {
		t.Fatalf("count %d, A2 %q, A3 %q", res.Count, sh1.RawInputAt(coord.CellRef{Row: 1, Col: 0}), sh1.RawInputAt(coord.CellRef{Row: 2, Col: 0}))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := sh1.RawInputAt(coord.CellRef{Row: 0, Col: 0}); got != "ООО Альфа" {
		t.Fatalf("undo: %q", got)
	}
}

func TestPasteHTMLKeepsFormattingAndUndoesInOneStep(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	frag := `<style>.xl1{font-weight:700;background:#FFFF00}.xl2{mso-number-format:"0\.0%"}</style>` +
		`<table><tr><td class=xl1 colspan=2>Альфа</td></tr><tr><td class=xl2 x:num="0.125">12,5%</td><td>Бета</td></tr></table>`
	res, err := a.PasteHTML(sid, 2, 1, frag)
	if err != nil || !res.Handled || res.Rows != 2 || res.Cols != 2 {
		t.Fatalf("res %+v err %v", res, err)
	}
	sh, _ := a.wb.SheetByID(sid)
	b3 := coord.CellRef{Row: 2, Col: 1}
	if st := a.wb.Styles.Get(sh.Grid.GetRecord(b3).StyleID); !st.Font.Bold || st.FillColor != "#FFFF00" {
		t.Fatalf("B3 style %+v", st)
	}
	if _, ok := sh.FindMerge(coord.CellRef{Row: 2, Col: 2}); !ok {
		t.Fatal("B3:C3 not merged")
	}
	b4 := coord.CellRef{Row: 3, Col: 1}
	if v := sh.ValueAt(b4); v.Num != 0.125 {
		t.Fatalf("B4 value %+v", v)
	}
	if st := a.wb.Styles.Get(sh.Grid.GetRecord(b4).StyleID); st.NumFmt != "0.0%" {
		t.Fatalf("B4 numfmt %q", st.NumFmt)
	}
	if res, _ := a.PasteHTML(sid, 0, 0, "<p>без таблицы</p>"); res.Handled {
		t.Fatal("text without a table must fall back to plain paste")
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if sh.Grid.Count() != 0 || len(sh.Merges) != 0 {
		t.Fatalf("undo left %d cells, %d merges", sh.Grid.Count(), len(sh.Merges))
	}
}

func TestNumberLocaleSetting(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	t.Cleanup(func() { numfmt.SetRussianDisplay(false) })
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.SetCellInput(sid, 0, 0, "1 234,5"); err != nil {
		t.Fatal(err)
	}
	fmtCode := "#,##0.00"
	if _, err := a.ApplyStylePatch(sid, 0, 0, 0, 0, dto.StylePatch{NumFmt: &fmtCode}); err != nil {
		t.Fatal(err)
	}
	display := func() string {
		vp, err := a.GetViewport(dto.ViewportRequest{SheetID: sid, EndRow: 1, EndCol: 1})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range vp.Cells {
			if c.Row == 0 && c.Col == 0 {
				return c.Display
			}
		}
		return ""
	}
	if got := display(); got != "1,234.50" {
		t.Fatalf("en display %q", got)
	}
	s := a.GetSettings()
	s.NumberLocale = settings.LocaleRU
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := display(); got != "1 234,50" {
		t.Fatalf("ru display %q", got)
	}
	s.NumberLocale = "de"
	if _, err := a.SaveSettings(s); err == nil {
		t.Fatal("unknown locale must be rejected")
	}
}
