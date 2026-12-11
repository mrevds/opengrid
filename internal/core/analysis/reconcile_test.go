package analysis

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestReconcileTables_ExactFuzzyDiffLeftRight(t *testing.T) {
	wb := workbook.New()
	left := wb.Sheets[0]
	left.Name = "Наш учёт"
	right, err := wb.AddSheet("Контрагент")
	if err != nil {
		t.Fatalf("AddSheet: %v", err)
	}

	fill := func(sh *workbook.Sheet, rows [][]any) {
		for r, row := range rows {
			for c, cell := range row {
				ref := coord.CellRef{Row: int32(r), Col: int32(c)}
				switch v := cell.(type) {
				case string:
					sh.Grid.SetValue(ref, value.String(v))
				case float64:
					sh.Grid.SetValue(ref, value.Number(v))
				}
			}
		}
	}

	fill(left, [][]any{
		{"ИНН", "Документ", "Контрагент", "Сумма"},
		{"7701234567", "УПД-1", `ООО "Ромашка"`, 10000.0},  // exact match
		{"7702222222", "УПД-2", `АО "Альфа"`, 5500.0},      // amount diff (right has 5000)
		{"7703333333", "УПД-3", `ООО "ТолькоНаш"`, 3000.0}, // left only
		{"", "АКТ-9", `ООО "Лютик"`, 2000.0},               // fuzzy match to "Лютик ООО" with same doc
	})
	fill(right, [][]any{
		{"ИНН", "Документ", "Контрагент", "Сумма"},
		{"7701234567", "№ УПД-1", "Ромашка ООО", 10000.0},
		{"7702222222", "УПД-2", "Альфа АО", 5000.0},
		{"", "АКТ-9", "Лютик ООО", 2000.0},
		{"7704444444", "УПД-4", `ООО "ТолькоИх"`, 4000.0}, // right only
	})

	res, err := ReconcileTables(wb, ReconcileSpec{
		LeftSheetID:    left.ID,
		RightSheetID:   right.ID,
		LeftKeyCol:     0,
		RightKeyCol:    0,
		LeftDocCol:     1,
		RightDocCol:    1,
		LeftNameCol:    2,
		RightNameCol:   2,
		LeftAmountCol:  3,
		RightAmountCol: 3,
		FuzzyThreshold: 0.80,
		Tolerance:      0.01,
	})
	if err != nil {
		t.Fatalf("ReconcileTables: %v", err)
	}
	if res.MatchedCount != 2 || res.DiffCount != 1 || res.LeftOnlyCount != 1 || res.RightOnlyCount != 1 {
		t.Fatalf("unexpected counts: matched=%d diff=%d leftOnly=%d rightOnly=%d",
			res.MatchedCount, res.DiffCount, res.LeftOnlyCount, res.RightOnlyCount)
	}
	if res.LeftTotal != 20500 || res.RightTotal != 21000 || res.NetDiff != -500 {
		t.Fatalf("unexpected totals: left=%.2f right=%.2f net=%.2f", res.LeftTotal, res.RightTotal, res.NetDiff)
	}
	// First row should be the discrepancy (sorted first for accountant convenience)
	if res.Rows[0].Status != ReconcileDiff || res.Rows[0].Diff != 500 {
		t.Fatalf("expected first row to be amount diff=500, got %+v", res.Rows[0])
	}
}
