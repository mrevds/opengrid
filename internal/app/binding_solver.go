package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/solver"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const maxSolverVars = 200

type solverExpandedConstraint struct {
	lhsSh    *workbook.Sheet
	lhsRef   coord.CellRef
	op       solver.ConstraintOp
	rhsSh    *workbook.Sheet
	rhsRef   coord.CellRef
	hasRRef  bool
	rhsConst float64
	rhsText  string
	varIdx   int // >= 0 for int/bin
}

// RunSolver implements Data → Solver ("Поиск решения"): optimizes ObjectiveCell by adjusting
// ChangingCells subject to Constraints using Simplex (linear) or Nelder-Mead (nonlinear/integer).
// On success, updates the changing cells (and optionally builds an Answer Report sheet) in one Undo step.
func (a *App) RunSolver(sheetID string, req dto.SolverRequest) (dto.SolverResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.SolverResponse{}, err
	}

	// 1. Parse and validate objective cell.
	objSh, objRg, err := a.parseSheetRangeLocked(sheetID, req.ObjectiveCell)
	if err != nil {
		return dto.SolverResponse{}, fmt.Errorf("целевая ячейка: %w", err)
	}
	if objSh.ID != sheetID {
		return dto.SolverResponse{}, fmt.Errorf("целевая ячейка должна быть на текущем листе")
	}
	objRg = objRg.Normalize()
	if objRg.Start != objRg.End {
		return dto.SolverResponse{}, fmt.Errorf("целевая ячейка должна быть одной ячейкой, а не диапазоном")
	}
	objRef := objRg.Start
	if sh.Grid.GetRecord(objRef).FormulaID == 0 {
		return dto.SolverResponse{}, fmt.Errorf("целевая ячейка %s должна содержать формулу", objRef.String())
	}

	// 2. Parse and validate changing cells (supports "B2:B4; D2").
	varRefs, err := a.parseSolverChangingCellsLocked(sheetID, req.ChangingCells)
	if err != nil {
		return dto.SolverResponse{}, fmt.Errorf("изменяемые ячейки: %w", err)
	}
	varIndex := make(map[coord.CellRef]int, len(varRefs))
	for i, ref := range varRefs {
		if err := a.checkRangeEditableLocked(sheetID, coord.RangeRef{Start: ref, End: ref}); err != nil {
			return dto.SolverResponse{}, err
		}
		if sh.Grid.GetRecord(ref).FormulaID != 0 {
			return dto.SolverResponse{}, fmt.Errorf("изменяемая ячейка %s содержит формулу — укажите ячейки с числами", ref.String())
		}
		if sh.DataTableAt(ref) >= 0 {
			return dto.SolverResponse{}, fmt.Errorf("ячейка %s входит в таблицу данных", ref.String())
		}
		varIndex[ref] = i
	}

	// 3. Parse and expand constraints (ranges expand element-wise, matching Excel Solver).
	expanded, err := a.expandSolverConstraintsLocked(sheetID, req.Constraints, varIndex)
	if err != nil {
		return dto.SolverResponse{}, err
	}

	// 4. Parse goal and method.
	goal := solver.GoalKind(strings.ToLower(strings.TrimSpace(req.Goal)))
	if goal == "" {
		goal = solver.GoalMax
	}
	switch goal {
	case solver.GoalMax, solver.GoalMin, solver.GoalValue:
	default:
		return dto.SolverResponse{}, fmt.Errorf("неизвестная цель оптимизации: %s", req.Goal)
	}
	method := solver.MethodKind(strings.ToLower(strings.TrimSpace(req.Method)))
	if method == "" {
		method = solver.MethodAuto
	}
	switch method {
	case solver.MethodAuto, solver.MethodSimplex, solver.MethodNonlinear:
	default:
		return dto.SolverResponse{}, fmt.Errorf("неизвестный метод решения: %s", req.Method)
	}

	// 5. Capture original values and build variable type labels.
	origX := make([]float64, len(varRefs))
	savedRecs := make([]storage.CellRecord, len(varRefs))
	varTypes := make([]string, len(varRefs))
	for i := range varTypes {
		varTypes[i] = "Непрерывная"
	}
	for _, c := range expanded {
		if c.op == solver.OpInt && c.varIdx >= 0 && varTypes[c.varIdx] != "Бинарная" {
			varTypes[c.varIdx] = "Целая"
		}
		if c.op == solver.OpBin && c.varIdx >= 0 {
			varTypes[c.varIdx] = "Бинарная"
		}
	}
	for i, ref := range varRefs {
		savedRecs[i] = sh.Grid.GetRecord(ref)
		v := sh.Grid.RecordToValue(savedRecs[i])
		if v.Kind == value.KindNumber {
			origX[i] = v.Num
		}
	}

	origObjVal := sh.ValueAt(objRef)
	origObj := 0.0
	if origObjVal.Kind == value.KindNumber {
		origObj = origObjVal.Num
	}

	specs := make([]solver.ConstraintSpec, len(expanded))
	algIndices := make([]int, 0, len(expanded))
	for i, c := range expanded {
		specs[i] = solver.ConstraintSpec{Op: c.op, VarIndex: c.varIdx}
		if c.op == solver.OpLE || c.op == solver.OpGE || c.op == solver.OpEQ {
			algIndices = append(algIndices, i)
		}
	}

	// 6. Run solver with temporary cell mutations; always restore exact original records before committing.
	wasAuto := a.engine.SetAutoRecalc(true)
	restoreOriginals := func() {
		for i, ref := range varRefs {
			sh.Grid.SetRecord(ref, savedRecs[i])
		}
		a.engine.OnCellsChanged(a.wb, sheetID, varRefs)
		a.engine.SetAutoRecalc(wasAuto)
	}

	evalModel := func(x []float64) (float64, []float64, []float64, bool) {
		for i, ref := range varRefs {
			rec := savedRecs[i]
			rec.FormulaID = 0
			rec.Spilled = false
			sh.Grid.ApplyValue(&rec, value.Number(x[i]))
			sh.Grid.SetRecord(ref, rec)
		}
		a.engine.OnCellsChanged(a.wb, sheetID, varRefs)

		ov := sh.ValueAt(objRef)
		if ov.Kind != value.KindNumber || math.IsNaN(ov.Num) || math.IsInf(ov.Num, 0) {
			return 0, nil, nil, false
		}
		if len(algIndices) == 0 {
			return ov.Num, nil, nil, true
		}
		lhs := make([]float64, len(algIndices))
		rhs := make([]float64, len(algIndices))
		for k, idx := range algIndices {
			ec := expanded[idx]
			lv := ec.lhsSh.ValueAt(ec.lhsRef)
			if lv.Kind != value.KindNumber || math.IsNaN(lv.Num) || math.IsInf(lv.Num, 0) {
				return 0, nil, nil, false
			}
			lhs[k] = lv.Num
			if ec.hasRRef {
				rv := ec.rhsSh.ValueAt(ec.rhsRef)
				if rv.Kind != value.KindNumber || math.IsNaN(rv.Num) || math.IsInf(rv.Num, 0) {
					return 0, nil, nil, false
				}
				rhs[k] = rv.Num
			} else {
				rhs[k] = ec.rhsConst
			}
		}
		return ov.Num, lhs, rhs, true
	}

	res := solver.Solve(solver.Problem{
		NumVars:     len(varRefs),
		Initial:     origX,
		Goal:        goal,
		TargetValue: req.TargetValue,
		NonNegative: req.NonNegative,
		Method:      method,
		Constraints: specs,
		Eval:        evalModel,
		MaxIter:     req.MaxIter,
	})
	restoreOriginals()

	// Build structured variable & constraint summaries for both response and Answer Report.
	varDTOs := make([]dto.SolverVarResultDTO, len(varRefs))
	for i, ref := range varRefs {
		fin := origX[i]
		if len(res.X) == len(varRefs) {
			fin = res.X[i]
		}
		varDTOs[i] = dto.SolverVarResultDTO{
			Ref:      ref.String(),
			Original: origX[i],
			Final:    fin,
			VarType:  varTypes[i],
		}
	}

	cDTOs := make([]dto.SolverConstraintResultDTO, len(expanded))
	for i, ec := range expanded {
		lhsLabel := ec.lhsRef.String()
		if ec.lhsSh.ID != sheetID {
			lhsLabel = coord.QuoteSheetName(ec.lhsSh.Name) + "!" + lhsLabel
		}
		item := dto.SolverConstraintResultDTO{
			CellRef: lhsLabel,
			Op:      string(ec.op),
			RHS:     ec.rhsText,
		}
		if i < len(res.Constraints) {
			cr := res.Constraints[i]
			item.Value = cr.LHS
			item.RHSValue = cr.RHS
			item.Slack = cr.Slack
			item.Satisfied = cr.Satisfied
			switch {
			case !cr.Satisfied:
				item.Status = "Нарушено"
			case cr.Binding:
				item.Status = "Связанное"
			default:
				item.Status = "Не связанное"
			}
		}
		cDTOs[i] = item
	}

	out := dto.SolverResponse{
		Status:      string(res.Status),
		Message:     res.Message,
		MethodUsed:  string(res.MethodUsed),
		Iterations:  res.Iterations,
		OriginalObj: origObj,
		FinalObj:    res.Objective,
		Variables:   varDTOs,
		Constraints: cDTOs,
	}

	if res.Status != solver.StatusOptimal && res.Status != solver.StatusFeasible {
		out.Mutation = a.mutationRespNoRecalcLocked(sheetID, false)
		return out, nil
	}

	// 7. Commit variable updates (and optional Answer Report) as ONE undoable BatchCommand.
	cmds := make([]command.Command, 0, len(varRefs)+1)
	for i, ref := range varRefs {
		cmds = append(cmds, &command.SetCellInputCommand{
			SheetID: sheetID,
			Ref:     ref,
			Raw:     strconv.FormatFloat(res.X[i], 'g', 12, 64),
		})
	}

	var reportSheetName string
	var reportSheetID string
	if req.CreateReport {
		reportSheetName = a.uniqueSheetNameLocked("Отчёт по результатам")
		srcName := sh.Name
		objStyleID := sh.Grid.GetRecord(objRef).StyleID
		varStyleIDs := make([]uint32, len(varRefs))
		for i, ref := range varRefs {
			varStyleIDs[i] = sh.Grid.GetRecord(ref).StyleID
		}
		reportData := solverReportData{
			srcSheetName: srcName,
			objRef:       absA1(objRef),
			objStyleID:   objStyleID,
			goal:         goal,
			targetValue:  req.TargetValue,
			origObj:      origObj,
			finalObj:     res.Objective,
			vars:         varDTOs,
			varStyleIDs:  varStyleIDs,
			constraints:  cDTOs,
			methodUsed:   res.MethodUsed,
			statusMsg:    res.Message,
			iterations:   res.Iterations,
		}
		cmds = append(cmds, &command.CreateSheetCommand{
			LabelText: "Отчёт по результатам",
			SheetName: reportSheetName,
			Populate: func(rep *workbook.Sheet) error {
				populateSolverReportSheet(a.wb, rep, reportData)
				reportSheetID = rep.ID
				return nil
			},
		})
	}

	cs, err := a.history.Execute(a.wb, &command.BatchCommand{
		Name:     "Поиск решения",
		Commands: cmds,
	})
	if err != nil {
		return dto.SolverResponse{}, err
	}

	activeID := cs.SheetID
	if reportSheetID != "" {
		activeID = reportSheetID
		out.ReportSheetID = reportSheetID
		out.ReportSheetName = reportSheetName
	} else if activeID == "" {
		activeID = sheetID
	}
	out.Mutation = a.mutationRespLocked(activeID, true)
	return out, nil
}

func (a *App) parseSolverChangingCellsLocked(sheetID, text string) ([]coord.CellRef, error) {
	var refs []coord.CellRef
	seen := map[coord.CellRef]bool{}
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == ',' }) {
		if strings.TrimSpace(part) == "" {
			continue
		}
		psh, rg, err := a.parseSheetRangeLocked(sheetID, part)
		if err != nil {
			return nil, err
		}
		if psh.ID != sheetID {
			return nil, fmt.Errorf("изменяемые ячейки должны быть на текущем листе")
		}
		rg = rg.Normalize()
		for r := rg.Start.Row; r <= rg.End.Row; r++ {
			for c := rg.Start.Col; c <= rg.End.Col; c++ {
				ref := coord.CellRef{Row: r, Col: c}
				if !seen[ref] {
					seen[ref] = true
					refs = append(refs, ref)
				}
				if len(refs) > maxSolverVars {
					return nil, fmt.Errorf("не больше %d изменяемых ячеек", maxSolverVars)
				}
			}
		}
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("укажите изменяемые ячейки")
	}
	return refs, nil
}

func (a *App) expandSolverConstraintsLocked(sheetID string, raw []dto.SolverConstraintDTO, varIndex map[coord.CellRef]int) ([]solverExpandedConstraint, error) {
	var out []solverExpandedConstraint
	for idx, c := range raw {
		if strings.TrimSpace(c.CellRef) == "" {
			continue
		}
		lhsSh, lhsRg, err := a.parseSheetRangeLocked(sheetID, c.CellRef)
		if err != nil {
			return nil, fmt.Errorf("ограничение %d (левая часть): %w", idx+1, err)
		}
		lhsCells := expandRangeCells(lhsRg)
		op := solver.ConstraintOp(strings.ToLower(strings.TrimSpace(c.Op)))
		switch op {
		case solver.OpLE, solver.OpGE, solver.OpEQ:
			rhsStr := strings.TrimSpace(c.RHS)
			if rhsStr == "" {
				return nil, fmt.Errorf("ограничение %d: укажите правую часть", idx+1)
			}
			// Try numeric constant first (accepting comma decimal separator too).
			if num, errNum := parseSolverNumber(rhsStr); errNum == nil {
				for _, lr := range lhsCells {
					out = append(out, solverExpandedConstraint{
						lhsSh:    lhsSh,
						lhsRef:   lr,
						op:       op,
						rhsConst: num,
						rhsText:  rhsStr,
						varIdx:   -1,
					})
				}
				continue
			}
			rhsSh, rhsRg, errRef := a.parseSheetRangeLocked(sheetID, rhsStr)
			if errRef != nil {
				return nil, fmt.Errorf("ограничение %d (правая часть «%s»): укажите число или ссылку на ячейку", idx+1, rhsStr)
			}
			rhsCells := expandRangeCells(rhsRg)
			if len(rhsCells) != 1 && len(rhsCells) != len(lhsCells) {
				return nil, fmt.Errorf("ограничение %d: размер левой (%d) и правой (%d) частей не совпадает", idx+1, len(lhsCells), len(rhsCells))
			}
			for i, lr := range lhsCells {
				rr := rhsCells[0]
				if len(rhsCells) == len(lhsCells) {
					rr = rhsCells[i]
				}
				rText := rr.String()
				if rhsSh.ID != sheetID {
					rText = coord.QuoteSheetName(rhsSh.Name) + "!" + rText
				}
				out = append(out, solverExpandedConstraint{
					lhsSh:   lhsSh,
					lhsRef:  lr,
					op:      op,
					rhsSh:   rhsSh,
					rhsRef:  rr,
					hasRRef: true,
					rhsText: rText,
					varIdx:  -1,
				})
			}
		case solver.OpInt, solver.OpBin:
			if lhsSh.ID != sheetID {
				return nil, fmt.Errorf("ограничение %d (%s): ячейки должны входить в изменяемые ячейки", idx+1, op)
			}
			label := "целое"
			if op == solver.OpBin {
				label = "бинарное (0/1)"
			}
			for _, lr := range lhsCells {
				vi, ok := varIndex[lr]
				if !ok {
					return nil, fmt.Errorf("ограничение %d: ячейка %s должна быть среди изменяемых ячеек", idx+1, lr.String())
				}
				out = append(out, solverExpandedConstraint{
					lhsSh:   lhsSh,
					lhsRef:  lr,
					op:      op,
					rhsText: label,
					varIdx:  vi,
				})
			}
		default:
			return nil, fmt.Errorf("ограничение %d: неизвестный знак «%s»", idx+1, c.Op)
		}
	}
	return out, nil
}

func expandRangeCells(rg coord.RangeRef) []coord.CellRef {
	rg = rg.Normalize()
	out := make([]coord.CellRef, 0, (rg.End.Row-rg.Start.Row+1)*(rg.End.Col-rg.Start.Col+1))
	for r := rg.Start.Row; r <= rg.End.Row; r++ {
		for c := rg.Start.Col; c <= rg.End.Col; c++ {
			out = append(out, coord.CellRef{Row: r, Col: c})
		}
	}
	return out
}

func parseSolverNumber(s string) (float64, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	clean = strings.ReplaceAll(clean, ",", ".")
	return strconv.ParseFloat(clean, 64)
}

type solverReportData struct {
	srcSheetName string
	objRef       string
	objStyleID   uint32
	goal         solver.GoalKind
	targetValue  float64
	origObj      float64
	finalObj     float64
	vars         []dto.SolverVarResultDTO
	varStyleIDs  []uint32
	constraints  []dto.SolverConstraintResultDTO
	methodUsed   solver.MethodKind
	statusMsg    string
	iterations   int
}

func populateSolverReportSheet(wb *workbook.Workbook, rep *workbook.Sheet, d solverReportData) {
	baseSt := wb.Styles.Get(style.DefaultStyleID)

	titleSt := baseSt
	titleSt.Font.Bold = true
	titleSt.Font.Size = 13
	titleID := wb.Styles.Intern(titleSt)

	secSt := baseSt
	secSt.Font.Bold = true
	secID := wb.Styles.Intern(secSt)

	hdrSt := baseSt
	hdrSt.Font.Bold = true
	hdrSt.FillColor = "#E8EEF5"
	hdrSt.Borders.Bottom = style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	hdrID := wb.Styles.Intern(hdrSt)

	numSt := baseSt
	numSt.NumFmt = "#,##0.####"
	numID := wb.Styles.Intern(numSt)

	put := func(r, c int32, v value.Value, stID uint32) {
		ref := coord.CellRef{Row: r, Col: c}
		rec := rep.Grid.GetRecord(ref)
		rec.StyleID = stID
		rep.Grid.ApplyValue(&rec, v)
		rep.Grid.SetRecord(ref, rec)
	}

	styleOrNum := func(id uint32) uint32 {
		if id != style.DefaultStyleID && wb.Styles.Get(id).NumFmt != "" {
			return id
		}
		return numID
	}

	methodLabel := "Симплекс-метод (линейный)"
	if d.methodUsed == solver.MethodNonlinear {
		methodLabel = "Нелинейный (Нелдер — Мид)"
	}
	goalLabel := "Максимум"
	switch d.goal {
	case solver.GoalMin:
		goalLabel = "Минимум"
	case solver.GoalValue:
		goalLabel = fmt.Sprintf("Значение (%g)", d.targetValue)
	}

	row := int32(0)
	put(row, 0, value.String("Поиск решения — отчёт по результатам (лист «"+d.srcSheetName+"»)"), titleID)
	row += 2
	put(row, 0, value.String("Метод решения:"), secID)
	put(row, 1, value.String(methodLabel), 0)
	row++
	put(row, 0, value.String("Результат:"), secID)
	put(row, 1, value.String(d.statusMsg), 0)
	row++
	put(row, 0, value.String("Итераций:"), secID)
	put(row, 1, value.Number(float64(d.iterations)), 0)
	row += 2

	// Section 1: Objective cell.
	put(row, 0, value.String("Целевая ячейка"), secID)
	row++
	for c, h := range []string{"Ячейка", "Цель", "Исходное значение", "Результат"} {
		put(row, int32(c), value.String(h), hdrID)
	}
	row++
	put(row, 0, value.String(d.objRef), 0)
	put(row, 1, value.String(goalLabel), 0)
	put(row, 2, value.Number(d.origObj), styleOrNum(d.objStyleID))
	put(row, 3, value.Number(d.finalObj), styleOrNum(d.objStyleID))
	row += 2

	// Section 2: Changing cells.
	put(row, 0, value.String("Ячейки переменных"), secID)
	row++
	for c, h := range []string{"Ячейка", "Тип", "Исходное значение", "Результат"} {
		put(row, int32(c), value.String(h), hdrID)
	}
	row++
	for i, v := range d.vars {
		stID := numID
		if i < len(d.varStyleIDs) {
			stID = styleOrNum(d.varStyleIDs[i])
		}
		put(row, 0, value.String(v.Ref), 0)
		put(row, 1, value.String(v.VarType), 0)
		put(row, 2, value.Number(v.Original), stID)
		put(row, 3, value.Number(v.Final), stID)
		row++
	}

	// Section 3: Constraints.
	if len(d.constraints) > 0 {
		row++
		put(row, 0, value.String("Ограничения"), secID)
		row++
		for c, h := range []string{"Ячейка", "Значение", "Условие", "Статус", "Разница"} {
			put(row, int32(c), value.String(h), hdrID)
		}
		row++
		for _, c := range d.constraints {
			opText := c.Op
			switch c.Op {
			case "int":
				opText = "целое"
			case "bin":
				opText = "бинарное"
			}
			cond := fmt.Sprintf("%s %s %s", c.CellRef, opText, c.RHS)
			if c.Op == "int" || c.Op == "bin" {
				cond = fmt.Sprintf("%s — %s", c.CellRef, c.RHS)
			}
			put(row, 0, value.String(c.CellRef), 0)
			put(row, 1, value.Number(c.Value), numID)
			put(row, 2, value.String(cond), 0)
			put(row, 3, value.String(c.Status), 0)
			put(row, 4, value.Number(c.Slack), numID)
			row++
		}
	}

	rep.SetColWidth(0, 145)
	rep.SetColWidth(1, 155)
	rep.SetColWidth(2, 185)
	rep.SetColWidth(3, 145)
	rep.SetColWidth(4, 120)
}
