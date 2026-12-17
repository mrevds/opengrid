package app

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/numfmt"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// CreateDashboardSheet creates a new dashboard sheet configured for 1-page landscape printing (undoable).
func (a *App) CreateDashboardSheet(name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	clean := sanitizeCSVSheetName(name)
	if clean == "" {
		clean = "Dashboard"
	}
	sheetName := a.uniqueSheetNameLocked(clean)

	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Create Dashboard",
		SheetName: sheetName,
		Populate: func(sh *workbook.Sheet) error {
			sh.IsDashboard = true
			sh.PageSetup.Custom = true
			sh.PageSetup.FitToPage = true
			sh.PageSetup.FitWidth = 1
			sh.PageSetup.FitHeight = 1
			sh.PageSetup.Landscape = true
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// IsDashboardSheet reports whether sheetID is marked as a dashboard sheet.
func (a *App) IsDashboardSheet(sheetID string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return false
	}
	return sh.IsDashboard
}

// ListKPICards evaluates and returns all KPI cards on sheetID.
func (a *App) ListKPICards(sheetID string) []dto.KPICardDTO {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil || len(sh.KPICards) == 0 {
		return []dto.KPICardDTO{}
	}

	out := make([]dto.KPICardDTO, 0, len(sh.KPICards))
	for _, card := range sh.KPICards {
		item := dto.KPICardDTO{
			ID:             card.ID,
			Title:          card.Title,
			ValueRef:       card.ValueRef,
			PrevRef:        card.PrevRef,
			SparklineRange: card.SparklineRange,
			NumFmt:         card.NumFmt,
			X:              card.X,
			Y:              card.Y,
			Width:          card.Width,
			Height:         card.Height,
			Accent:         card.Accent,
		}

		var curVal value.Value
		hasVal := false
		if strings.TrimSpace(card.ValueRef) != "" {
			if valSh, valRg, err := a.parseSheetRangeLocked(sheetID, card.ValueRef); err == nil {
				curVal = valSh.ValueAt(valRg.Start)
				hasVal = true
				if card.NumFmt != "" {
					item.DisplayValue = numfmt.Format(curVal, card.NumFmt)
				} else {
					item.DisplayValue = curVal.DisplayString()
				}
			}
		}

		if hasVal && strings.TrimSpace(card.PrevRef) != "" {
			if prevSh, prevRg, err := a.parseSheetRangeLocked(sheetID, card.PrevRef); err == nil {
				prevVal := prevSh.ValueAt(prevRg.Start)
				if curVal.Kind == value.KindNumber && prevVal.Kind == value.KindNumber && prevVal.Num != 0 {
					pct := ((curVal.Num - prevVal.Num) / math.Abs(prevVal.Num)) * 100.0
					if pct >= 0 {
						item.DeltaText = fmt.Sprintf("+%.1f%%", pct)
						item.DeltaPositive = true
					} else {
						item.DeltaText = fmt.Sprintf("%.1f%%", pct)
						item.DeltaPositive = false
					}
				}
			}
		}

		if strings.TrimSpace(card.SparklineRange) != "" {
			if spSh, spRg, err := a.parseSheetRangeLocked(sheetID, card.SparklineRange); err == nil {
				cells := int64(spRg.End.Row-spRg.Start.Row+1) * int64(spRg.End.Col-spRg.Start.Col+1)
				if cells > 0 && cells <= 10_000 {
					item.Sparkline = analysis.EvaluateSparkline(spSh, workbook.SparklineSpec{DataRange: spRg})
				}
			}
		}

		out = append(out, item)
	}
	return out
}

// AddKPICard adds a KPI card widget to sheetID (undoable).
func (a *App) AddKPICard(sheetID string, card workbook.KPICardSpec) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}

	card.ID = strings.TrimSpace(card.ID)
	if card.ID == "" {
		for {
			a.nextID++
			candidate := fmt.Sprintf("kpi-%d", a.nextID)
			if !slices.ContainsFunc(sh.KPICards, func(existing workbook.KPICardSpec) bool { return existing.ID == candidate }) {
				card.ID = candidate
				break
			}
		}
	}
	card.X = max(0, card.X)
	card.Y = max(0, card.Y)
	if card.Width <= 0 {
		card.Width = 240
	}
	if card.Height <= 0 {
		card.Height = 120
	}

	next := append(workbook.CloneKPICards(sh.KPICards), card)
	if _, err := a.history.Execute(a.wb, &command.ReplaceKPICardsCommand{
		SheetID: sheetID,
		Desc:    "Add KPI Card",
		Next:    next,
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateKPICardGeometry persists a KPI card's position and size after user drag/resize (undoable).
func (a *App) UpdateKPICardGeometry(sheetID, cardID string, x, y, w, h float64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil || sh.Protected {
		return
	}
	next := workbook.CloneKPICards(sh.KPICards)
	idx := slices.IndexFunc(next, func(c workbook.KPICardSpec) bool { return c.ID == cardID })
	if idx < 0 {
		return
	}
	next[idx].X = max(0, x)
	next[idx].Y = max(0, y)
	next[idx].Width = max(48, w)
	next[idx].Height = max(48, h)

	_, _ = a.history.Execute(a.wb, &command.ReplaceKPICardsCommand{
		SheetID: sheetID,
		Desc:    "Move KPI Card",
		Next:    next,
	})
}

// DeleteKPICard removes a KPI card widget by ID from sheetID (undoable).
func (a *App) DeleteKPICard(sheetID, cardID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	idx := slices.IndexFunc(sh.KPICards, func(c workbook.KPICardSpec) bool { return c.ID == cardID })
	if idx < 0 {
		return dto.MutationResponse{}, fmt.Errorf("kpi card %q not found", cardID)
	}
	next := workbook.CloneKPICards(sh.KPICards)
	next = slices.Delete(next, idx, idx+1)

	if _, err := a.history.Execute(a.wb, &command.ReplaceKPICardsCommand{
		SheetID: sheetID,
		Desc:    "Delete KPI Card",
		Next:    next,
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}
