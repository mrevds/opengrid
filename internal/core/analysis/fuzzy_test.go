package analysis

import (
	"math"
	"testing"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestFuzzyNormalizeAndSimilarity(t *testing.T) {
	// International org normalization: "Acme LLC" == "LLC Acme" == `Limited Liability Company "ACME"`.
	cases := [][2]string{
		{"Acme LLC", "LLC Acme"},
		{`LLC "Acme"`, `Limited Liability Company "Acme"`},
		{"Alpha-Bank Inc.", "Inc Alpha Bank"},
		{"Gamma Trade Corp", "Trade Gamma Ltd"},
	}
	for _, pair := range cases {
		sim := FuzzySimilarity(pair[0], pair[1], true)
		if math.Abs(sim-1.0) > 1e-9 {
			t.Errorf("FuzzySimilarity(%q, %q) = %.4f, want 1.0", pair[0], pair[1], sim)
		}
	}

	// Single-char typo in "Marigold" (8 runes): distance = 1 -> similarity = 7/8 = 0.875.
	simTypo := FuzzySimilarity(`"Marigold" LLC`, "Marigeld LLC", true)
	if math.Abs(simTypo-7.0/8.0) > 1e-9 {
		t.Errorf("typo similarity = %.6f, want %.6f", simTypo, 7.0/8.0)
	}
	// Unrelated companies must have low similarity.
	if simDiff := FuzzySimilarity("Marigold LLC", "Vector Corp", true); simDiff > 0.3 {
		t.Errorf("unrelated similarity = %.4f, want <= 0.3", simDiff)
	}
	// Pure legal-form string must not collapse to empty and match empty.
	if simEmpty := FuzzySimilarity("LLC", "", true); simEmpty != 0 {
		t.Errorf("FuzzySimilarity(LLC, '') = %.4f, want 0", simEmpty)
	}
}

func TestRemoveDuplicatesFuzzy(t *testing.T) {
	wb := workbook.New()
	hist := command.NewHistory(20)
	sh := wb.ActiveSheet()

	rows := [][]string{
		{"Company", "City"},
		{"Marigold LLC", "Boston"},
		{"LLC Marigold", "Boston"},
		{`"Marigeld" LLC`, "Boston"}, // 1 typo: 7/8 = 0.875 >= 0.85 -> duplicate
		{"Vector Corp", "Austin"},
		{"Vector Ltd", "Denver"}, // different city -> NOT a duplicate across both columns
	}
	for r, row := range rows {
		for c, s := range row {
			sh.Grid.SetValue(coord.CellRef{Row: int32(r), Col: int32(c)}, value.String(s))
		}
	}

	rg := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 0}, End: coord.CellRef{Row: 5, Col: 1}}
	removed, err := RemoveDuplicatesFuzzy(wb, hist, sh.ID, rg, nil, true, FuzzyOptions{Threshold: 0.85, NormalizeOrg: true})
	if err != nil {
		t.Fatalf("RemoveDuplicatesFuzzy: %v", err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2", removed)
	}
	// Kept rows: header + Marigold/Boston + Vector/Austin + Vector/Denver (rows 0..3).
	if got := sh.ValueAt(coord.CellRef{Row: 1, Col: 0}); got != value.String("Marigold LLC") {
		t.Errorf("row 1 = %+v", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 2, Col: 0}); got != value.String("Vector Corp") {
		t.Errorf("row 2 = %+v", got)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 3, Col: 1}); got != value.String("Denver") {
		t.Errorf("row 3 col 1 = %+v, want Denver", got)
	}
	if !sh.ValueAt(coord.CellRef{Row: 4, Col: 0}).IsEmpty() {
		t.Errorf("row 4 should be cleared")
	}

	// Single Undo restores all rows.
	if _, err := hist.Undo(wb); err != nil {
		t.Fatal(err)
	}
	if got := sh.ValueAt(coord.CellRef{Row: 5, Col: 1}); got != value.String("Denver") {
		t.Errorf("after Undo row 5 col 1 = %+v, want Denver", got)
	}
}

func TestJoinSheetsFuzzy(t *testing.T) {
	wb := workbook.New()
	left := wb.ActiveSheet()
	left.Name = "Payments"
	right, _ := wb.AddSheet("Directory")

	setRow := func(sh *workbook.Sheet, r int32, vals ...value.Value) {
		for c, v := range vals {
			sh.Grid.SetValue(coord.CellRef{Row: r, Col: int32(c)}, v)
		}
	}
	setRow(left, 0, value.String("Company"), value.String("Amount"))
	setRow(left, 1, value.String("Marigold LLC"), value.Number(1000))
	setRow(left, 2, value.String("Marigeld LLC"), value.Number(500)) // typo -> matches LLC Marigold (87.5%)
	setRow(left, 3, value.String("Sigma Inc"), value.Number(300))    // no match

	setRow(right, 0, value.String("Name"), value.String("Code"))
	setRow(right, 1, value.String("LLC Marigold"), value.String("0077012345"))
	setRow(right, 2, value.String("Vector Corp"), value.String("0077999999"))

	// INNER JOIN with threshold 0.85: matches rows 1 and 2, drops row 3.
	inner, err := JoinSheetsFuzzy(wb, left.ID, right.ID, "Company", "Name", "inner", FuzzyOptions{Threshold: 0.85, NormalizeOrg: true})
	if err != nil {
		t.Fatalf("JoinSheetsFuzzy inner: %v", err)
	}
	if len(inner.Rows) != 2 {
		t.Fatalf("inner rows = %d, want 2: %+v", len(inner.Rows), inner.Rows)
	}
	if inner.Rows[0][inner.ScoreCol].Num != 1.0 || inner.Rows[0][4] != value.String("0077012345") {
		t.Errorf("row 0 unexpected: %+v", inner.Rows[0])
	}
	if math.Abs(inner.Rows[1][inner.ScoreCol].Num-7.0/8.0) > 1e-6 || inner.Rows[1][4] != value.String("0077012345") {
		t.Errorf("row 1 unexpected: %+v", inner.Rows[1])
	}

	// LEFT JOIN keeps unmatched "Sigma Inc" with empty match score & right columns.
	leftRes, err := JoinSheetsFuzzy(wb, left.ID, right.ID, "Company", "Name", "left", FuzzyOptions{Threshold: 0.85, NormalizeOrg: true})
	if err != nil {
		t.Fatalf("JoinSheetsFuzzy left: %v", err)
	}
	if len(leftRes.Rows) != 3 || !leftRes.Rows[2][leftRes.ScoreCol].IsEmpty() {
		t.Fatalf("left join rows = %+v", leftRes.Rows)
	}
}
