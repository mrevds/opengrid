package app

import (
	"fmt"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// maxScenarioCells is Excel's limit of changing cells per scenario.
const maxScenarioCells = 32

// ListScenarios returns the scenarios of a sheet for the Scenario Manager.
func (a *App) ListScenarios(sheetID string) ([]dto.ScenarioDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.ScenarioDTO, 0, len(sh.Scenarios))
	for _, sc := range sh.Scenarios {
		d := dto.ScenarioDTO{Name: sc.Name, Comment: sc.Comment}
		for _, c := range sc.Cells {
			d.Cells = append(d.Cells, dto.ScenarioCellDTO{Ref: c.Ref.String(), Value: c.Value})
		}
		out = append(out, d)
	}
	return out, nil
}

// ResolveScenarioCells expands a changing-cells reference ("B1:B3; D5") into single cells with
// their current input, to prefill the scenario values.
func (a *App) ResolveScenarioCells(sheetID, changing string) ([]dto.ScenarioCellDTO, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	sh, refs, err := a.parseScenarioCellsLocked(sheetID, changing)
	if err != nil {
		return nil, err
	}
	out := make([]dto.ScenarioCellDTO, len(refs))
	for i, ref := range refs {
		out[i] = dto.ScenarioCellDTO{Ref: ref.String(), Value: scenarioInputOf(sh, ref)}
	}
	return out, nil
}

// SaveScenario adds a scenario (oldName empty) or replaces the scenario called oldName.
func (a *App) SaveScenario(sheetID, oldName string, in dto.ScenarioInput) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return dto.MutationResponse{}, fmt.Errorf("введите название сценария")
	}
	sh, refs, err := a.parseScenarioCellsLocked(sheetID, in.ChangingCells)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	for _, sc := range sh.Scenarios {
		if strings.EqualFold(sc.Name, name) && !strings.EqualFold(sc.Name, oldName) {
			return dto.MutationResponse{}, fmt.Errorf("сценарий «%s» уже есть", name)
		}
	}
	if len(in.Values) != 0 && len(in.Values) != len(refs) {
		return dto.MutationResponse{}, fmt.Errorf("значений (%d) не столько, сколько изменяемых ячеек (%d)", len(in.Values), len(refs))
	}
	sc := workbook.Scenario{Name: name, Comment: strings.TrimSpace(in.Comment)}
	for i, ref := range refs {
		v := scenarioInputOf(sh, ref)
		if len(in.Values) != 0 {
			v = in.Values[i]
		}
		if strings.HasPrefix(v, "=") {
			return dto.MutationResponse{}, fmt.Errorf("значение для %s должно быть константой, а не формулой", ref)
		}
		sc.Cells = append(sc.Cells, workbook.ScenarioCell{Ref: ref, Value: v})
	}
	found := oldName == ""
	cmd := &command.ObjectsCommand{SheetID: sheetID, Name: "Scenario", Apply: func(sh *workbook.Sheet) error {
		if oldName == "" {
			sh.Scenarios = append(sh.Scenarios, sc)
			return nil
		}
		for i := range sh.Scenarios {
			if strings.EqualFold(sh.Scenarios[i].Name, oldName) {
				sh.Scenarios[i] = sc
				found = true
			}
		}
		if !found {
			return fmt.Errorf("сценарий «%s» не найден", oldName)
		}
		return nil
	}}
	if _, err := a.history.Execute(a.wb, cmd); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, false), nil
}

// DeleteScenario removes a scenario.
func (a *App) DeleteScenario(sheetID, name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(sheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	cmd := &command.ObjectsCommand{SheetID: sheetID, Name: "Delete Scenario", Apply: func(sh *workbook.Sheet) error {
		for i, sc := range sh.Scenarios {
			if strings.EqualFold(sc.Name, name) {
				sh.Scenarios = append(sh.Scenarios[:i:i], sh.Scenarios[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("сценарий «%s» не найден", name)
	}}
	if _, err := a.history.Execute(a.wb, cmd); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, false), nil
}

// ShowScenario writes the scenario's values into its changing cells (one undo step).
func (a *App) ShowScenario(sheetID, name string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	sc, ok := findScenario(sh, name)
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("сценарий «%s» не найден", name)
	}
	var cmds []command.Command
	for _, c := range sc.Cells {
		if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{Start: c.Ref, End: c.Ref}); err != nil {
			return dto.MutationResponse{}, err
		}
		if sh.DataTableAt(c.Ref) >= 0 {
			return dto.MutationResponse{}, fmt.Errorf("ячейка %s входит в таблицу данных", c.Ref)
		}
		cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: c.Ref, Raw: c.Value})
	}
	if len(cmds) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("в сценарии «%s» нет изменяемых ячеек", sc.Name)
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Show Scenario", Commands: cmds}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sheetID, true), nil
}

// ScenarioSummary builds a report on a new sheet: the changing cells and the result cells for the
// current values and for every scenario. Results are computed without touching the source sheet.
func (a *App) ScenarioSummary(sheetID, resultCells string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if len(sh.Scenarios) == 0 {
		return dto.MutationResponse{}, fmt.Errorf("на листе нет сценариев")
	}
	var results []coord.CellRef
	if strings.TrimSpace(resultCells) != "" {
		if _, results, err = a.parseScenarioCellsLocked(sheetID, resultCells); err != nil {
			return dto.MutationResponse{}, fmt.Errorf("ячейки результата: %w", err)
		}
	}

	// Changing cells: the union over all scenarios, in order of first appearance.
	var changing []coord.CellRef
	seen := map[coord.CellRef]bool{}
	for _, sc := range sh.Scenarios {
		for _, c := range sc.Cells {
			if !seen[c.Ref] {
				seen[c.Ref] = true
				changing = append(changing, c.Ref)
			}
		}
	}

	current := make([]value.Value, len(results))
	for i, r := range results {
		current[i] = sh.ValueAt(r)
	}
	perScenario := make([][]value.Value, len(sh.Scenarios))
	wasAuto := a.engine.AutoRecalc
	a.engine.AutoRecalc = true
	for si, sc := range sh.Scenarios {
		subs := make([]cellSub, 0, len(sc.Cells))
		for _, c := range sc.Cells {
			subs = append(subs, cellSub{ref: c.Ref, val: scenarioValue(c.Value)})
		}
		vals := make([]value.Value, len(results))
		a.withSubstitutionsLocked(sh, subs, func() {
			for i, r := range results {
				vals[i] = sh.ValueAt(r)
			}
		})
		perScenario[si] = vals
	}
	a.engine.AutoRecalc = wasAuto

	styleOf := func(ref coord.CellRef) uint32 { return sh.Grid.GetRecord(ref).StyleID }
	scenarios := workbook.CloneScenarios(sh.Scenarios)
	srcName := sh.Name
	cs, err := a.history.Execute(a.wb, &command.CreateSheetCommand{
		LabelText: "Scenario Summary",
		SheetName: "Сводка сценариев",
		Populate: func(out *workbook.Sheet) error {
			boldStyle := a.wb.Styles.Get(style.DefaultStyleID)
			boldStyle.Font.Bold = true
			bold := a.wb.Styles.Intern(boldStyle)
			put := func(r, c int32, v value.Value, styleID uint32) {
				ref := coord.CellRef{Row: r, Col: c}
				rec := out.Grid.GetRecord(ref)
				rec.StyleID = styleID
				out.Grid.ApplyValue(&rec, v)
				out.Grid.SetRecord(ref, rec)
			}
			put(0, 0, value.String("Структура сценария: лист «"+srcName+"»"), bold)
			put(1, 2, value.String("Текущие значения:"), bold)
			for si, sc := range scenarios {
				put(1, int32(3+si), value.String(sc.Name), bold)
			}
			row := int32(2)
			put(row, 0, value.String("Изменяемые:"), bold)
			row++
			for _, ref := range changing {
				put(row, 1, value.String(absA1(ref)), 0)
				put(row, 2, sh.ValueAt(ref), styleOf(ref))
				for si, sc := range scenarios {
					for _, c := range sc.Cells {
						if c.Ref == ref {
							put(row, int32(3+si), scenarioValue(c.Value), styleOf(ref))
						}
					}
				}
				row++
			}
			if len(results) > 0 {
				put(row, 0, value.String("Результат:"), bold)
				row++
				for i, ref := range results {
					put(row, 1, value.String(absA1(ref)), 0)
					put(row, 2, current[i], styleOf(ref))
					for si := range scenarios {
						put(row, int32(3+si), perScenario[si][i], styleOf(ref))
					}
					row++
				}
			}
			put(row+1, 0, value.String("«Текущие значения» — значения изменяемых ячеек на момент создания отчёта."), 0)
			out.SetColWidth(0, 120)
			out.SetColWidth(1, 120)
			return nil
		},
	})
	if err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(cs.SheetID, true), nil
}

func findScenario(sh *workbook.Sheet, name string) (workbook.Scenario, bool) {
	for _, sc := range sh.Scenarios {
		if strings.EqualFold(sc.Name, name) {
			return sc, true
		}
	}
	return workbook.Scenario{}, false
}

// parseScenarioCellsLocked expands "B1:B3; D5" (separators ; or ,) into single cells of sheetID.
func (a *App) parseScenarioCellsLocked(sheetID, text string) (*workbook.Sheet, []coord.CellRef, error) {
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return nil, nil, err
	}
	var refs []coord.CellRef
	seen := map[coord.CellRef]bool{}
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == ',' }) {
		if strings.TrimSpace(part) == "" {
			continue
		}
		psh, rg, err := a.parseSheetRangeLocked(sheetID, part)
		if err != nil {
			return nil, nil, err
		}
		if psh.ID != sheetID {
			return nil, nil, fmt.Errorf("ячейки должны быть на текущем листе")
		}
		for r := rg.Start.Row; r <= rg.End.Row; r++ {
			for c := rg.Start.Col; c <= rg.End.Col; c++ {
				ref := coord.CellRef{Row: r, Col: c}
				if !seen[ref] {
					seen[ref] = true
					refs = append(refs, ref)
				}
				if len(refs) > maxScenarioCells {
					return nil, nil, fmt.Errorf("не больше %d ячеек", maxScenarioCells)
				}
			}
		}
	}
	if len(refs) == 0 {
		return nil, nil, fmt.Errorf("укажите ячейки")
	}
	return sh, refs, nil
}

// scenarioInputOf is the cell's current value as scenario input text.
func scenarioInputOf(sh *workbook.Sheet, ref coord.CellRef) string {
	return valueRaw(sh.ValueAt(ref))
}

// scenarioValue parses stored scenario text into a cell value.
func scenarioValue(raw string) value.Value {
	p := value.ParseUserInput(raw)
	if p.IsFormula {
		return value.String(raw)
	}
	return p.Value
}

func absA1(ref coord.CellRef) string {
	return fmt.Sprintf("$%s$%d", coord.ColToName(ref.Col), ref.Row+1)
}
