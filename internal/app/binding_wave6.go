package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/workbook"
)

// MoveShapes updates the positions and sizes of one or more shapes (used when dragging a shape group).
func (a *App) MoveShapes(sheetID string, moves []dto.ShapeMove) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil || sh.Protected || len(moves) == 0 {
		return
	}
	byID := make(map[string]dto.ShapeMove, len(moves))
	for _, m := range moves {
		byID[m.ID] = m
	}
	changed := false
	for i := range sh.Shapes {
		if m, ok := byID[sh.Shapes[i].ID]; ok {
			sh.Shapes[i].X = max(0, m.X)
			sh.Shapes[i].Y = max(0, m.Y)
			sh.Shapes[i].Width = max(16, m.Width)
			sh.Shapes[i].Height = max(2, m.Height)
			sh.SetShapeAnchor(&sh.Shapes[i])
			changed = true
		}
	}
	if changed {
		sh.Touch()
	}
}

// expandShapeSelection returns the set of shape IDs expanded to include whole groups for any selected member.
func expandShapeSelection(shapes []workbook.ShapeSpec, ids []string) map[string]bool {
	sel := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			sel[id] = true
		}
	}
	groups := make(map[string]bool)
	for _, sp := range shapes {
		if sel[sp.ID] && sp.GroupID != "" {
			groups[sp.GroupID] = true
		}
	}
	if len(groups) > 0 {
		for _, sp := range shapes {
			if groups[sp.GroupID] {
				sel[sp.ID] = true
			}
		}
	}
	return sel
}

// GroupShapes groups two or more shapes under a shared GroupID (undoable).
func (a *App) GroupShapes(sheetID string, shapeIDs []string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sel := expandShapeSelection(sh.Shapes, shapeIDs)
	count := 0
	for _, sp := range sh.Shapes {
		if sel[sp.ID] {
			count++
		}
	}
	if count < 2 {
		return dto.MutationResponse{}, fmt.Errorf("выберите не менее двух фигур для группировки (Ctrl+клик)")
	}
	a.nextID++
	gid := fmt.Sprintf("grp-%d", a.nextID)
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Group Shapes",
		Apply: func(s *workbook.Sheet) error {
			for i := range s.Shapes {
				if sel[s.Shapes[i].ID] {
					s.Shapes[i].GroupID = gid
				}
			}
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UngroupShapes clears GroupID from all shapes in the selected group(s) (undoable).
func (a *App) UngroupShapes(sheetID string, shapeIDs []string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sel := expandShapeSelection(sh.Shapes, shapeIDs)
	hasGrouped := false
	for _, sp := range sh.Shapes {
		if sel[sp.ID] && sp.GroupID != "" {
			hasGrouped = true
			break
		}
	}
	if !hasGrouped {
		return dto.MutationResponse{}, fmt.Errorf("выбранные фигуры не входят в группу")
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Ungroup Shapes",
		Apply: func(s *workbook.Sheet) error {
			for i := range s.Shapes {
				if sel[s.Shapes[i].ID] {
					s.Shapes[i].GroupID = ""
				}
			}
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// DeleteShapes removes multiple shapes (or a whole selected group) in one undo step.
func (a *App) DeleteShapes(sheetID string, shapeIDs []string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sel := expandShapeSelection(sh.Shapes, shapeIDs)
	if len(sel) == 0 {
		return a.mutationRespLocked(sheetID, false), nil
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Delete Shapes",
		Apply: func(s *workbook.Sheet) error {
			s.Shapes = slices.DeleteFunc(s.Shapes, func(sp workbook.ShapeSpec) bool {
				return sel[sp.ID]
			})
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// ArrangeShapes reorders z-index or aligns/distributes selected shapes in one undo step.
// Supported actions: front, forward, backward, back,
// alignLeft, alignCenter, alignRight, alignTop, alignMiddle, alignBottom,
// distributeH, distributeV.
func (a *App) ArrangeShapes(sheetID string, shapeIDs []string, action string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sel := expandShapeSelection(sh.Shapes, shapeIDs)
	indices := make([]int, 0, len(sel))
	for i, sp := range sh.Shapes {
		if sel[sp.ID] {
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("сначала выберите фигуру на листе")
	}

	switch action {
	case "front", "forward", "backward", "back":
	case "alignLeft", "alignCenter", "alignRight", "alignTop", "alignMiddle", "alignBottom":
		if len(indices) < 2 {
			return dto.MutationResponse{}, fmt.Errorf("для выравнивания выберите не менее двух фигур (Ctrl+клик)")
		}
	case "distributeH", "distributeV":
		if len(indices) < 3 {
			return dto.MutationResponse{}, fmt.Errorf("для распределения выберите не менее трёх фигур (Ctrl+клик)")
		}
	default:
		return dto.MutationResponse{}, fmt.Errorf("неизвестное действие упорядочивания: %q", action)
	}

	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Arrange Shapes",
		Apply: func(s *workbook.Sheet) error {
			applyArrange(s, sel, action)
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

func applyArrange(sh *workbook.Sheet, sel map[string]bool, action string) {
	switch action {
	case "front":
		var rest, picked []workbook.ShapeSpec
		for _, sp := range sh.Shapes {
			if sel[sp.ID] {
				picked = append(picked, sp)
			} else {
				rest = append(rest, sp)
			}
		}
		rest = append(rest, picked...)
		sh.Shapes = rest
	case "back":
		var rest, picked []workbook.ShapeSpec
		for _, sp := range sh.Shapes {
			if sel[sp.ID] {
				picked = append(picked, sp)
			} else {
				rest = append(rest, sp)
			}
		}
		picked = append(picked, rest...)
		sh.Shapes = picked
	case "forward":
		for i := len(sh.Shapes) - 2; i >= 0; i-- {
			if sel[sh.Shapes[i].ID] && !sel[sh.Shapes[i+1].ID] {
				sh.Shapes[i], sh.Shapes[i+1] = sh.Shapes[i+1], sh.Shapes[i]
			}
		}
	case "backward":
		for i := 1; i < len(sh.Shapes); i++ {
			if sel[sh.Shapes[i].ID] && !sel[sh.Shapes[i-1].ID] {
				sh.Shapes[i], sh.Shapes[i-1] = sh.Shapes[i-1], sh.Shapes[i]
			}
		}
	case "alignLeft", "alignCenter", "alignRight", "alignTop", "alignMiddle", "alignBottom":
		var idxs []int
		for i, sp := range sh.Shapes {
			if sel[sp.ID] {
				idxs = append(idxs, i)
			}
		}
		if len(idxs) < 2 {
			return
		}
		minX, maxR := sh.Shapes[idxs[0]].X, sh.Shapes[idxs[0]].X+sh.Shapes[idxs[0]].Width
		minY, maxB := sh.Shapes[idxs[0]].Y, sh.Shapes[idxs[0]].Y+sh.Shapes[idxs[0]].Height
		for _, i := range idxs[1:] {
			sp := sh.Shapes[i]
			if sp.X < minX {
				minX = sp.X
			}
			if sp.X+sp.Width > maxR {
				maxR = sp.X + sp.Width
			}
			if sp.Y < minY {
				minY = sp.Y
			}
			if sp.Y+sp.Height > maxB {
				maxB = sp.Y + sp.Height
			}
		}
		midX := (minX + maxR) / 2
		midY := (minY + maxB) / 2
		for _, i := range idxs {
			sp := &sh.Shapes[i]
			switch action {
			case "alignLeft":
				sp.X = minX
			case "alignCenter":
				sp.X = max(0, midX-sp.Width/2)
			case "alignRight":
				sp.X = max(0, maxR-sp.Width)
			case "alignTop":
				sp.Y = minY
			case "alignMiddle":
				sp.Y = max(0, midY-sp.Height/2)
			case "alignBottom":
				sp.Y = max(0, maxB-sp.Height)
			}
			sh.SetShapeAnchor(sp)
		}
	case "distributeH":
		var idxs []int
		for i, sp := range sh.Shapes {
			if sel[sp.ID] {
				idxs = append(idxs, i)
			}
		}
		if len(idxs) < 3 {
			return
		}
		sort.Slice(idxs, func(a, b int) bool { return sh.Shapes[idxs[a]].X < sh.Shapes[idxs[b]].X })
		first := sh.Shapes[idxs[0]]
		last := sh.Shapes[idxs[len(idxs)-1]]
		totalSpan := (last.X + last.Width) - first.X
		sumW := 0.0
		for _, i := range idxs {
			sumW += sh.Shapes[i].Width
		}
		gap := (totalSpan - sumW) / float64(len(idxs)-1)
		curX := first.X
		for _, i := range idxs {
			sh.Shapes[i].X = max(0, curX)
			sh.SetShapeAnchor(&sh.Shapes[i])
			curX += sh.Shapes[i].Width + gap
		}
	case "distributeV":
		var idxs []int
		for i, sp := range sh.Shapes {
			if sel[sp.ID] {
				idxs = append(idxs, i)
			}
		}
		if len(idxs) < 3 {
			return
		}
		sort.Slice(idxs, func(a, b int) bool { return sh.Shapes[idxs[a]].Y < sh.Shapes[idxs[b]].Y })
		first := sh.Shapes[idxs[0]]
		last := sh.Shapes[idxs[len(idxs)-1]]
		totalSpan := (last.Y + last.Height) - first.Y
		sumH := 0.0
		for _, i := range idxs {
			sumH += sh.Shapes[i].Height
		}
		gap := (totalSpan - sumH) / float64(len(idxs)-1)
		curY := first.Y
		for _, i := range idxs {
			sh.Shapes[i].Y = max(0, curY)
			sh.SetShapeAnchor(&sh.Shapes[i])
			curY += sh.Shapes[i].Height + gap
		}
	}
}

// --- Workbook Themes & Sheet Background ---

// ListWorkbookThemes returns the built-in Office-compatible workbook themes.
func (a *App) ListWorkbookThemes() []workbook.Theme {
	out := make([]workbook.Theme, len(workbook.PresetThemes))
	for i, th := range workbook.PresetThemes {
		out[i] = th.Clone()
	}
	return out
}

// SetWorkbookTheme applies a preset theme by ID to the workbook (undoable, persisted in xl/theme/theme1.xml).
func (a *App) SetWorkbookTheme(themeID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	th, ok := workbook.FindTheme(themeID)
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("тема %q не найдена", themeID)
	}
	if _, err := a.history.Execute(a.wb, &command.SetWorkbookThemeCommand{Theme: th}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(a.wb.ActiveSheetID, true), nil
}

// ChooseSheetBackground opens a native image picker and sets the sheet's tiled background (undoable).
func (a *App) ChooseSheetBackground(sheetID string) (dto.MutationResponse, error) {
	if a.ctx == nil {
		return dto.MutationResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	selected, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Выберите изображение для подложки листа",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Изображения (*.png, *.jpg, *.jpeg, *.gif, *.webp, *.svg)", Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.svg"},
		},
	})
	if err != nil || selected == "" {
		return a.GetWorkbookMetaAsMutation(), err
	}
	raw, err := os.ReadFile(selected)
	if err != nil {
		return dto.MutationResponse{}, fmt.Errorf("не удалось прочитать файл подложки: %w", err)
	}
	if len(raw) > 8*1024*1024 {
		return dto.MutationResponse{}, fmt.Errorf("изображение слишком большое (максимум 8 МБ)")
	}
	ext := strings.ToLower(filepath.Ext(selected))
	if ext == "" {
		ext = ".png"
	}
	mime := "image/png"
	switch ext {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".gif":
		mime = "image/gif"
	case ".webp":
		mime = "image/webp"
	case ".svg":
		mime = "image/svg+xml"
	}
	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
	return a.SetSheetBackgroundData(sheetID, ext, dataURL)
}

// SetSheetBackgroundData sets or clears (when dataURL == "") the sheet's tiled background image (undoable).
func (a *App) SetSheetBackgroundData(sheetID, ext, dataURL string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	label := "Подложка листа"
	if dataURL == "" {
		label = "Удалить подложку листа"
		ext = ""
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    label,
		Apply: func(sh *workbook.Sheet) error {
			sh.Background = dataURL
			sh.BackgroundExt = ext
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// UpdateChartOptions updates a chart's title, type, data labels, trendline and secondary-axis flags (undoable).
func (a *App) UpdateChartOptions(sheetID, chartID, title, chartType string, showDataLabels, showTrendline, secondaryAxis bool) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	ct := workbook.ChartType(chartType)
	if !workbook.ValidChartType(ct) {
		return dto.MutationResponse{}, fmt.Errorf("неизвестный тип диаграммы: %q", chartType)
	}
	if _, err := a.history.Execute(a.wb, &command.ObjectsCommand{
		SheetID: sheetID,
		Name:    "Edit Chart",
		Apply: func(sh *workbook.Sheet) error {
			idx := slices.IndexFunc(sh.Charts, func(c workbook.ChartSpec) bool { return c.ID == chartID })
			if idx < 0 {
				return fmt.Errorf("диаграмма не найдена")
			}
			sh.Charts[idx].Title = strings.TrimSpace(title)
			sh.Charts[idx].Type = ct
			sh.Charts[idx].ShowDataLabels = showDataLabels
			sh.Charts[idx].ShowTrendline = showTrendline
			sh.Charts[idx].SecondaryAxis = secondaryAxis
			return nil
		},
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}
