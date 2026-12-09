package dag

import (
	"math"
	"testing"

	"opengrid/internal/core/value"
)

func TestOfficeParityWholeColRuAliasesArrayLitAnd3D(t *testing.T) {
	wb, h, sid1 := newTestSheetWithEngine()
	wb.Sheets[0].Name = "Янв"
	sh2, _ := wb.AddSheet("Фев")
	sh3, _ := wb.AddSheet("Мар")

	// Test Russian decimal comma + Russian date input + whole-column SUM(A:A) + Russian aliases!
	mustSet(t, wb, h, sid1, "A1", "12,50")
	mustSet(t, wb, h, sid1, "A2", "7,50")
	mustSet(t, wb, h, sid1, "A3", "08.12.2026")
	mustSet(t, wb, h, sid1, "B1", "=СУММ(A:A)")
	mustSet(t, wb, h, sid1, "B2", `=ЕСЛИ(A1>10; "Ок"; "Нет")`)
	mustSet(t, wb, h, sid1, "B3", "=ГОД(A3)")
	mustSet(t, wb, h, sid1, "B4", "=SUM({1,2,3;4,5,6})")
	mustSet(t, wb, h, sid1, "B5", "=TRANSPOSE({10,20})")
	mustSet(t, wb, h, sid1, "B7", "=CONVERT(100, \"C\", \"F\")")
	mustSet(t, wb, h, sid1, "B8", "=DEC2HEX(255)")
	mustSet(t, wb, h, sid1, "B9", "=FORECAST.LINEAR(4, {2,4,6}, {1,2,3})")

	// 3D cross-sheet sum: Янв:Мар!D1
	mustSet(t, wb, h, sid1, "D1", "100")
	mustSet(t, wb, h, sh2.ID, "D1", "200")
	mustSet(t, wb, h, sh3.ID, "D1", "300")
	mustSet(t, wb, h, sid1, "E1", "=SUM(Янв:Мар!D1)")

	if got := getVal(t, wb, sid1, "A1"); got != value.Number(12.5) {
		t.Errorf("RU comma A1 = %+v, want 12.5", got)
	}
	if got := getVal(t, wb, sid1, "B2"); got != value.String("Ок") {
		t.Errorf("RU ЕСЛИ B2 = %+v, want Ок", got)
	}
	if got := getVal(t, wb, sid1, "B3"); got != value.Number(2026) {
		t.Errorf("RU date YEAR B3 = %+v, want 2026", got)
	}
	if got := getVal(t, wb, sid1, "B4"); got != value.Number(21) {
		t.Errorf("Array literal SUM B4 = %+v, want 21", got)
	}
	if got := getVal(t, wb, sid1, "B6"); got != value.Number(20) {
		t.Errorf("TRANSPOSE spilled B6 = %+v, want 20", got)
	}
	if got := getVal(t, wb, sid1, "B7"); math.Abs(got.Num-212) > 1e-6 {
		t.Errorf("CONVERT 100C->F = %+v, want 212", got)
	}
	if got := getVal(t, wb, sid1, "B8"); got != value.String("FF") {
		t.Errorf("DEC2HEX(255) = %+v, want FF", got)
	}
	if got := getVal(t, wb, sid1, "B9"); math.Abs(got.Num-8) > 1e-6 {
		t.Errorf("FORECAST.LINEAR = %+v, want 8", got)
	}
	if got := getVal(t, wb, sid1, "E1"); got != value.Number(600) {
		t.Errorf("3D SUM(Янв:Мар!D1) = %+v, want 600", got)
	}
}
