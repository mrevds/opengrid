package templates

import (
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestAllSixTemplatesCalculateWithoutErrors(t *testing.T) {
	if len(Catalog) != 6 {
		t.Fatalf("expected 6 accounting templates, got %d", len(Catalog))
	}

	for _, info := range Catalog {
		t.Run(info.ID, func(t *testing.T) {
			wb := workbook.New()
			sh := wb.Sheets[0]
			sh.Name = info.SheetName
			if err := PopulateSheet(wb, sh, info.ID); err != nil {
				t.Fatalf("PopulateSheet(%s): %v", info.ID, err)
			}
			eng := dag.NewEngine(nil)
			eng.RecalcAll(wb)

			b, ok := sh.Grid.UsedBounds()
			if !ok {
				t.Fatalf("template %s produced empty sheet", info.ID)
			}
			formulaCount := 0
			for r := b.Start.Row; r <= b.End.Row; r++ {
				for c := b.Start.Col; c <= b.End.Col; c++ {
					ref := coord.CellRef{Row: r, Col: c}
					rec := sh.Grid.GetRecord(ref)
					if rec.FormulaID != 0 {
						f := sh.FormulaByID(rec.FormulaID)
						formulaCount++
						v := sh.ValueAt(ref)
						if v.Kind == value.KindError {
							t.Errorf("template %s cell %s formula %q evaluated to error %v", info.ID, ref.String(), f, v.Err)
						}
					}
				}
			}
			if formulaCount == 0 {
				t.Fatalf("template %s has no formulas", info.ID)
			}
		})
	}
}
