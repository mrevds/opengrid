package app

import (
	"fmt"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/workbook"
)

type builtInStyleMeta struct {
	id       string
	name     string
	category string
}

var builtInCellStyleCatalog = []builtInStyleMeta{
	{id: "normal", name: "Normal", category: "Good, Bad and Neutral"},
	{id: "good", name: "Good", category: "Good, Bad and Neutral"},
	{id: "bad", name: "Bad", category: "Good, Bad and Neutral"},
	{id: "neutral", name: "Neutral", category: "Good, Bad and Neutral"},
	{id: "calculation", name: "Calculation", category: "Data and Model"},
	{id: "check", name: "Check Cell", category: "Data and Model"},
	{id: "input", name: "Input", category: "Data and Model"},
	{id: "output", name: "Output", category: "Data and Model"},
	{id: "note", name: "Note", category: "Data and Model"},
	{id: "warning", name: "Warning Text", category: "Data and Model"},
	{id: "title", name: "Title", category: "Titles and Headings"},
	{id: "heading1", name: "Heading 1", category: "Titles and Headings"},
	{id: "heading2", name: "Heading 2", category: "Titles and Headings"},
	{id: "heading3", name: "Heading 3", category: "Titles and Headings"},
	{id: "heading4", name: "Heading 4", category: "Titles and Headings"},
	{id: "total", name: "Total", category: "Titles and Headings"},
	{id: "comma", name: "Comma", category: "Number Format"},
	{id: "currency", name: "Currency", category: "Number Format"},
	{id: "percent", name: "Percent", category: "Number Format"},
}

func (a *App) resolveCellStylePatchLocked(name string) (func(style.Style) style.Style, error) {
	if a.wb != nil {
		for _, cs := range a.wb.CellStyles {
			if strings.EqualFold(cs.ID, name) || strings.EqualFold(cs.Name, name) {
				targetStyle := cs.Style
				return func(style.Style) style.Style {
					return targetStyle
				}, nil
			}
		}
	}
	return cellStylePreset(name)
}

// ListCellStyles returns custom workbook cell styles followed by all built-in presets with live style definitions.
func (a *App) ListCellStyles() []workbook.NamedCellStyle {
	a.mu.RLock()
	defer a.mu.RUnlock()

	out := make([]workbook.NamedCellStyle, 0, len(a.wb.CellStyles)+len(builtInCellStyleCatalog))
	for _, cs := range a.wb.CellStyles {
		cp := cs
		if cp.Category == "" {
			cp.Category = "Custom"
		}
		out = append(out, cp)
	}
	for _, item := range builtInCellStyleCatalog {
		patch, err := cellStylePreset(item.id)
		if err != nil {
			continue
		}
		out = append(out, workbook.NamedCellStyle{
			ID:       item.id,
			Name:     item.name,
			Category: item.category,
			BuiltIn:  true,
			Style:    patch(style.Style{}),
		})
	}
	return out
}

// SaveCustomCellStyle creates or updates a custom named cell style on the workbook.
func (a *App) SaveCustomCellStyle(name, category string, st style.Style) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return dto.MutationResponse{}, fmt.Errorf("style name cannot be empty")
	}
	if strings.TrimSpace(category) == "" {
		category = "Custom"
	}
	next := make([]workbook.NamedCellStyle, len(a.wb.CellStyles))
	copy(next, a.wb.CellStyles)
	desc := "Save Cell Style"
	updated := false
	for i := range next {
		if strings.EqualFold(next[i].Name, trimmed) || strings.EqualFold(next[i].ID, trimmed) {
			next[i].Name = trimmed
			next[i].Category = category
			next[i].Style = st
			next[i].BuiltIn = false
			desc = "Update Cell Style"
			updated = true
			break
		}
	}
	if !updated {
		a.nextID++
		next = append(next, workbook.NamedCellStyle{
			ID:       fmt.Sprintf("custom-%d", a.nextID),
			Name:     trimmed,
			Category: category,
			BuiltIn:  false,
			Style:    st,
		})
	}
	cs, err := a.history.Execute(a.wb, &command.ReplaceCellStylesCommand{
		Desc: desc,
		Next: next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

// SaveCellStyleFromCell captures the active cell's current formatting as a reusable custom cell style.
func (a *App) SaveCellStyleFromCell(sheetID string, r, c int32, name string) (dto.MutationResponse, error) {
	a.mu.RLock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		a.mu.RUnlock()
		return dto.MutationResponse{}, err
	}
	ref := coord.CellRef{Row: r, Col: c}
	sid := sh.Grid.GetRecord(ref).StyleID
	if sid == style.DefaultStyleID {
		sid = sh.LineStyleID(ref)
	}
	st := a.wb.Styles.Get(sid)
	a.mu.RUnlock()
	return a.SaveCustomCellStyle(name, "Custom", st)
}

// DeleteCustomCellStyle removes a custom cell style by name or ID.
func (a *App) DeleteCustomCellStyle(name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	next := make([]workbook.NamedCellStyle, 0, len(a.wb.CellStyles))
	removed := false
	for _, cs := range a.wb.CellStyles {
		if strings.EqualFold(cs.ID, name) || strings.EqualFold(cs.Name, name) {
			removed = true
			continue
		}
		next = append(next, cs)
	}
	if !removed {
		return a.mutationRespLocked(a.wb.ActiveSheetID, false), nil
	}
	cs, err := a.history.Execute(a.wb, &command.ReplaceCellStylesCommand{
		Desc: "Delete Cell Style",
		Next: next,
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}
