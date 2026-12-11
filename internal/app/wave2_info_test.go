package app

import (
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
)

func infoEvalAt(t *testing.T, a *App, sid string, row, col int32, formula string) value.Value {
	t.Helper()
	if _, err := a.SetCellInput(sid, row, col, formula); err != nil {
		t.Fatalf("SetCellInput(%d,%d,%s): %v", row, col, formula, err)
	}
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	return sh.ValueAt(coord.CellRef{Row: row, Col: col})
}

func infoAssertStr(t *testing.T, a *App, sid, formula, want string) {
	t.Helper()
	got := evalFormula(t, a, sid, formula)
	if got.Kind != value.KindString || got.Str != want {
		t.Fatalf("%s: got %+v, want string %q", formula, got, want)
	}
}

func infoAssertBool(t *testing.T, a *App, sid, formula string, want bool) {
	t.Helper()
	got := evalFormula(t, a, sid, formula)
	if got.Kind != value.KindBool || got.Bool != want {
		t.Fatalf("%s: got %+v, want bool %v", formula, got, want)
	}
}

func TestWave2_4_CellAndInfo(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Populate test cells on Sheet1.
	if _, err := a.SetCellInput(sid, 1, 1, "42.5"); err != nil { // B2
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 2, 1, "hello"); err != nil { // B3
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 3, 1, "TRUE"); err != nil { // B4
		t.Fatal(err)
	}

	sh1, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatal(err)
	}
	// Custom column width on col 1 (B): 160 px -> round(160/8) = 20.
	sh1.SetColWidth(1, 160)

	// Styles for format and alignment prefix checks.
	setStyle := func(row, col int32, st style.Style) {
		ref := coord.CellRef{Row: row, Col: col}
		rec := sh1.Grid.GetRecord(ref)
		rec.StyleID = a.wb.Styles.Intern(st)
		sh1.Grid.SetRecord(ref, rec)
	}
	setStyle(1, 1, style.Style{NumFmt: "0.00", Align: style.Alignment{Horizontal: style.HAlignRight}})
	setStyle(2, 1, style.Style{NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignLeft}})
	setStyle(3, 1, style.Style{NumFmt: "0%", Align: style.Alignment{Horizontal: style.HAlignCenter}})
	setStyle(4, 1, style.Style{NumFmt: "0.00%"})
	setStyle(5, 1, style.Style{NumFmt: "$#,##0.00"})
	setStyle(6, 1, style.Style{NumFmt: "dd-mmm-yy"})
	setStyle(7, 1, style.Style{NumFmt: "d-mmm"})
	setStyle(8, 1, style.Style{NumFmt: "mmm-yy"})
	setStyle(9, 1, style.Style{NumFmt: "yyyy-mm-dd"})
	setStyle(10, 1, style.Style{NumFmt: "mm/dd"})

	// Unlock B2 so CELL("protect", B2) == 0 while B3 remains locked (1).
	if _, err := a.SetRangeUnlocked(sid, 1, 1, 1, 1, true); err != nil {
		t.Fatal(err)
	}

	// Add a second sheet to test cross-sheet address, sheetname, and INFO("numfile").
	addResp, err := a.AddSheet("Sheet2")
	if err != nil {
		t.Fatal(err)
	}
	sid2 := addResp.Meta.ActiveSheetID
	if _, err := a.SetCellInput(sid2, 3, 2, "99"); err != nil { // Sheet2!C4
		t.Fatal(err)
	}

	// Omitted reference uses current cell (E6 -> row 5, col 4 -> $E$6, row 6, col 5).
	gotAddr := infoEvalAt(t, a, sid, 5, 4, `=CELL("address")`)
	if gotAddr.Kind != value.KindString || gotAddr.Str != "$E$6" {
		t.Fatalf(`CELL("address") at E6: got %+v, want "$E$6"`, gotAddr)
	}
	gotRow := infoEvalAt(t, a, sid, 5, 4, `=CELL("ROW")`)
	if gotRow.Kind != value.KindNumber || gotRow.Num != 6 {
		t.Fatalf(`CELL("ROW") at E6: got %+v, want 6`, gotRow)
	}
	gotCol := infoEvalAt(t, a, sid, 5, 4, `=CELL("col")`)
	if gotCol.Kind != value.KindNumber || gotCol.Num != 5 {
		t.Fatalf(`CELL("col") at E6: got %+v, want 5`, gotCol)
	}

	// Range uses top-left cell; cross-sheet includes quoted sheet name.
	infoAssertStr(t, a, sid, `=CELL("address", B2:D5)`, "$B$2")
	infoAssertStr(t, a, sid, `=CELL("address", Sheet2!C4:E6)`, "'Sheet2'!$C$4")
	assertNumNear(t, a, sid, `=CELL("col", B2:D5)`, 2, 1e-9)
	assertNumNear(t, a, sid, `=CELL("row", B2:D5)`, 2, 1e-9)
	infoAssertStr(t, a, sid, `=CELL("sheetname", Sheet2!C4)`, "Sheet2")
	infoAssertStr(t, a, sid, `=CELL("sheetname", B2)`, "Sheet1")

	// Contents & type (empty cell returns 0 for contents and "b" for type).
	assertNumNear(t, a, sid, `=CELL("contents", B2)`, 42.5, 1e-9)
	infoAssertStr(t, a, sid, `=CELL("contents", B3)`, "hello")
	assertNumNear(t, a, sid, `=CELL("contents", Z9)`, 0, 1e-9)
	infoAssertStr(t, a, sid, `=CELL("type", Z9)`, "b")
	infoAssertStr(t, a, sid, `=CELL("type", B3)`, "l")
	infoAssertStr(t, a, sid, `=CELL("type", B2)`, "v")
	infoAssertStr(t, a, sid, `=CELL("type", B4)`, "v")

	// Width, prefix, protect.
	assertNumNear(t, a, sid, `=CELL("width", B2)`, 20, 1e-9)
	infoAssertStr(t, a, sid, `=CELL("prefix", B2)`, `"`)
	infoAssertStr(t, a, sid, `=CELL("prefix", B3)`, `'`)
	infoAssertStr(t, a, sid, `=CELL("prefix", B4)`, `^`)
	infoAssertStr(t, a, sid, `=CELL("prefix", Z9)`, "")
	assertNumNear(t, a, sid, `=CELL("protect", B2)`, 0, 1e-9)
	assertNumNear(t, a, sid, `=CELL("protect", B3)`, 1, 1e-9)

	// Format codes.
	infoAssertStr(t, a, sid, `=CELL("format", Z9)`, "G")
	infoAssertStr(t, a, sid, `=CELL("format", B2)`, "F2")
	infoAssertStr(t, a, sid, `=CELL("format", B3)`, ",2")
	infoAssertStr(t, a, sid, `=CELL("format", B4)`, "P0")
	infoAssertStr(t, a, sid, `=CELL("format", B5)`, "P2")
	infoAssertStr(t, a, sid, `=CELL("format", B6)`, "C2")
	infoAssertStr(t, a, sid, `=CELL("format", B7)`, "D1")
	infoAssertStr(t, a, sid, `=CELL("format", B8)`, "D2")
	infoAssertStr(t, a, sid, `=CELL("format", B9)`, "D3")
	infoAssertStr(t, a, sid, `=CELL("format", B10)`, "D4")
	infoAssertStr(t, a, sid, `=CELL("format", B11)`, "D5")

	// Filename when unsaved is empty string; INFO("directory") is ".".
	infoAssertStr(t, a, sid, `=CELL("filename", B2)`, "")
	infoAssertStr(t, a, sid, `=INFO("directory")`, ".")
	assertNumNear(t, a, sid, `=INFO("numfile")`, 2, 1e-9)
	infoAssertStr(t, a, sid, `=INFO("origin")`, "$A$1")
	infoAssertStr(t, a, sid, `=INFO("recalc")`, "Automatic")
	infoAssertStr(t, a, sid, `=INFO("release")`, "16.0")

	osVer := evalFormula(t, a, sid, `=INFO("osversion")`)
	if osVer.Kind != value.KindString || !strings.Contains(osVer.Str, "OpenGrid") {
		t.Fatalf(`INFO("osversion"): got %+v`, osVer)
	}
	wantSys := "pcdos"
	if runtime.GOOS == "darwin" {
		wantSys = "mac"
	}
	infoAssertStr(t, a, sid, `=INFO("system")`, wantSys)

	// Save workbook and re-check CELL("filename") and INFO("directory").
	saveDir := t.TempDir()
	savePath := filepath.Join(saveDir, "book_info.xlsx")
	if _, err := a.SaveFile(savePath); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	wantFilename := filepath.Join(saveDir, "[book_info.xlsx]") + "Sheet1"
	infoAssertStr(t, a, sid, `=CELL("filename", B2)`, wantFilename)
	infoAssertStr(t, a, sid, `=MID(CELL("filename", B2), SEARCH("]", CELL("filename", B2))+1, 255)`, "Sheet1")
	infoAssertStr(t, a, sid, `=INFO("directory")`, saveDir)

	// Error cases for CELL and INFO.
	assertErrCode(t, a, sid, `=CELL("unknown", B2)`, value.ErrValue)
	assertErrCode(t, a, sid, `=CELL("address", 123)`, value.ErrValue)
	assertErrCode(t, a, sid, `=CELL()`, value.ErrValue)
	assertErrCode(t, a, sid, `=INFO("bogus")`, value.ErrValue)
	assertErrCode(t, a, sid, `=INFO()`, value.ErrValue)
}

func TestWave2_4_IsRefAndAreas(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID
	if _, err := a.AddSheet("Sheet2"); err != nil {
		t.Fatal(err)
	}

	// Setup a defined name, a structured table, and a spilling dynamic array.
	if _, err := a.SetCellInput(sid, 0, 1, "Name"); err != nil { // B1
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 0, 2, "Amount"); err != nil { // C1
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 1, 1, "Item1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 1, 2, "100"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTable(sid, "SalesTbl", 0, 1, 1, 2, false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DefineName("MyRange", "=Sheet1!$B$1:$C$2"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DefineName("MyConst", "=42"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 4, 1, "=SEQUENCE(2)"); err != nil { // B5#
		t.Fatal(err)
	}

	// ISREF TRUE cases.
	infoAssertBool(t, a, sid, "=ISREF(B1)", true)
	infoAssertBool(t, a, sid, "=ISREF(B1:C2)", true)
	infoAssertBool(t, a, sid, "=ISREF((B1:C2))", true)
	infoAssertBool(t, a, sid, "=ISREF(Sheet2!A1)", true)
	infoAssertBool(t, a, sid, "=ISREF(Sheet1:Sheet2!B1)", true)
	infoAssertBool(t, a, sid, "=ISREF((B1, C2:D3))", true)
	infoAssertBool(t, a, sid, "=ISREF(SalesTbl[Amount])", true)
	infoAssertBool(t, a, sid, "=ISREF(B5#)", true)
	infoAssertBool(t, a, sid, "=ISREF(MyRange)", true)
	infoAssertBool(t, a, sid, `=ISREF(INDIRECT("B1"))`, true)
	infoAssertBool(t, a, sid, `=ISREF(INDIRECT("Sheet2!A1:B2"))`, true)
	infoAssertBool(t, a, sid, "=ISREF(OFFSET(B1, 1, 1))", true)
	infoAssertBool(t, a, sid, "=ISREF(INDEX(B1:C2, 2, 2))", true)
	infoAssertBool(t, a, sid, "=ISREF(B1:C3 C1:D2)", true) // non-empty intersection

	// ISREF FALSE cases (literals, expressions, invalid refs, #REF!).
	infoAssertBool(t, a, sid, "=ISREF(42)", false)
	infoAssertBool(t, a, sid, `=ISREF("B1")`, false)
	infoAssertBool(t, a, sid, "=ISREF(TRUE)", false)
	infoAssertBool(t, a, sid, "=ISREF(B2+1)", false)
	infoAssertBool(t, a, sid, "=ISREF(#REF!)", false)
	infoAssertBool(t, a, sid, "=ISREF(NoSuchSheet!A1)", false)
	infoAssertBool(t, a, sid, "=ISREF(MyConst)", false)
	infoAssertBool(t, a, sid, `=ISREF(INDIRECT("not a ref!!!"))`, false)
	infoAssertBool(t, a, sid, `=ISREF(INDIRECT("NoSuchSheet!A1"))`, false)
	infoAssertBool(t, a, sid, "=ISREF(OFFSET(B1, -1, 0))", false)
	infoAssertBool(t, a, sid, "=ISREF(INDEX(B1:C2, 99, 1))", false)
	infoAssertBool(t, a, sid, "=ISREF(B1:B2 D1:D2)", false) // empty intersection

	// AREAS tests.
	assertNumNear(t, a, sid, "=AREAS(B1)", 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS(B1:C2)", 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS((B1:C2))", 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS((B1, C2:D3, E4))", 3, 1e-9)
	assertNumNear(t, a, sid, "=AREAS(B5#)", 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS(SalesTbl[Amount])", 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS(MyRange)", 1, 1e-9)
	assertNumNear(t, a, sid, `=AREAS(INDIRECT("B1:C2"))`, 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS(OFFSET(B1, 1, 0, 2, 1))", 1, 1e-9)
	assertNumNear(t, a, sid, "=AREAS(INDEX(B1:C2, 1, 2))", 1, 1e-9)

	// AREAS error cases.
	assertErrCode(t, a, sid, "=AREAS(123)", value.ErrValue)
	assertErrCode(t, a, sid, `=AREAS("B1")`, value.ErrValue)
	assertErrCode(t, a, sid, "=AREAS(B1+1)", value.ErrValue)
	assertErrCode(t, a, sid, "=AREAS(NoSuchSheet!A1)", value.ErrRef)
}

func TestWave2_4_GetPivotData(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Build source sales table on Sheet1 (A1:D7).
	rows := [][]string{
		{"Region", "Product", "Quarter", "Sales"},
		{"North", "Widget", "Q1", "100"},
		{"North", "Widget", "Q2", "150"},
		{"North", "Gadget", "Q1", "200"},
		{"South", "Widget", "Q1", "300"},
		{"South", "Gadget", "Q2", "400"},
		{"South", "Gadget", "Q2", "50"},
	}
	for r, row := range rows {
		for c, val := range row {
			if _, err := a.SetCellInput(sid, int32(r), int32(c), val); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Pivot 1: Simple 1D pivot (Region -> SUM of Sales).
	resp1, err := a.CreatePivot(dto.PivotRequest{
		SourceSheetID:  sid,
		R1:             0,
		C1:             0,
		R2:             6,
		C2:             3,
		RowFieldCol:    0,
		SubRowFieldCol: -1,
		ColFieldCol:    -1,
		ValueFieldCol:  3,
		FilterFieldCol: -1,
		Agg:            "SUM",
	})
	if err != nil {
		t.Fatalf("CreatePivot 1D: %v", err)
	}
	piv1Sh, err := a.wb.SheetByID(resp1.Meta.ActiveSheetID)
	if err != nil {
		t.Fatal(err)
	}
	piv1Ref := piv1Sh.Name + "!A1"

	assertPivotNum := func(formula string, want float64) {
		t.Helper()
		got := infoEvalAt(t, a, sid, 0, 6, formula) // G1, outside A1:D7 source table
		if got.Kind != value.KindNumber {
			t.Fatalf("%s: got %+v, want number %.8f", formula, got, want)
		}
		if math.Abs(got.Num-want) > 1e-9 {
			t.Fatalf("%s: got %.10f, want %.10f", formula, got.Num, want)
		}
	}
	assertPivotErr := func(formula string, want value.ErrorCode) {
		t.Helper()
		got := infoEvalAt(t, a, sid, 0, 6, formula) // G1, outside A1:D7 source table
		if got.Kind != value.KindError || got.Err != want {
			t.Fatalf("%s: got %+v, want error %v", formula, got, want)
		}
	}

	// Grand total (100+150+200+300+400+50 = 1200), accepting Sales, Sum of Sales, SUM.
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv1Ref+`)`, 1200)
	assertPivotNum(`=GETPIVOTDATA("Sum of Sales", `+piv1Ref+`)`, 1200)
	assertPivotNum(`=GETPIVOTDATA("SUM", `+piv1Ref+`)`, 1200)
	// Row lookup (case-insensitive).
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv1Ref+`, "Region", "North")`, 450)
	assertPivotNum(`=GETPIVOTDATA("sales", `+piv1Ref+`, "region", "south")`, 750)

	// Pivot 2: 2-level row (Region + Product) x column (Quarter) -> SUM of Sales.
	resp2, err := a.CreatePivot(dto.PivotRequest{
		SourceSheetID:  sid,
		R1:             0,
		C1:             0,
		R2:             6,
		C2:             3,
		RowFieldCol:    0,
		SubRowFieldCol: 1,
		ColFieldCol:    2,
		ValueFieldCol:  3,
		FilterFieldCol: -1,
		Agg:            "SUM",
	})
	if err != nil {
		t.Fatalf("CreatePivot 2D: %v", err)
	}
	piv2Sh, err := a.wb.SheetByID(resp2.Meta.ActiveSheetID)
	if err != nil {
		t.Fatal(err)
	}
	piv2Ref := piv2Sh.Name + "!A1"

	// Grand Total across all dimensions.
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`)`, 1200)
	// Column total (Q1 = 100+200+300 = 600, Q2 = 150+400+50 = 600).
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Quarter", "Q1")`, 600)
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Quarter", "Q2")`, 600)
	// Primary row subtotal (North = 450; North + Q1 = 300).
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Region", "North")`, 450)
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Region", "North", "Quarter", "Q1")`, 300)
	// Row + SubRow total across all quarters (North + Widget = 250).
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Region", "North", "Product", "Widget")`, 250)
	// Full 3-way intersection (South + Gadget + Q2 = 450, North + Widget + Q2 = 150).
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Region", "South", "Product", "Gadget", "Quarter", "Q2")`, 450)
	assertPivotNum(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Quarter", "Q2", "Product", "Widget", "Region", "North")`, 150)

	// Error cases.
	assertPivotErr(`=GETPIVOTDATA("Sales", Sheet1!A1)`, value.ErrRef)                        // not a pivot sheet
	assertPivotErr(`=GETPIVOTDATA("UnknownField", `+piv1Ref+`)`, value.ErrRef)               // bad data_field
	assertPivotErr(`=GETPIVOTDATA("Sales", `+piv1Ref+`, "Region", "West")`, value.ErrRef)    // missing item
	assertPivotErr(`=GETPIVOTDATA("Sales", `+piv1Ref+`, "BadField", "North")`, value.ErrRef) // unknown field
	assertPivotErr(`=GETPIVOTDATA("Sales", `+piv1Ref+`, "Region")`, value.ErrValue)          // unpaired field
	assertPivotErr(`=GETPIVOTDATA("Sales", `+piv2Ref+`, "Quarter", "Q9")`, value.ErrRef)     // missing col item
}

func TestWave2_4_ExtraMathAndBahtText(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// --- ERF, ERF.PRECISE, ERFC, ERFC.PRECISE ---
	assertNumNear(t, a, sid, "=ERF(0)", 0, 1e-12)
	assertNumNear(t, a, sid, "=ERF(0.745)", math.Erf(0.745), 1e-9)
	assertNumNear(t, a, sid, "=ERF(1)", math.Erf(1), 1e-9)
	assertNumNear(t, a, sid, "=ERF(-1)", math.Erf(-1), 1e-9)
	assertNumNear(t, a, sid, "=ERF(0.5, 1.5)", math.Erf(1.5)-math.Erf(0.5), 1e-9)
	assertNumNear(t, a, sid, "=ERF.PRECISE(0.745)", math.Erf(0.745), 1e-9)
	assertNumNear(t, a, sid, "=ERF.PRECISE(-0.5)", math.Erf(-0.5), 1e-9)
	assertNumNear(t, a, sid, "=ERFC(0)", 1, 1e-12)
	assertNumNear(t, a, sid, "=ERFC(1)", math.Erfc(1), 1e-9)
	assertNumNear(t, a, sid, "=ERFC.PRECISE(1)", math.Erfc(1), 1e-9)
	assertNumNear(t, a, sid, "=ERF(0.8)+ERFC(0.8)", 1, 1e-12)
	assertErrCode(t, a, sid, "=ERF()", value.ErrValue)
	assertErrCode(t, a, sid, "=ERF.PRECISE(1, 2)", value.ErrValue)

	// --- ACOT & ACOTH ---
	assertNumNear(t, a, sid, "=ACOT(0)", math.Pi/2, 1e-12)
	assertNumNear(t, a, sid, "=ACOT(1)", math.Pi/4, 1e-12)
	assertNumNear(t, a, sid, "=ACOT(2)", 0.4636476090008061, 1e-9)
	assertNumNear(t, a, sid, "=ACOT(-1)", 3*math.Pi/4, 1e-12)
	assertNumNear(t, a, sid, "=ACOT(-2)", math.Pi/2-math.Atan(-2), 1e-9)
	assertNumNear(t, a, sid, "=ACOTH(6)", 0.16823611831060645, 1e-9)
	assertNumNear(t, a, sid, "=ACOTH(-6)", -0.16823611831060645, 1e-9)
	assertNumNear(t, a, sid, "=ACOTH(2)", 0.5*math.Log(3), 1e-9)
	assertErrCode(t, a, sid, "=ACOTH(1)", value.ErrNum)
	assertErrCode(t, a, sid, "=ACOTH(-1)", value.ErrNum)
	assertErrCode(t, a, sid, "=ACOTH(0)", value.ErrNum)
	assertErrCode(t, a, sid, "=ACOTH(0.5)", value.ErrNum)

	// --- SERIESSUM ---
	// 1*2^1 + 2*2^3 + 3*2^5 = 2 + 16 + 96 = 114
	assertNumNear(t, a, sid, "=SERIESSUM(2, 1, 2, {1, 2, 3})", 114, 1e-9)
	// Taylor series for cos(pi/4): 1 - x^2/2! + x^4/4! - x^6/6!
	if _, err := a.SetCellInput(sid, 0, 1, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 1, 1, "=-1/FACT(2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 2, 1, "=1/FACT(4)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 3, 1, "=-1/FACT(6)"); err != nil {
		t.Fatal(err)
	}
	assertNumNear(t, a, sid, "=SERIESSUM(PI()/4, 0, 2, B1:B4)", math.Cos(math.Pi/4), 1e-5)

	// Empty cell inside coefficient range must count as 0 without shifting powers:
	// C1=1, C2=(empty), C3=2 -> 1*2^0 + 0*2^1 + 2*2^2 = 1 + 0 + 8 = 9.
	if _, err := a.SetCellInput(sid, 0, 2, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetCellInput(sid, 2, 2, "2"); err != nil {
		t.Fatal(err)
	}
	assertNumNear(t, a, sid, "=SERIESSUM(2, 0, 1, C1:C3)", 9, 1e-9)
	assertNumNear(t, a, sid, "=SERIESSUM(3, 2, 1, 5)", 45, 1e-9)
	assertErrCode(t, a, sid, "=SERIESSUM(0, -1, 1, {1})", value.ErrDiv0)
	assertErrCode(t, a, sid, `=SERIESSUM(2, 0, 1, {"bad"})`, value.ErrValue)

	// --- BAHTTEXT ---
	// Official Microsoft Excel example: BAHTTEXT(1234) = "หนึ่งพันสองร้อยสามสิบสี่บาทถ้วน"
	infoAssertStr(t, a, sid, "=BAHTTEXT(1234)", "หนึ่งพันสองร้อยสามสิบสี่บาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(0)", "ศูนย์บาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(1)", "หนึ่งบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(10)", "สิบบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(11)", "สิบเอ็ดบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(21)", "ยี่สิบเอ็ดบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(101)", "หนึ่งร้อยเอ็ดบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(123.5)", "หนึ่งร้อยยี่สิบสามบาทห้าสิบสตางค์")
	infoAssertStr(t, a, sid, "=BAHTTEXT(0.25)", "ยี่สิบห้าสตางค์")
	infoAssertStr(t, a, sid, "=BAHTTEXT(-320)", "ลบสามร้อยยี่สิบบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(1000001)", "หนึ่งล้านเอ็ดบาทถ้วน")
	infoAssertStr(t, a, sid, "=BAHTTEXT(21000000)", "ยี่สิบเอ็ดล้านบาทถ้วน")
	assertErrCode(t, a, sid, `=BAHTTEXT("abc")`, value.ErrValue)
	assertErrCode(t, a, sid, "=BAHTTEXT(1E15)", value.ErrNum)
}
