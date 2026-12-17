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
	left.Name = "Our Ledger"
	right, err := wb.AddSheet("Partner Statement")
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
		{"Key", "Document", "Name", "Amount"},
		{"ID-101", "INV-1", "Acme LLC", 10000.0},      // exact match
		{"ID-202", "INV-2", "Alpha Corp", 5500.0},     // amount diff (right has 5000)
		{"ID-303", "INV-3", "Left Only Inc", 3000.0},  // left only
		{"", "ACT-9", "Bluebell Trading LLC", 2000.0}, // fuzzy match to "Trading Bluebell LLC" with same doc
	})
	fill(right, [][]any{
		{"Key", "Document", "Name", "Amount"},
		{"ID-101", "№ INV-1", "LLC Acme", 10000.0},
		{"ID-202", "INV-2", "Corp Alpha", 5000.0},
		{"", "ACT-9", "Trading Bluebell LLC", 2000.0},
		{"ID-404", "INV-4", "Right Only Ltd", 4000.0}, // right only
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

func TestReconcileTables_AmountFormatsTotalsBoundaryZeroToleranceAndHashDoc(t *testing.T) {
	wb := workbook.New()
	left := wb.Sheets[0]
	left.Name = "Left"
	right, err := wb.AddSheet("Right")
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
		{"Key", "Document", "Name", "Amount"},
		{"ID-1", "INV-1", "TotalEnergies", "1,200.50"},
		{"ID-2", "INV-2", "Alpha Corp", "100.00"},
		{"ID-3", "INV-3", "Beta Inc", "1\u00a0500,25"},
		{"Total", "", "", "2800.75"},
		{"", "", "Subtotal:", "2800.75"},
	})
	fill(right, [][]any{
		{"Key", "Document", "Name", "Amount"},
		{"ID-1", "# INV-1", "TotalEnergies", 1200.50},
		{"ID-2", "INV-2", "Alpha Corp", 100.005},
		{"ID-3", "№ INV-3", "Beta Inc", "1.500,25"},
		{"Grand Total", "", "", "2800.755"},
		{"Итого:", "", "", "2800.755"},
	})

	// Tolerance: 0 enforces exact match, so 100.00 vs 100.005 must be flagged as a diff.
	resExact, err := ReconcileTables(wb, ReconcileSpec{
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
		Tolerance:      0,
	})
	if err != nil {
		t.Fatalf("ReconcileTables (tol=0): %v", err)
	}
	if resExact.MatchedCount != 2 || resExact.DiffCount != 1 || resExact.LeftOnlyCount != 0 || resExact.RightOnlyCount != 0 {
		t.Fatalf("unexpected counts with tol=0: matched=%d diff=%d leftOnly=%d rightOnly=%d",
			resExact.MatchedCount, resExact.DiffCount, resExact.LeftOnlyCount, resExact.RightOnlyCount)
	}
	if resExact.Rows[0].Status != ReconcileDiff || resExact.Rows[0].Key != "ID-2" {
		t.Fatalf("expected ID-2 to be ReconcileDiff at tol=0, got %+v", resExact.Rows[0])
	}
	if resExact.LeftTotal != 2800.75 || resExact.RightTotal != 2800.755 {
		t.Fatalf("unexpected totals (totals rows must be skipped, TotalEnergies kept): left=%.3f right=%.3f",
			resExact.LeftTotal, resExact.RightTotal)
	}

	// Tolerance < 0 defaults to 0.01, so 100.00 vs 100.005 matches.
	resDefaultTol, err := ReconcileTables(wb, ReconcileSpec{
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
		Tolerance:      -1,
	})
	if err != nil {
		t.Fatalf("ReconcileTables (tol=-1): %v", err)
	}
	if resDefaultTol.MatchedCount != 3 || resDefaultTol.DiffCount != 0 {
		t.Fatalf("expected all 3 rows matched with default tolerance, got matched=%d diff=%d",
			resDefaultTol.MatchedCount, resDefaultTol.DiffCount)
	}
}
