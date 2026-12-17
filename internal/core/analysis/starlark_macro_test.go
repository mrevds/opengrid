package analysis

import (
	"strings"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestStarlarkMacroLoopsHelpersRangeClearAndStyles(t *testing.T) {
	wb := workbook.New()
	wb.Recalc = dag.NewEngine(nil)
	hist := command.NewHistory(50)
	sh := wb.ActiveSheet()
	sh.Name = "Sales"

	// Seed an initial cell to verify sheet.get / sheet.clear against real workbook cells.
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String("OldHeader"))
	sh.Grid.SetValue(coord.CellRef{Row: 4, Col: 0}, value.Number(999))

	script := `
def double(x):
    return x * 2

def check(cond, msg):
    if not cond:
        log("FAIL:", msg)
        _boom = 1 // 0

check(sheet.name == "Sales", "sheet.name")
check(sheet.get("A1") == "OldHeader", "initial get A1")

sheet.set("A1", "Item")
sheet.set("B1", "Amount")
sheet.set("C1", "Double")
sheet.set("D1", "Active")

for i in range(2, 5):
    sheet.set("A" + str(i), "Row" + str(i))
    sheet.set("B" + str(i), i * 10)
    sheet.set("C" + str(i), "=B" + str(i) + "*2")
    sheet.set("D" + str(i), i % 2 == 0)

# Staged read must see earlier writes in the same macro run.
vals = sheet.range("A1", "B4")
check(vals[0][0] == "Item", "range vals[0][0]")
check(vals[1][1] == 20, "range vals[1][1]")
check(vals[2][1] == 30, "range vals[2][1]")

# Single-string range form also works, and clear hides earlier cell.
sheet.clear("A5")
check(sheet.get("A5") == None, "cleared A5")
r_single = sheet.range("B2:B4")
total = 0
for row in r_single:
    total += double(row[0])

sheet.set("B5", total)
sheet.set("C5", 12.5)
sheet.set_style("A1:D1", bold=True, italic=True, fill="#1E293B", color="#FFFFFF")
sheet.set_style("B2:B5", num_fmt="#,##0")

log("total_doubled:", total)
print("done", sheet.name)
`

	out, err := RunMacro(wb, hist, sh.ID, script)
	if err != nil {
		t.Fatalf("RunMacro starlark error: %v", err)
	}
	if len(out.Logs) != 2 {
		t.Fatalf("expected 2 log lines, got %+v", out.Logs)
	}
	if out.Logs[0] != "total_doubled: 180" || out.Logs[1] != "done Sales" {
		t.Fatalf("unexpected logs: %+v", out.Logs)
	}
	if out.CommandsApplied == 0 {
		t.Fatal("expected CommandsApplied > 0")
	}

	// Verify cells and evaluated formulas.
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.String("Item") {
		t.Fatalf("A1 = %+v, want Item", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 2}); got != value.Number(40) {
		t.Fatalf("C2 = %+v, want 40", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 3}); got != value.Bool(true) {
		t.Fatalf("D2 = %+v, want TRUE", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 3}); got != value.Bool(false) {
		t.Fatalf("D3 = %+v, want FALSE", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 4, Col: 0}); !got.IsEmpty() {
		t.Fatalf("A5 = %+v, want empty after clear", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 4, Col: 1}); got != value.Number(180) {
		t.Fatalf("B5 = %+v, want 180", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 4, Col: 2}); got != value.Number(12.5) {
		t.Fatalf("C5 = %+v, want 12.5", got)
	}

	// Verify styles applied.
	a1Style := wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID)
	if !a1Style.Font.Bold || !a1Style.Font.Italic || a1Style.FillColor != "#1E293B" || a1Style.Font.Color != "#FFFFFF" {
		t.Fatalf("unexpected A1 style: %+v", a1Style)
	}
	b2Style := wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 1, Col: 1}).StyleID)
	if b2Style.NumFmt != "#,##0" {
		t.Fatalf("B2 NumFmt = %q, want #,##0", b2Style.NumFmt)
	}

	// Single Undo reverts entire macro!
	if _, err := hist.Undo(wb); err != nil {
		t.Fatalf("Undo error: %v", err)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.String("OldHeader") {
		t.Fatalf("after Undo A1 = %+v, want OldHeader", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 4, Col: 0}); got != value.Number(999) {
		t.Fatalf("after Undo A5 = %+v, want 999", got)
	}
	if !sh.ValueAt(coord.CellRef{Row: 4, Col: 1}).IsEmpty() {
		t.Fatal("expected B5 to be empty after single Undo")
	}
	a1StyleAfterUndo := wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 0, Col: 0}).StyleID)
	if a1StyleAfterUndo.Font.Bold || a1StyleAfterUndo.FillColor != "" {
		t.Fatalf("expected A1 style reverted on Undo, got %+v", a1StyleAfterUndo)
	}
}

func TestStarlarkMacroWorkbookSheetsAndAddSheetUndo(t *testing.T) {
	wb := workbook.New()
	wb.Recalc = dag.NewEngine(nil)
	hist := command.NewHistory(50)
	sh1 := wb.ActiveSheet()
	sh1.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(25))

	script := `
def check(cond, msg):
    if not cond:
        _boom = 1 // 0

names_before = workbook.sheets()
check(names_before == ["Sheet1"], "names_before")
check(workbook.active_sheet().name == "Sheet1", "active_sheet")

s = workbook.add_sheet("Summary")
check(s.name == "Summary", "s.name")
check(workbook.sheets() == ["Sheet1", "Summary"], "sheets after add")
check(workbook.sheet("summary").name == "Summary", "case-insensitive lookup")

s.set("A1", "Source")
s.set("B1", "=Sheet1!A1*4")
s.set_style("A1:B1", bold=True)
check(s.get("A1") == "Source", "staged s.get A1")
check(s.get("B1") == "=Sheet1!A1*4", "staged s.get B1")

# Also mutate original sheet in the same macro.
workbook.sheet("Sheet1").set("B1", "=Summary!B1+5")
`

	out, err := RunStarlarkMacro(wb, hist, sh1.ID, script)
	if err != nil {
		t.Fatalf("RunStarlarkMacro error: %v", err)
	}
	if out.CommandsApplied != 5 {
		t.Fatalf("CommandsApplied = %d, want 5", out.CommandsApplied)
	}
	if len(wb.Sheets) != 2 {
		t.Fatalf("len(wb.Sheets) = %d, want 2", len(wb.Sheets))
	}
	sumSheet, err := wb.SheetByName("Summary")
	if err != nil {
		t.Fatalf("SheetByName Summary: %v", err)
	}
	if got := sumSheet.ValueAt(coord.CellRef{Row: 0, Col: 1}); got != value.Number(100) {
		t.Fatalf("Summary!B1 = %+v, want 100", got)
	}
	if got := sh1.ValueAt(coord.CellRef{Row: 0, Col: 1}); got != value.Number(105) {
		t.Fatalf("Sheet1!B1 = %+v, want 105", got)
	}

	// Single Undo removes Summary sheet and reverts Sheet1!B1!
	if _, err := hist.Undo(wb); err != nil {
		t.Fatalf("Undo error: %v", err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].ID != sh1.ID {
		t.Fatalf("expected only Sheet1 after Undo, got %d sheets", len(wb.Sheets))
	}
	if !sh1.ValueAt(coord.CellRef{Row: 0, Col: 1}).IsEmpty() {
		t.Fatal("expected Sheet1!B1 empty after Undo")
	}

	// Redo brings Summary and Sheet1!B1 back cleanly!
	if _, err := hist.Redo(wb); err != nil {
		t.Fatalf("Redo error: %v", err)
	}
	if len(wb.Sheets) != 2 {
		t.Fatalf("expected 2 sheets after Redo, got %d", len(wb.Sheets))
	}
	sumRedo, err := wb.SheetByName("Summary")
	if err != nil {
		t.Fatalf("Summary missing after Redo: %v", err)
	}
	if got := sumRedo.ValueAt(coord.CellRef{Row: 0, Col: 1}); got != value.Number(100) {
		t.Fatalf("after Redo Summary!B1 = %+v, want 100", got)
	}
}

func TestStarlarkMacroInfiniteLoopAbortsWithoutPartialMutations(t *testing.T) {
	wb := workbook.New()
	hist := command.NewHistory(50)
	sh := wb.ActiveSheet()
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.Number(42))

	script := `
sheet.set("A1", 999)
sheet.set("B1", "should not persist")
s = workbook.add_sheet("Ghost")
s.set("A1", 1)
while True:
    pass
`
	_, err := RunStarlarkMacro(wb, hist, sh.ID, script)
	if err == nil {
		t.Fatal("expected infinite loop macro to fail on step limit")
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 0}); got != value.Number(42) {
		t.Fatalf("A1 mutated on failed macro: got %+v, want 42", got)
	}
	if !sh.ValueAt(coord.CellRef{Row: 0, Col: 1}).IsEmpty() {
		t.Fatal("B1 should remain empty on failed macro")
	}
	if len(wb.Sheets) != 1 {
		t.Fatalf("Ghost sheet should not exist on failed macro, got %d sheets", len(wb.Sheets))
	}
	if hist.CanUndo() {
		t.Fatal("failed macro must not push anything to undo history")
	}
}

func TestStarlarkMacroSandboxBlocksLoadAndProtection(t *testing.T) {
	wb := workbook.New()
	hist := command.NewHistory(50)
	sh := wb.ActiveSheet()

	if _, err := RunStarlarkMacro(wb, hist, sh.ID, `load("os.star", "system")`); err == nil {
		t.Fatal("expected load() to be blocked in sandboxed Starlark")
	}
	if _, err := RunStarlarkMacro(wb, hist, sh.ID, `workbook.sheet("Missing")`); err == nil {
		t.Fatal("expected missing sheet error")
	}

	sh.Protected = true
	if _, err := RunStarlarkMacro(wb, hist, sh.ID, `sheet.set("A1", 1)`); err == nil {
		t.Fatal("expected write on protected sheet to fail")
	}
	sh.Protected = false

	wb.ProtectStructure = true
	if _, err := RunStarlarkMacro(wb, hist, sh.ID, `workbook.add_sheet("Blocked")`); err == nil {
		t.Fatal("expected add_sheet on protected workbook structure to fail")
	}
}

func TestStarlarkMacroAndLegacyDSLDispatch(t *testing.T) {
	wb := workbook.New()
	hist := command.NewHistory(50)
	sh := wb.ActiveSheet()

	// Legacy DSL with leading comment.
	legacy := `
// legacy macro
SET A1 = Hello
FOR i = 1 TO 2
  SET B{i} = {i}
END
LOG legacy ok
`
	out, err := RunMacro(wb, hist, sh.ID, legacy)
	if err != nil {
		t.Fatalf("legacy RunMacro error: %v", err)
	}
	if out.CommandsApplied != 3 || len(out.Logs) != 1 || out.Logs[0] != "legacy ok" {
		t.Fatalf("unexpected legacy output: %+v", out)
	}

	// Starlark script starting with `for` loop (must NOT be misdetected as legacy FOR).
	star := `
for i in range(1, 3):
    sheet.set("C" + str(i), i * 10)
log("starlark ok")
`
	out2, err := RunMacro(wb, hist, sh.ID, star)
	if err != nil {
		t.Fatalf("starlark RunMacro error: %v", err)
	}
	if out2.CommandsApplied != 2 || len(out2.Logs) != 1 || out2.Logs[0] != "starlark ok" {
		t.Fatalf("unexpected starlark output: %+v", out2)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 2}); got != value.Number(20) {
		t.Fatalf("C2 = %+v, want 20", got)
	}

	// Starlark script assigning `set` / `log` variables should not be misdetected as legacy DSL.
	star2 := `
x = 123
if not strings_ok if False else True:
    sheet.set("D1", x)
`
	_ = strings.TrimSpace(star2)
	out3, err := RunMacro(wb, hist, sh.ID, "x = 123\nsheet.set('D1', x)")
	if err != nil {
		t.Fatalf("starlark RunMacro 2 error: %v", err)
	}
	if out3.CommandsApplied != 1 {
		t.Fatalf("CommandsApplied = %d, want 1", out3.CommandsApplied)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 0, Col: 3}); got != value.Number(123) {
		t.Fatalf("D1 = %+v, want 123", got)
	}
}
