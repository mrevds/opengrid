package analysis

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const (
	starlarkMaxSteps   uint64 = 200_000
	starlarkTimeout           = 5 * time.Second
	maxMacroRangeCells int64  = 100_000
)

// macroStylePatch holds optional style overrides parsed from sheet.set_style kwargs.
type macroStylePatch struct {
	bold   *bool
	italic *bool
	fill   *string
	color  *string
	numFmt *string
}

func (p macroStylePatch) apply(s style.Style) style.Style {
	if p.bold != nil {
		s.Font.Bold = *p.bold
	}
	if p.italic != nil {
		s.Font.Italic = *p.italic
	}
	if p.color != nil {
		s.Font.Color = *p.color
		s.Font.Theme = style.ThemeColor{}
	}
	if p.fill != nil {
		s.FillColor = *p.fill
		s.FillTheme = style.ThemeColor{}
	}
	if p.numFmt != nil {
		s.NumFmt = *p.numFmt
	}
	return s
}

// stagedSheet tracks in-memory cell writes and clears for a real or newly added sheet
// so reads (get/range) observe earlier writes without mutating wb until commit.
type stagedSheet struct {
	name        string
	real        *workbook.Sheet
	isNew       bool
	cells       map[coord.CellRef]string
	clears      []coord.RangeRef
	pendingCmds []func(sheetID string) command.Command
}

func newStagedSheet(name string, real *workbook.Sheet, isNew bool) *stagedSheet {
	return &stagedSheet{
		name:  name,
		real:  real,
		isNew: isNew,
		cells: make(map[coord.CellRef]string),
	}
}

func (st *stagedSheet) setCell(ref coord.CellRef, raw string) {
	st.cells[ref] = raw
}

func (st *stagedSheet) clearRange(rg coord.RangeRef) {
	norm := rg.Normalize()
	for ref := range st.cells {
		if norm.Contains(ref) {
			delete(st.cells, ref)
		}
	}
	st.clears = append(st.clears, norm)
}

func (st *stagedSheet) isCleared(ref coord.CellRef) bool {
	for _, rg := range st.clears {
		if rg.Contains(ref) {
			return true
		}
	}
	return false
}

type macroSession struct {
	wb            *workbook.Workbook
	activeSheetID string
	bySheetID     map[string]*stagedSheet
	byLowerName   map[string]*stagedSheet
	addedOrder    []*stagedSheet
	cmds          []command.Command
	opsCount      int
	logs          []string
}

func newMacroSession(wb *workbook.Workbook, activeSheetID string) *macroSession {
	s := &macroSession{
		wb:            wb,
		activeSheetID: activeSheetID,
		bySheetID:     make(map[string]*stagedSheet, len(wb.Sheets)),
		byLowerName:   make(map[string]*stagedSheet, len(wb.Sheets)),
	}
	for _, sh := range wb.Sheets {
		st := newStagedSheet(sh.Name, sh, false)
		s.bySheetID[sh.ID] = st
		s.byLowerName[strings.ToLower(sh.Name)] = st
	}
	return s
}

func (m *macroSession) getCellValue(st *stagedSheet, ref coord.CellRef) starlark.Value {
	if raw, ok := st.cells[ref]; ok {
		if raw == "" {
			return starlark.None
		}
		parsed := value.ParseUserInput(raw)
		if parsed.IsFormula {
			return starlark.String(parsed.FormulaRaw)
		}
		return cellValueToStarlark(parsed.Value)
	}
	if st.isCleared(ref) {
		return starlark.None
	}
	if st.real != nil {
		v := st.real.ValueAt(ref)
		if !v.IsEmpty() {
			return cellValueToStarlark(v)
		}
	}
	return starlark.None
}

func (m *macroSession) nextDefaultSheetName() string {
	for i := len(m.wb.Sheets) + len(m.addedOrder) + 1; ; i++ {
		candidate := "Sheet" + strconv.Itoa(i)
		if _, exists := m.byLowerName[strings.ToLower(candidate)]; !exists {
			return candidate
		}
	}
}

func (m *macroSession) enqueueSheetCmd(st *stagedSheet, factory func(sheetID string) command.Command) {
	m.opsCount++
	if st.isNew {
		st.pendingCmds = append(st.pendingCmds, factory)
		return
	}
	m.cmds = append(m.cmds, factory(st.real.ID))
}

// RunStarlarkMacro executes a sandboxed Starlark script against wb and commits all
// mutations as a single undoable BatchCommand through hist.
func RunStarlarkMacro(wb *workbook.Workbook, hist *command.History, sheetID, source string) (ScriptOutput, error) {
	if wb == nil {
		return ScriptOutput{}, errors.New("macro: nil workbook")
	}
	if sheetID == "" {
		sheetID = wb.ActiveSheetID
	}
	if _, err := wb.SheetByID(sheetID); err != nil {
		return ScriptOutput{}, err
	}

	session := newMacroSession(wb, sheetID)
	activeStaged := session.bySheetID[sheetID]
	activeHandle := &starlarkSheet{session: session, staged: activeStaged}
	wbHandle := &starlarkWorkbook{session: session}

	thread := &starlark.Thread{
		Name: "opengrid-macro",
		Print: func(_ *starlark.Thread, msg string) {
			session.logs = append(session.logs, msg)
		},
	}
	thread.SetMaxExecutionSteps(starlarkMaxSteps)
	timer := time.AfterFunc(starlarkTimeout, func() {
		thread.Cancel("macro execution timeout")
	})
	defer timer.Stop()

	predeclared := starlark.StringDict{
		"sheet":    activeHandle,
		"workbook": wbHandle,
		"log":      starlark.NewBuiltin("log", session.builtinLog),
	}

	opts := &syntax.FileOptions{
		Set:             true,
		While:           true,
		TopLevelControl: true,
		GlobalReassign:  true,
		Recursion:       true,
	}

	if _, err := starlark.ExecFileOptions(opts, thread, "macro.star", source, predeclared); err != nil {
		return ScriptOutput{}, err
	}

	if len(session.cmds) > 0 {
		batch := &command.BatchCommand{
			Name:     "Run Macro",
			Commands: session.cmds,
		}
		if hist != nil {
			if _, err := hist.Execute(wb, batch); err != nil {
				return ScriptOutput{}, err
			}
		} else {
			if _, err := batch.Do(wb); err != nil {
				return ScriptOutput{}, err
			}
		}
	}

	return ScriptOutput{
		CommandsApplied: session.opsCount,
		Logs:            session.logs,
	}, nil
}

func (m *macroSession) builtinLog(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if len(kwargs) > 0 {
		return nil, errors.New("log: unexpected keyword arguments")
	}
	parts := make([]string, len(args))
	for i, arg := range args {
		if s, ok := arg.(starlark.String); ok {
			parts[i] = string(s)
		} else {
			parts[i] = arg.String()
		}
	}
	m.logs = append(m.logs, strings.Join(parts, " "))
	return starlark.None, nil
}

type starlarkSheet struct {
	session *macroSession
	staged  *stagedSheet
}

func (s *starlarkSheet) String() string        { return fmt.Sprintf("<sheet %q>", s.staged.name) }
func (s *starlarkSheet) Type() string          { return "sheet" }
func (s *starlarkSheet) Freeze()               {}
func (s *starlarkSheet) Truth() starlark.Bool  { return starlark.True }
func (s *starlarkSheet) Hash() (uint32, error) { return 0, errors.New("unhashable type: sheet") }

func (s *starlarkSheet) AttrNames() []string {
	return []string{"clear", "get", "name", "range", "set", "set_style"}
}

func (s *starlarkSheet) Attr(name string) (starlark.Value, error) {
	switch name {
	case "name":
		return starlark.String(s.staged.name), nil
	case "get":
		return starlark.NewBuiltin("sheet.get", s.get), nil
	case "set":
		return starlark.NewBuiltin("sheet.set", s.set), nil
	case "clear":
		return starlark.NewBuiltin("sheet.clear", s.clear), nil
	case "range":
		return starlark.NewBuiltin("sheet.range", s.getRange), nil
	case "set_style":
		return starlark.NewBuiltin("sheet.set_style", s.setStyle), nil
	default:
		return nil, nil
	}
}

func (s *starlarkSheet) checkEditable() error {
	if s.staged.real != nil && s.staged.real.Protected {
		return fmt.Errorf("macro: sheet %q is protected", s.staged.name)
	}
	return nil
}

func (s *starlarkSheet) get(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var a1 string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "a1", &a1); err != nil {
		return nil, err
	}
	ref, err := coord.ParseA1(a1)
	if err != nil {
		return nil, err
	}
	return s.session.getCellValue(s.staged, ref), nil
}

func (s *starlarkSheet) set(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var (
		a1  string
		val starlark.Value
	)
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "a1", &a1, "val", &val); err != nil {
		return nil, err
	}
	if err := s.checkEditable(); err != nil {
		return nil, err
	}
	ref, err := coord.ParseA1(a1)
	if err != nil {
		return nil, err
	}
	raw, err := starlarkToCellRaw(val)
	if err != nil {
		return nil, err
	}
	s.staged.setCell(ref, raw)
	s.session.enqueueSheetCmd(s.staged, func(sid string) command.Command {
		return &command.SetCellInputCommand{
			SheetID: sid,
			Ref:     ref,
			Raw:     raw,
		}
	})
	return starlark.None, nil
}

func (s *starlarkSheet) clear(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var rangeA1 string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "range_a1", &rangeA1); err != nil {
		return nil, err
	}
	if err := s.checkEditable(); err != nil {
		return nil, err
	}
	rg, err := coord.ParseRangeA1(rangeA1)
	if err != nil {
		return nil, err
	}
	s.staged.clearRange(rg)
	s.session.enqueueSheetCmd(s.staged, func(sid string) command.Command {
		return &command.ClearRangeCommand{
			SheetID: sid,
			Range:   rg,
		}
	})
	return starlark.None, nil
}

func (s *starlarkSheet) getRange(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var (
		a1    string
		b2Val starlark.Value = starlark.None
	)
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "a1", &a1, "b2?", &b2Val); err != nil {
		return nil, err
	}
	var (
		rg  coord.RangeRef
		err error
	)
	if b2Val == nil || b2Val == starlark.None {
		rg, err = coord.ParseRangeA1(a1)
		if err != nil {
			return nil, err
		}
	} else {
		b2Str, ok := b2Val.(starlark.String)
		if !ok {
			return nil, fmt.Errorf("sheet.range: for parameter b2: got %s, want string", b2Val.Type())
		}
		start, err1 := coord.ParseA1(a1)
		if err1 != nil {
			return nil, err1
		}
		end, err2 := coord.ParseA1(string(b2Str))
		if err2 != nil {
			return nil, err2
		}
		rg = coord.RangeRef{Start: start, End: end}.Normalize()
	}

	if rg.Area() > maxMacroRangeCells {
		return nil, fmt.Errorf("macro: range %s exceeds max cell limit (%d)", rg.String(), maxMacroRangeCells)
	}

	numRows := int(rg.End.Row - rg.Start.Row + 1)
	numCols := int(rg.End.Col - rg.Start.Col + 1)
	rows := make([]starlark.Value, numRows)
	for r := 0; r < numRows; r++ {
		cols := make([]starlark.Value, numCols)
		for c := 0; c < numCols; c++ {
			ref := coord.CellRef{Row: rg.Start.Row + int32(r), Col: rg.Start.Col + int32(c)}
			cols[c] = s.session.getCellValue(s.staged, ref)
		}
		rows[r] = starlark.NewList(cols)
	}
	return starlark.NewList(rows), nil
}

func (s *starlarkSheet) setStyle(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var (
		rangeA1   string
		boldVal   starlark.Value = starlark.None
		italicVal starlark.Value = starlark.None
		fillVal   starlark.Value = starlark.None
		colorVal  starlark.Value = starlark.None
		numFmtVal starlark.Value = starlark.None
	)
	if err := starlark.UnpackArgs(
		b.Name(), args, kwargs,
		"range_a1", &rangeA1,
		"bold?", &boldVal,
		"italic?", &italicVal,
		"fill?", &fillVal,
		"color?", &colorVal,
		"num_fmt?", &numFmtVal,
	); err != nil {
		return nil, err
	}
	if err := s.checkEditable(); err != nil {
		return nil, err
	}
	rg, err := coord.ParseRangeA1(rangeA1)
	if err != nil {
		return nil, err
	}
	isFullCol := rg.Start.Row == 0 && rg.End.Row == coord.MaxRows-1
	isFullRow := rg.Start.Col == 0 && rg.End.Col == coord.MaxCols-1
	if !isFullCol && !isFullRow && rg.Area() > maxMacroRangeCells {
		return nil, fmt.Errorf("macro: style range %s exceeds max cell limit (%d)", rg.String(), maxMacroRangeCells)
	}

	var patch macroStylePatch
	if patch.bold, err = unpackOptionalBool("bold", boldVal); err != nil {
		return nil, err
	}
	if patch.italic, err = unpackOptionalBool("italic", italicVal); err != nil {
		return nil, err
	}
	if patch.fill, err = unpackOptionalString("fill", fillVal); err != nil {
		return nil, err
	}
	if patch.color, err = unpackOptionalString("color", colorVal); err != nil {
		return nil, err
	}
	if patch.numFmt, err = unpackOptionalString("num_fmt", numFmtVal); err != nil {
		return nil, err
	}

	s.session.enqueueSheetCmd(s.staged, func(sid string) command.Command {
		return &command.PatchRangeStyleCommand{
			SheetID: sid,
			Range:   rg,
			Desc:    "Run Macro Style",
			Patch:   patch.apply,
		}
	})
	return starlark.None, nil
}

type starlarkWorkbook struct {
	session *macroSession
}

func (w *starlarkWorkbook) String() string        { return "<workbook>" }
func (w *starlarkWorkbook) Type() string          { return "workbook" }
func (w *starlarkWorkbook) Freeze()               {}
func (w *starlarkWorkbook) Truth() starlark.Bool  { return starlark.True }
func (w *starlarkWorkbook) Hash() (uint32, error) { return 0, errors.New("unhashable type: workbook") }

func (w *starlarkWorkbook) AttrNames() []string {
	return []string{"active_sheet", "add_sheet", "sheet", "sheets"}
}

func (w *starlarkWorkbook) Attr(name string) (starlark.Value, error) {
	switch name {
	case "sheets":
		return starlark.NewBuiltin("workbook.sheets", w.sheets), nil
	case "sheet":
		return starlark.NewBuiltin("workbook.sheet", w.sheet), nil
	case "active_sheet":
		return starlark.NewBuiltin("workbook.active_sheet", w.activeSheet), nil
	case "add_sheet":
		return starlark.NewBuiltin("workbook.add_sheet", w.addSheet), nil
	default:
		return nil, nil
	}
}

func (w *starlarkWorkbook) sheets(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0); err != nil {
		return nil, err
	}
	items := make([]starlark.Value, 0, len(w.session.wb.Sheets)+len(w.session.addedOrder))
	for _, sh := range w.session.wb.Sheets {
		items = append(items, starlark.String(sh.Name))
	}
	for _, st := range w.session.addedOrder {
		items = append(items, starlark.String(st.name))
	}
	return starlark.NewList(items), nil
}

func (w *starlarkWorkbook) sheet(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var name string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "name", &name); err != nil {
		return nil, err
	}
	st, ok := w.session.byLowerName[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("macro: sheet %q not found", name)
	}
	return &starlarkSheet{session: w.session, staged: st}, nil
}

func (w *starlarkWorkbook) activeSheet(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0); err != nil {
		return nil, err
	}
	st := w.session.bySheetID[w.session.activeSheetID]
	return &starlarkSheet{session: w.session, staged: st}, nil
}

func (w *starlarkWorkbook) addSheet(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var name string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "name", &name); err != nil {
		return nil, err
	}
	if w.session.wb.ProtectStructure {
		return nil, errors.New("macro: workbook structure is protected")
	}
	if name == "" {
		name = w.session.nextDefaultSheetName()
	}
	if err := workbook.ValidateSheetName(name); err != nil {
		return nil, err
	}
	lower := strings.ToLower(name)
	if _, exists := w.session.byLowerName[lower]; exists {
		return nil, fmt.Errorf("macro: sheet %q already exists", name)
	}

	st := newStagedSheet(name, nil, true)
	w.session.byLowerName[lower] = st
	w.session.addedOrder = append(w.session.addedOrder, st)
	w.session.opsCount++

	wb := w.session.wb
	w.session.cmds = append(w.session.cmds, &command.CreateSheetCommand{
		LabelText:      "Add Sheet " + name,
		SheetName:      name,
		RecalcOnChange: true,
		Populate: func(sh *workbook.Sheet) error {
			return populateStagedSheet(wb, sh, st.pendingCmds)
		},
	})
	return &starlarkSheet{session: w.session, staged: st}, nil
}

type batchRecalcToggle interface {
	SetAutoRecalc(enabled bool) bool
}

func populateStagedSheet(wb *workbook.Workbook, sh *workbook.Sheet, factories []func(sheetID string) command.Command) error {
	if len(factories) == 0 {
		return nil
	}
	var toggle batchRecalcToggle
	prevAuto := false
	if len(factories) > 1 {
		if t, ok := wb.Recalc.(batchRecalcToggle); ok {
			toggle = t
			prevAuto = toggle.SetAutoRecalc(false)
		}
	}
	for _, makeCmd := range factories {
		cmd := makeCmd(sh.ID)
		if _, err := cmd.Do(wb); err != nil {
			if toggle != nil {
				toggle.SetAutoRecalc(prevAuto)
			}
			return err
		}
	}
	if toggle != nil {
		toggle.SetAutoRecalc(prevAuto)
	}
	return nil
}

func unpackOptionalBool(param string, v starlark.Value) (*bool, error) {
	if v == nil || v == starlark.None {
		return nil, nil
	}
	b, ok := v.(starlark.Bool)
	if !ok {
		return nil, fmt.Errorf("sheet.set_style: for parameter %s: got %s, want bool", param, v.Type())
	}
	out := bool(b)
	return &out, nil
}

func unpackOptionalString(param string, v starlark.Value) (*string, error) {
	if v == nil || v == starlark.None {
		return nil, nil
	}
	s, ok := v.(starlark.String)
	if !ok {
		return nil, fmt.Errorf("sheet.set_style: for parameter %s: got %s, want string", param, v.Type())
	}
	out := string(s)
	return &out, nil
}

func starlarkToCellRaw(v starlark.Value) (string, error) {
	switch val := v.(type) {
	case starlark.NoneType:
		return "", nil
	case starlark.Bool:
		if bool(val) {
			return "TRUE", nil
		}
		return "FALSE", nil
	case starlark.Int:
		return val.String(), nil
	case starlark.Float:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", errors.New("macro: cannot set cell to NaN or Inf")
		}
		return strconv.FormatFloat(f, 'g', -1, 64), nil
	case starlark.String:
		return string(val), nil
	default:
		return "", fmt.Errorf("macro: unsupported cell value type %s", v.Type())
	}
}

func cellValueToStarlark(v value.Value) starlark.Value {
	switch v.Kind {
	case value.KindEmpty:
		return starlark.None
	case value.KindBool:
		return starlark.Bool(v.Bool)
	case value.KindString:
		return starlark.String(v.Str)
	case value.KindError:
		return starlark.String(v.Err.String())
	case value.KindNumber:
		if !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) && v.Num == math.Trunc(v.Num) &&
			v.Num >= -9223372036854775808.0 && v.Num < 9223372036854775808.0 {
			return starlark.MakeInt64(int64(v.Num))
		}
		return starlark.Float(v.Num)
	default:
		return starlark.None
	}
}
