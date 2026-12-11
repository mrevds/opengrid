package app

import (
	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// RemoveDuplicatesFuzzy deduplicates rows inside req's range using Levenshtein similarity
// and Russian/international organization normalization (ООО, АО, ИП, quotes, ё→е).
// Reversible as one Undo step and respects sheet protection.
func (a *App) RemoveDuplicatesFuzzy(sheetID string, req dto.FuzzyDedupRequest) (dto.FuzzyDedupResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	rg := rangeOf(req.R1, req.C1, req.R2, req.C2)
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.FuzzyDedupResponse{}, err
	}
	removed, err := analysis.RemoveDuplicatesFuzzy(a.wb, a.history, sheetID, rg, nil, req.HasHeader, analysis.FuzzyOptions{
		Threshold:    req.Threshold,
		NormalizeOrg: req.NormalizeOrg,
	})
	if err != nil {
		return dto.FuzzyDedupResponse{}, err
	}
	return dto.FuzzyDedupResponse{
		Mutation: a.mutationRespLocked(sheetID, removed > 0),
		Removed:  removed,
	}, nil
}

// JoinSheetsFuzzyToNew performs a fuzzy INNER or LEFT JOIN between leftSheetID and req.RightSheetID
// and writes the result (including a "Совпадение" % column) onto a new sheet in one Undo step.
func (a *App) JoinSheetsFuzzyToNew(leftSheetID string, req dto.FuzzyJoinRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	res, err := analysis.JoinSheetsFuzzy(
		a.wb,
		leftSheetID,
		req.RightSheetID,
		req.LeftKey,
		req.RightKey,
		req.JoinType,
		analysis.FuzzyOptions{
			Threshold:    req.Threshold,
			NormalizeOrg: req.NormalizeOrg,
		},
	)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	sheetName := a.uniqueSheetNameLocked("Нечёткий JOIN")
	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Нечёткий JOIN",
		SheetName: sheetName,
		Populate: func(dst *workbook.Sheet) error {
			baseSt := a.wb.Styles.Get(style.DefaultStyleID)
			hdrSt := baseSt
			hdrSt.Font.Bold = true
			hdrSt.FillColor = "#E8EEF5"
			hdrSt.Borders.Bottom = style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
			hdrID := a.wb.Styles.Intern(hdrSt)

			pctSt := baseSt
			pctSt.NumFmt = "0%"
			pctID := a.wb.Styles.Intern(pctSt)

			for c, colName := range res.Columns {
				ref := coord.CellRef{Row: 0, Col: int32(c)}
				rec := dst.Grid.GetRecord(ref)
				rec.StyleID = hdrID
				dst.Grid.ApplyValue(&rec, value.String(colName))
				dst.Grid.SetRecord(ref, rec)
			}
			for r, row := range res.Rows {
				for c, v := range row {
					ref := coord.CellRef{Row: int32(r) + 1, Col: int32(c)}
					rec := dst.Grid.GetRecord(ref)
					if c == res.ScoreCol && v.Kind == value.KindNumber {
						rec.StyleID = pctID
					}
					dst.Grid.ApplyValue(&rec, v)
					dst.Grid.SetRecord(ref, rec)
				}
			}
			autoFitImportedColumns(a.wb, dst, 0, 0, len(res.Rows)+1, len(res.Columns))
			dst.Touch()
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}
