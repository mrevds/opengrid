// Package dag maintains the formula dependency graph, detects cycles,
// manages dynamic array spills (#SPILL!), rewrites references on structural edits,
// and executes incremental (level-parallel) topological recalculations.
package dag

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

const parallelLevelThreshold = 512

// CellKey uniquely identifies a cell across all sheets in a Workbook.
type CellKey struct {
	SheetID string
	Ref     coord.CellRef
}

type rangeSub struct {
	TargetSheetID string
	Range         coord.RangeRef
	Dependent     CellKey
}

type chunkBucketKey struct {
	SheetID string
	CR      int32
	CC      int32
}

type parsedFormula struct {
	raw        string
	expr       ast.Expr
	parseErr   bool
	volatile   bool
	directDeps []CellKey
	rangeDeps  []rangeSub
}

// Engine implements workbook.RecalcHook with AST caching, chunk-indexed range dependencies,
// dynamic array spilling (#SPILL!), cycle detection (#CYCLE!), structural reference rewriting,
// and level-parallel topological recalculation.
type Engine struct {
	evaluator     *eval.Evaluator
	AutoRecalc    bool
	Iterative     bool
	MaxIter       int
	MaxChange     float64
	formulas      map[CellKey]*parsedFormula
	directRev     map[CellKey]map[CellKey]struct{}
	rangeBuckets  map[chunkBucketKey][]rangeSub
	volatiles     map[CellKey]struct{}
	blockedSpills map[CellKey]struct{}
	deferredBuild bool
	deferredWB    *workbook.Workbook
}

// NewEngine creates a formula dependency and recalculation engine.
func NewEngine(reg *funcs.Registry) *Engine {
	return &Engine{
		evaluator:     eval.New(reg),
		AutoRecalc:    true,
		MaxIter:       100,
		MaxChange:     1e-5,
		formulas:      make(map[CellKey]*parsedFormula),
		directRev:     make(map[CellKey]map[CellKey]struct{}),
		rangeBuckets:  make(map[chunkBucketKey][]rangeSub),
		volatiles:     make(map[CellKey]struct{}),
		blockedSpills: make(map[CellKey]struct{}),
	}
}

// SetAutoRecalc toggles automatic per-cell recalculation and returns the previous setting.
func (e *Engine) SetAutoRecalc(enabled bool) bool {
	prev := e.AutoRecalc
	e.AutoRecalc = enabled
	return prev
}

// Evaluator returns the underlying AST evaluator.
func (e *Engine) Evaluator() *eval.Evaluator { return e.evaluator }

// Registry returns the function registry used by this engine.
func (e *Engine) Registry() *funcs.Registry { return e.evaluator.Registry }

// OnCellChanged updates dependency edges for (sheetID, ref) and recalculates all affected dependents
// (unless AutoRecalc is disabled for manual F9 recalculation mode).
func (e *Engine) OnCellChanged(wb *workbook.Workbook, sheetID string, ref coord.CellRef) []coord.CellRef {
	e.ensureBuilt(wb)
	key := CellKey{SheetID: sheetID, Ref: ref}

	// If a previously spilling formula was overwritten or deleted, clear its old spill cells first.
	var clearedRefs []coord.CellRef
	var spillAnchors []CellKey
	if sh, err := wb.SheetByID(sheetID); err == nil {
		if rec := sh.Grid.GetRecord(ref); rec.FormulaID == 0 {
			clearedRefs = clearSpillCells(sh, ref)
			delete(e.blockedSpills, key)
		}
		// If ref lies inside another formula's spill range, that anchor must re-evaluate
		// (so writing user data into a spill cell triggers #SPILL! instead of getting silently overwritten).
		for anchor, rg := range sh.Spills {
			if anchor != ref && rg.Normalize().Contains(ref) {
				spillAnchors = append(spillAnchors, CellKey{SheetID: sheetID, Ref: anchor})
			}
		}
	}

	e.syncCellFormula(wb, key)
	if !e.AutoRecalc {
		// Manual mode (Excel): a formula just entered is calculated, its dependents wait for F9.
		if _, ok := e.formulas[key]; ok {
			return e.recalcDirty(wb, map[CellKey]struct{}{key: {}}, sheetID)
		}
		return nil
	}
	dirty := e.collectDirty(key)
	for _, sa := range spillAnchors {
		for k := range e.collectDirty(sa) {
			dirty[k] = struct{}{}
		}
	}
	for _, cr := range clearedRefs {
		for k := range e.collectDirty(CellKey{SheetID: sheetID, Ref: cr}) {
			dirty[k] = struct{}{}
		}
	}
	return e.recalcDirty(wb, dirty, sheetID)
}

// OnCellsChanged recalculates the union of dependents for a batch of edited cells in one partial pass
// (avoiding a full-workbook RecalcAll on multi-cell edits like Paste or Delete).
func (e *Engine) OnCellsChanged(wb *workbook.Workbook, sheetID string, refs []coord.CellRef) []coord.CellRef {
	if len(refs) == 0 {
		return nil
	}
	e.ensureBuilt(wb)
	dirty := make(map[CellKey]struct{})
	sh, _ := wb.SheetByID(sheetID)

	for _, ref := range refs {
		key := CellKey{SheetID: sheetID, Ref: ref}
		var clearedRefs []coord.CellRef
		if sh != nil {
			if rec := sh.Grid.GetRecord(ref); rec.FormulaID == 0 {
				clearedRefs = clearSpillCells(sh, ref)
				delete(e.blockedSpills, key)
			}
			for anchor, rg := range sh.Spills {
				if anchor != ref && rg.Normalize().Contains(ref) {
					for k := range e.collectDirty(CellKey{SheetID: sheetID, Ref: anchor}) {
						dirty[k] = struct{}{}
					}
				}
			}
		}
		e.syncCellFormula(wb, key)
		if !e.AutoRecalc {
			if _, ok := e.formulas[key]; ok {
				dirty[key] = struct{}{}
			}
			continue
		}
		for k := range e.collectDirty(key) {
			dirty[k] = struct{}{}
		}
		for _, cr := range clearedRefs {
			for k := range e.collectDirty(CellKey{SheetID: sheetID, Ref: cr}) {
				dirty[k] = struct{}{}
			}
		}
	}
	if len(dirty) == 0 {
		return nil
	}
	return e.recalcDirty(wb, dirty, sheetID)
}

// TraceCell returns same-sheet precedents (cells/range origins this cell reads) and
// dependents (cells that read this cell) for Excel-style Trace Precedents / Dependents arrows.
func (e *Engine) TraceCell(sheetID string, ref coord.CellRef) (precedents []coord.CellRef, dependents []coord.CellRef) {
	e.ensureBuilt(nil)
	key := CellKey{SheetID: sheetID, Ref: ref}
	seenP := make(map[coord.CellRef]struct{})
	if pf, ok := e.formulas[key]; ok {
		for _, dep := range pf.directDeps {
			if dep.SheetID == sheetID {
				if _, dup := seenP[dep.Ref]; !dup {
					seenP[dep.Ref] = struct{}{}
					precedents = append(precedents, dep.Ref)
				}
			}
		}
		for _, sub := range pf.rangeDeps {
			if sub.TargetSheetID == sheetID {
				anchor := sub.Range.Normalize().Start
				if _, dup := seenP[anchor]; !dup {
					seenP[anchor] = struct{}{}
					precedents = append(precedents, anchor)
				}
			}
		}
	}
	seenD := make(map[coord.CellRef]struct{})
	for _, dep := range e.dependentsOf(key) {
		if dep.SheetID == sheetID {
			if _, dup := seenD[dep.Ref]; !dup {
				seenD[dep.Ref] = struct{}{}
				dependents = append(dependents, dep.Ref)
			}
		}
	}
	return precedents, dependents
}

// OnSheetRenamed rewrites explicit sheet references across all sheets when a tab is renamed.
func (e *Engine) OnSheetRenamed(wb *workbook.Workbook, oldName, newName string) {
	if oldName == "" || newName == "" || strings.EqualFold(oldName, newName) {
		return
	}
	for _, sh := range wb.Sheets {
		type upd struct {
			ref    coord.CellRef
			newRaw string
		}
		var updates []upd
		sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID == 0 {
				return true
			}
			raw := sh.FormulaByID(rec.FormulaID)
			parsed, err := parser.Parse(raw)
			if err != nil {
				return true
			}
			rewritten, changed := ast.RewriteForSheetRename(parsed, oldName, newName)
			if changed {
				updates = append(updates, upd{ref: ref, newRaw: "=" + rewritten.Format()})
			}
			return true
		})
		for _, u := range updates {
			rec := sh.Grid.GetRecord(u.ref)
			rec.FormulaID = sh.InternFormula(u.newRaw)
			sh.Grid.SetRecord(u.ref, rec)
			sh.Touch()
		}
	}
	e.RecalcAll(wb)
}

// OnStructuralEdit rewrites formula references across ALL sheets when rows or columns are inserted/deleted.
// Returns backups of modified formulas so Undo restores them verbatim.
func (e *Engine) OnStructuralEdit(wb *workbook.Workbook, targetSheetName string, isCol bool, atIndex, delta int32) []workbook.FormulaBackup {
	return e.rewriteOnShift(wb, targetSheetName, isCol, atIndex, delta, ast.FullBand)
}

// OnBandShift rewrites formula references and Named Ranges for "Insert/Delete cells" with shift:
// only references inside the band [bandLo, bandHi] on the perpendicular axis move.
func (e *Engine) OnBandShift(wb *workbook.Workbook, targetSheetName string, isCol bool, atIndex, delta, bandLo, bandHi int32) []workbook.FormulaBackup {
	return e.rewriteOnShift(wb, targetSheetName, isCol, atIndex, delta, ast.ShiftBand{Lo: bandLo, Hi: bandHi})
}

func (e *Engine) rewriteOnShift(wb *workbook.Workbook, targetSheetName string, isCol bool, atIndex, delta int32, band ast.ShiftBand) []workbook.FormulaBackup {
	e.ensureBuilt(wb)
	axis := ast.AxisRow
	if isCol {
		axis = ast.AxisCol
	}
	var backups []workbook.FormulaBackup
	for _, sh := range wb.Sheets {
		type update struct {
			ref    coord.CellRef
			oldRaw string
			newRaw string
		}
		var updates []update
		sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID == 0 {
				return true
			}
			oldRaw := sh.FormulaByID(rec.FormulaID)
			parsed, err := parser.Parse(oldRaw)
			if err != nil {
				return true
			}
			rewritten, changed := ast.RewriteForBandShift(parsed, sh.Name, targetSheetName, axis, atIndex, delta, band)
			if changed {
				updates = append(updates, update{
					ref:    ref,
					oldRaw: oldRaw,
					newRaw: "=" + rewritten.Format(),
				})
			}
			return true
		})

		for _, u := range updates {
			backups = append(backups, workbook.FormulaBackup{
				SheetID:    sh.ID,
				Ref:        u.ref,
				OldFormula: u.oldRaw,
			})
			rec := sh.Grid.GetRecord(u.ref)
			rec.FormulaID = sh.InternFormula(u.newRaw)
			sh.Grid.SetRecord(u.ref, rec)
			sh.Touch()
		}
	}

	// Also shift workbook-level Named Ranges referencing targetSheetName (or unqualified).
	for name, refersTo := range wb.Names {
		raw := refersTo
		if !strings.HasPrefix(raw, "=") {
			raw = "=" + raw
		}
		parsed, err := parser.Parse(raw)
		if err != nil {
			continue
		}
		rewritten, changed := ast.RewriteForBandShift(parsed, targetSheetName, targetSheetName, axis, atIndex, delta, band)
		if changed {
			wb.Names[name] = rewritten.Format()
		}
	}
	return backups
}

// RecalcOnOpen either performs an immediate RecalcAll or, for large workbooks (>5000 formulas)
// whose formula cells already carry cached values, defers DAG construction until first edit/query/F9.
func (e *Engine) RecalcOnOpen(wb *workbook.Workbook) {
	const lazyThreshold = 5000
	formulaCount := 0
	hasUncached := false
	for _, sh := range wb.Sheets {
		sh.Grid.ForEach(func(_ coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID != 0 {
				formulaCount++
				if rec.Kind == value.KindEmpty {
					hasUncached = true
					return false
				}
			}
			return true
		})
		if hasUncached {
			break
		}
	}
	if formulaCount > lazyThreshold && !hasUncached {
		e.refreshVolatileCellsOnOpen(wb)
		e.deferredBuild = true
		e.deferredWB = wb
		return
	}
	e.RecalcAll(wb)
}

func (e *Engine) refreshVolatileCellsOnOpen(wb *workbook.Workbook) {
	type volatileCell struct {
		sh   *workbook.Sheet
		ref  coord.CellRef
		expr ast.Expr
	}
	var targets []volatileCell
	for _, sh := range wb.Sheets {
		sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID == 0 {
				return true
			}
			raw := sh.FormulaByID(rec.FormulaID)
			if !hasVolatileHint(raw) {
				return true
			}
			expr, err := parser.Parse(raw)
			if err != nil {
				return true
			}
			if hasVolatileCall(expr, e.evaluator.Registry) {
				targets = append(targets, volatileCell{sh: sh, ref: ref, expr: expr})
			}
			return true
		})
	}
	if len(targets) == 0 {
		return
	}
	endPy := funcs.BeginPythonBatch()
	defer endPy()
	for _, t := range targets {
		res := e.evaluator.EvalResult(wb, t.sh.ID, t.ref, t.expr)
		e.applyCellResult(t.sh, t.ref, res, false)
	}
}

func hasVolatileHint(raw string) bool {
	up := strings.ToUpper(raw)
	return strings.Contains(up, "NOW(") ||
		strings.Contains(up, "TODAY(") ||
		strings.Contains(up, "RAND(") ||
		strings.Contains(up, "RANDBETWEEN(") ||
		strings.Contains(up, "OFFSET(") ||
		strings.Contains(up, "INDIRECT(")
}

func hasVolatileCall(expr ast.Expr, reg *funcs.Registry) bool {
	if expr == nil || reg == nil {
		return false
	}
	switch n := expr.(type) {
	case *ast.CallExpr:
		if reg.IsVolatile(n.Name) {
			return true
		}
		for _, a := range n.Args {
			if hasVolatileCall(a, reg) {
				return true
			}
		}
	case *ast.ParenExpr:
		return hasVolatileCall(n.Inner, reg)
	case *ast.UnaryExpr:
		return hasVolatileCall(n.Operand, reg)
	case *ast.BinaryExpr:
		return hasVolatileCall(n.Left, reg) || hasVolatileCall(n.Right, reg)
	case *ast.InvokeExpr:
		if hasVolatileCall(n.Callee, reg) {
			return true
		}
		for _, a := range n.Args {
			if hasVolatileCall(a, reg) {
				return true
			}
		}
	case *ast.UnionExpr:
		for _, p := range n.Parts {
			if hasVolatileCall(p, reg) {
				return true
			}
		}
	case *ast.ArrayLitExpr:
		for _, row := range n.Rows {
			for _, el := range row {
				if hasVolatileCall(el, reg) {
					return true
				}
			}
		}
	}
	return false
}

func (e *Engine) ensureBuilt(wb *workbook.Workbook) {
	if !e.deferredBuild {
		return
	}
	target := wb
	if target == nil {
		target = e.deferredWB
	}
	e.deferredBuild = false
	e.deferredWB = nil
	if target != nil {
		e.buildGraph(target, false)
	}
}

func (e *Engine) buildGraph(wb *workbook.Workbook, clearSpills bool) map[CellKey]struct{} {
	clear(e.formulas)
	clear(e.directRev)
	clear(e.rangeBuckets)
	clear(e.volatiles)
	clear(e.blockedSpills)

	type buildItem struct {
		key CellKey
		raw string
	}
	var items []buildItem
	for _, sh := range wb.Sheets {
		if clearSpills {
			for anchor := range sh.Spills {
				clearSpillCells(sh, anchor)
			}
		}
		sh.Grid.ForEach(func(ref coord.CellRef, rec storage.CellRecord) bool {
			if rec.FormulaID != 0 {
				items = append(items, buildItem{
					key: CellKey{SheetID: sh.ID, Ref: ref},
					raw: sh.FormulaByID(rec.FormulaID),
				})
			}
			return true
		})
	}

	allFormulas := make(map[CellKey]struct{}, len(items))
	if len(items) == 0 {
		return allFormulas
	}

	pfs := make([]*parsedFormula, len(items))
	parseOne := func(idx int) {
		it := items[idx]
		expr, err := parser.Parse(it.raw)
		pf := &parsedFormula{
			raw:      it.raw,
			expr:     expr,
			parseErr: err != nil,
		}
		if err == nil {
			e.extractDeps(wb, it.key, expr, pf)
		}
		pfs[idx] = pf
	}

	if len(items) >= 1024 {
		workers := runtime.GOMAXPROCS(0)
		var wg sync.WaitGroup
		chunk := (len(items) + workers - 1) / workers
		for w := 0; w < workers; w++ {
			lo := w * chunk
			if lo >= len(items) {
				break
			}
			hi := min(lo+chunk, len(items))
			wg.Add(1)
			go func(start, end int) {
				defer wg.Done()
				for i := start; i < end; i++ {
					parseOne(i)
				}
			}(lo, hi)
		}
		wg.Wait()
	} else {
		for i := range items {
			parseOne(i)
		}
	}

	for i, it := range items {
		pf := pfs[i]
		e.formulas[it.key] = pf
		e.addEdges(it.key, pf)
		allFormulas[it.key] = struct{}{}
	}
	return allFormulas
}

// RecalcAll rebuilds the entire dependency graph from wb and recalculates every formula in topological order.
func (e *Engine) RecalcAll(wb *workbook.Workbook) {
	e.deferredBuild = false
	e.deferredWB = nil
	allFormulas := e.buildGraph(wb, true)
	e.recalcDirty(wb, allFormulas, "")
}

// ShiftFormula parses raw, shifts all relative references by (dRow, dCol), and returns the updated formula string.
func ShiftFormula(raw string, dRow, dCol int32) string {
	if !strings.HasPrefix(raw, "=") || (dRow == 0 && dCol == 0) {
		return raw
	}
	expr, err := parser.Parse(raw)
	if err != nil {
		return raw
	}
	return "=" + ast.ShiftRefs(expr, dRow, dCol).Format()
}

func (e *Engine) syncCellFormula(wb *workbook.Workbook, key CellKey) {
	e.removeEdges(key)

	sh, err := wb.SheetByID(key.SheetID)
	if err != nil {
		return
	}
	rec := sh.Grid.GetRecord(key.Ref)
	if rec.FormulaID == 0 {
		return
	}
	raw := sh.FormulaByID(rec.FormulaID)
	expr, err := parser.Parse(raw)
	pf := &parsedFormula{
		raw:      raw,
		expr:     expr,
		parseErr: err != nil,
	}
	if err == nil {
		e.extractDeps(wb, key, expr, pf)
	}
	e.formulas[key] = pf
	e.addEdges(key, pf)
}

func (e *Engine) removeEdges(key CellKey) {
	old, ok := e.formulas[key]
	if !ok {
		return
	}
	for _, dep := range old.directDeps {
		if set, exists := e.directRev[dep]; exists {
			delete(set, key)
			if len(set) == 0 {
				delete(e.directRev, dep)
			}
		}
	}
	for _, sub := range old.rangeDeps {
		forEachChunkInRange(sub.TargetSheetID, sub.Range, func(bk chunkBucketKey) {
			list := e.rangeBuckets[bk]
			kept := list[:0]
			for _, item := range list {
				if item.Dependent != key {
					kept = append(kept, item)
				}
			}
			if len(kept) == 0 {
				delete(e.rangeBuckets, bk)
			} else {
				e.rangeBuckets[bk] = kept
			}
		})
	}
	delete(e.volatiles, key)
	delete(e.blockedSpills, key)
	delete(e.formulas, key)
}

func (e *Engine) addEdges(key CellKey, pf *parsedFormula) {
	for _, dep := range pf.directDeps {
		set, ok := e.directRev[dep]
		if !ok {
			set = make(map[CellKey]struct{})
			e.directRev[dep] = set
		}
		set[key] = struct{}{}
	}
	for _, sub := range pf.rangeDeps {
		forEachChunkInRange(sub.TargetSheetID, sub.Range, func(bk chunkBucketKey) {
			e.rangeBuckets[bk] = append(e.rangeBuckets[bk], sub)
		})
	}
	if pf.volatile {
		e.volatiles[key] = struct{}{}
	}
}

func (e *Engine) extractDeps(wb *workbook.Workbook, owner CellKey, expr ast.Expr, pf *parsedFormula) {
	if expr == nil {
		return
	}
	switch n := expr.(type) {
	case *ast.CellRefExpr:
		targetSheetID := owner.SheetID
		if n.Ref.Sheet != "" {
			if sh, err := wb.SheetByName(n.Ref.Sheet); err == nil {
				targetSheetID = sh.ID
			} else {
				return
			}
		}
		pf.directDeps = append(pf.directDeps, CellKey{SheetID: targetSheetID, Ref: n.Ref.Ref})
	case *ast.SpillRefExpr:
		targetSheetID := owner.SheetID
		if n.Ref.Sheet != "" {
			if sh, err := wb.SheetByName(n.Ref.Sheet); err == nil {
				targetSheetID = sh.ID
			} else {
				return
			}
		}
		pf.directDeps = append(pf.directDeps, CellKey{SheetID: targetSheetID, Ref: n.Ref.Ref})
	case *ast.NameRefExpr:
		if refersTo, ok := wb.ResolveName(n.Name); ok {
			if parsed, err := parser.Parse(refersTo); err == nil {
				e.extractDeps(wb, owner, parsed, pf)
			}
		}
	case *ast.RangeExpr:
		targetSheetID := owner.SheetID
		if n.Sheet != "" {
			if sh, err := wb.SheetByName(n.Sheet); err == nil {
				targetSheetID = sh.ID
			} else {
				return
			}
		}
		rg := coord.RangeRef{Start: n.Start.Ref, End: n.End.Ref}.Normalize()
		pf.rangeDeps = append(pf.rangeDeps, rangeSub{
			TargetSheetID: targetSheetID,
			Range:         rg,
			Dependent:     owner,
		})
	case *ast.ArrayLitExpr:
		for _, row := range n.Rows {
			for _, el := range row {
				e.extractDeps(wb, owner, el, pf)
			}
		}
	case *ast.Ref3DExpr:
		s1, s2 := -1, -1
		for i, sh := range wb.Sheets {
			if strings.EqualFold(sh.Name, n.StartSheet) {
				s1 = i
			}
			if strings.EqualFold(sh.Name, n.EndSheet) {
				s2 = i
			}
		}
		if s1 >= 0 && s2 >= 0 {
			if s1 > s2 {
				s1, s2 = s2, s1
			}
			for i := s1; i <= s2; i++ {
				pf.rangeDeps = append(pf.rangeDeps, rangeSub{
					TargetSheetID: wb.Sheets[i].ID,
					Range:         n.Range.Normalize(),
					Dependent:     owner,
				})
			}
		}
	case *ast.StructuredRefExpr:
		e.extractStructuredDep(wb, owner, n, pf)
	case *ast.UnaryExpr:
		e.extractDeps(wb, owner, n.Operand, pf)
	case *ast.BinaryExpr:
		e.extractDeps(wb, owner, n.Left, pf)
		e.extractDeps(wb, owner, n.Right, pf)
	case *ast.ParenExpr:
		e.extractDeps(wb, owner, n.Inner, pf)
	case *ast.CallExpr:
		if e.evaluator.Registry.IsVolatile(n.Name) {
			pf.volatile = true
		}
		for _, a := range n.Args {
			e.extractDeps(wb, owner, a, pf)
		}
	case *ast.InvokeExpr:
		e.extractDeps(wb, owner, n.Callee, pf)
		for _, a := range n.Args {
			e.extractDeps(wb, owner, a, pf)
		}
	case *ast.UnionExpr:
		for _, p := range n.Parts {
			e.extractDeps(wb, owner, p, pf)
		}
	}
}

func (e *Engine) collectDirty(root CellKey) map[CellKey]struct{} {
	dirty := make(map[CellKey]struct{})
	queue := make([]CellKey, 0, 16)

	enqueue := func(k CellKey) {
		if _, seen := dirty[k]; seen {
			return
		}
		dirty[k] = struct{}{}
		queue = append(queue, k)
	}

	if _, isFormula := e.formulas[root]; isFormula {
		enqueue(root)
	}
	for _, dep := range e.dependentsOf(root) {
		enqueue(dep)
	}
	for vk := range e.volatiles {
		enqueue(vk)
	}
	// Re-evaluate any previously blocked #SPILL! formulas on the same sheet so clearing
	// an obstructing cell automatically recovers the spill without manual F9.
	for bk := range e.blockedSpills {
		if bk.SheetID == root.SheetID {
			enqueue(bk)
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range e.dependentsOf(cur) {
			enqueue(next)
		}
	}
	return dirty
}

func (e *Engine) dependentsOf(src CellKey) []CellKey {
	var out []CellKey
	if set, ok := e.directRev[src]; ok {
		for dep := range set {
			out = append(out, dep)
		}
	}
	bk := chunkBucketKey{
		SheetID: src.SheetID,
		CR:      src.Ref.Row >> 6,
		CC:      src.Ref.Col >> 6,
	}
	if subs, ok := e.rangeBuckets[bk]; ok {
		for _, sub := range subs {
			if sub.Range.Contains(src.Ref) {
				out = append(out, sub.Dependent)
			}
		}
	}
	return out
}

// recalcDirty groups acyclic nodes into topological levels (Kahn's algorithm) so independent
// nodes on large levels can evaluate in parallel, applies dynamic array spills, and marks cycles #CYCLE!.
func (e *Engine) recalcDirty(wb *workbook.Workbook, dirty map[CellKey]struct{}, filterSheetID string) []coord.CellRef {
	return e.recalcDirtyDepth(wb, dirty, filterSheetID, 0)
}

func (e *Engine) recalcDirtyDepth(wb *workbook.Workbook, dirty map[CellKey]struct{}, filterSheetID string, depth int) []coord.CellRef {
	if len(dirty) == 0 {
		return nil
	}
	if depth == 0 {
		endPy := funcs.BeginPythonBatch()
		defer endPy()
	}

	inDegree := make(map[CellKey]int, len(dirty))
	adj := make(map[CellKey][]CellKey, len(dirty))
	for node := range dirty {
		inDegree[node] = 0
	}
	for node := range dirty {
		for _, dep := range e.dependentsOf(node) {
			if _, ok := dirty[dep]; ok {
				adj[node] = append(adj[node], dep)
				inDegree[dep]++
			}
		}
	}

	currentLevel := make([]CellKey, 0, len(dirty))
	for node, deg := range inDegree {
		if deg == 0 {
			currentLevel = append(currentLevel, node)
		}
	}

	var affected []coord.CellRef
	var spillTouched []CellKey
	processed := 0

	applyScalar := func(k CellKey, v value.Value) {
		sh, err := wb.SheetByID(k.SheetID)
		if err != nil {
			return
		}
		for _, cr := range clearSpillCells(sh, k.Ref) {
			spillTouched = append(spillTouched, CellKey{SheetID: k.SheetID, Ref: cr})
		}
		delete(e.blockedSpills, k)
		sh.Grid.SetValue(k.Ref, v)
		sh.Touch()
		if filterSheetID == "" || k.SheetID == filterSheetID {
			affected = append(affected, k.Ref)
		}
	}

	applyResult := func(k CellKey, res eval.Result) {
		sh, err := wb.SheetByID(k.SheetID)
		if err != nil {
			return
		}
		changed, touched := e.applyCellResult(sh, k.Ref, res, true)
		for _, cr := range touched {
			spillTouched = append(spillTouched, CellKey{SheetID: k.SheetID, Ref: cr})
		}
		if filterSheetID == "" || k.SheetID == filterSheetID {
			affected = append(affected, changed...)
		}
	}

	for len(currentLevel) > 0 {
		processed += len(currentLevel)

		if len(currentLevel) >= parallelLevelThreshold {
			results := make([]eval.Result, len(currentLevel))
			workers := runtime.GOMAXPROCS(0)
			var wg sync.WaitGroup
			chunk := (len(currentLevel) + workers - 1) / workers
			for w := 0; w < workers; w++ {
				lo := w * chunk
				if lo >= len(currentLevel) {
					break
				}
				hi := min(lo+chunk, len(currentLevel))
				wg.Add(1)
				go func(start, end int) {
					defer wg.Done()
					for idx := start; idx < end; idx++ {
						k := currentLevel[idx]
						pf, ok := e.formulas[k]
						if !ok {
							continue
						}
						if pf.parseErr {
							results[idx] = eval.Result{Scalar: value.Error(value.ErrValue)}
						} else {
							results[idx] = e.evaluator.EvalResult(wb, k.SheetID, k.Ref, pf.expr)
						}
					}
				}(lo, hi)
			}
			wg.Wait()
			for idx, k := range currentLevel {
				if _, ok := e.formulas[k]; ok {
					applyResult(k, results[idx])
				}
			}
		} else {
			for _, k := range currentLevel {
				pf, ok := e.formulas[k]
				if !ok {
					continue
				}
				if pf.parseErr {
					applyScalar(k, value.Error(value.ErrValue))
					continue
				}
				applyResult(k, e.evaluator.EvalResult(wb, k.SheetID, k.Ref, pf.expr))
			}
		}

		nextLevel := make([]CellKey, 0, len(currentLevel))
		for _, cur := range currentLevel {
			for _, nxt := range adj[cur] {
				inDegree[nxt]--
				if inDegree[nxt] == 0 {
					nextLevel = append(nextLevel, nxt)
				}
			}
		}
		currentLevel = nextLevel
	}

	if processed < len(dirty) {
		cycleNodes := make([]CellKey, 0, len(dirty)-processed)
		for k, deg := range inDegree {
			if deg > 0 {
				cycleNodes = append(cycleNodes, k)
			}
		}
		if !e.Iterative {
			for _, k := range cycleNodes {
				applyScalar(k, value.Error(value.ErrCycle))
			}
		} else {
			slices.SortFunc(cycleNodes, func(a, b CellKey) int {
				if c := cmp.Compare(a.SheetID, b.SheetID); c != 0 {
					return c
				}
				if c := cmp.Compare(a.Ref.Row, b.Ref.Row); c != 0 {
					return c
				}
				return cmp.Compare(a.Ref.Col, b.Ref.Col)
			})
			maxIter := e.MaxIter
			if maxIter <= 0 {
				maxIter = 100
			}
			maxChange := e.MaxChange
			if maxChange <= 0 {
				maxChange = 1e-5
			}
			// Clear any previous #CYCLE! error on cyclic cells so initial values start at 0/Empty.
			for _, k := range cycleNodes {
				if sh, err := wb.SheetByID(k.SheetID); err == nil {
					if v := sh.ValueAt(k.Ref); v.Kind == value.KindError && v.Err == value.ErrCycle {
						sh.Grid.SetValue(k.Ref, value.Number(0))
					}
				}
			}
			for iter := 0; iter < maxIter; iter++ {
				maxDelta := 0.0
				changedNonNum := false
				for _, k := range cycleNodes {
					pf, ok := e.formulas[k]
					if !ok {
						continue
					}
					sh, err := wb.SheetByID(k.SheetID)
					if err != nil {
						continue
					}
					prev := sh.ValueAt(k.Ref)
					if pf.parseErr {
						applyScalar(k, value.Error(value.ErrValue))
						continue
					}
					res := e.evaluator.EvalResult(wb, k.SheetID, k.Ref, pf.expr)
					applyResult(k, res)
					next := sh.ValueAt(k.Ref)
					if prev.Kind == value.KindNumber && next.Kind == value.KindNumber {
						if d := math.Abs(next.Num - prev.Num); d > maxDelta {
							maxDelta = d
						}
					} else if prev != next {
						changedNonNum = true
					}
				}
				if !changedNonNum && maxDelta <= maxChange {
					break
				}
			}
		}
	}

	// Propagate changes from cells written/cleared by dynamic array spills to their dependents!
	if len(spillTouched) > 0 && depth < 8 {
		nextDirty := make(map[CellKey]struct{})
		for _, tk := range spillTouched {
			for _, dep := range e.dependentsOf(tk) {
				if _, already := dirty[dep]; already {
					// Still re-evaluate if dep depends on a cell that was just spilled!
					nextDirty[dep] = struct{}{}
					continue
				}
				nextDirty[dep] = struct{}{}
			}
		}
		if len(nextDirty) > 0 {
			// Expand transitive dependents of nextDirty.
			queue := make([]CellKey, 0, len(nextDirty))
			for k := range nextDirty {
				queue = append(queue, k)
			}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, nxt := range e.dependentsOf(cur) {
					if _, seen := nextDirty[nxt]; !seen {
						nextDirty[nxt] = struct{}{}
						queue = append(queue, nxt)
					}
				}
			}
			affected = append(affected, e.recalcDirtyDepth(wb, nextDirty, filterSheetID, depth+1)...)
		}
	}

	return affected
}

func (e *Engine) applyCellResult(sh *workbook.Sheet, ref coord.CellRef, res eval.Result, trackSpill bool) (changed []coord.CellRef, spillTouched []coord.CellRef) {
	spillTouched = clearSpillCells(sh, ref)
	k := CellKey{SheetID: sh.ID, Ref: ref}

	if !res.IsArray {
		if trackSpill {
			delete(e.blockedSpills, k)
		}
		delete(sh.DynamicArrays, ref)
		sh.Grid.SetValue(ref, res.AsScalar())
		sh.Touch()
		return []coord.CellRef{ref}, spillTouched
	}

	sh.DynamicArrays[ref] = true
	if res.Array.Rows <= 1 && res.Array.Cols <= 1 {
		if trackSpill {
			delete(e.blockedSpills, k)
		}
		sh.Grid.SetValue(ref, res.AsScalar())
		sh.Touch()
		return []coord.CellRef{ref}, spillTouched
	}

	// Verify target spill range is in bounds and unblocked by non-empty cells.
	mat := res.Array
	endRef := coord.CellRef{
		Row: ref.Row + int32(mat.Rows) - 1,
		Col: ref.Col + int32(mat.Cols) - 1,
	}
	if !endRef.Valid() {
		if trackSpill {
			e.blockedSpills[k] = struct{}{}
		}
		sh.Grid.SetValue(ref, value.Error(value.ErrSpill))
		sh.Touch()
		return nil, spillTouched
	}
	for r := 0; r < mat.Rows; r++ {
		for c := 0; c < mat.Cols; c++ {
			if r == 0 && c == 0 {
				continue
			}
			target := coord.CellRef{Row: ref.Row + int32(r), Col: ref.Col + int32(c)}
			rec := sh.Grid.GetRecord(target)
			if rec.FormulaID != 0 || rec.Kind != value.KindEmpty {
				if trackSpill {
					e.blockedSpills[k] = struct{}{}
				}
				sh.Grid.SetValue(ref, value.Error(value.ErrSpill))
				sh.Touch()
				return []coord.CellRef{ref}, spillTouched
			}
		}
	}

	// Commit spilled matrix and record all secondary spill cells for downstream propagation.
	if trackSpill {
		delete(e.blockedSpills, k)
	}
	changed = make([]coord.CellRef, 0, mat.Rows*mat.Cols)
	for r := 0; r < mat.Rows; r++ {
		for c := 0; c < mat.Cols; c++ {
			target := coord.CellRef{Row: ref.Row + int32(r), Col: ref.Col + int32(c)}
			if r == 0 && c == 0 {
				sh.Grid.SetValue(target, mat.At(r, c))
			} else {
				sh.Grid.SetSpilledValue(target, mat.At(r, c))
				spillTouched = append(spillTouched, target)
			}
			changed = append(changed, target)
		}
	}
	sh.Spills[ref] = coord.RangeRef{Start: ref, End: endRef}
	sh.Touch()
	return changed, spillTouched
}

func clearSpillCells(sh *workbook.Sheet, anchor coord.CellRef) []coord.CellRef {
	rg, ok := sh.Spills[anchor]
	if !ok {
		return nil
	}
	var cleared []coord.CellRef
	n := rg.Normalize()
	for r := n.Start.Row; r <= n.End.Row; r++ {
		for c := n.Start.Col; c <= n.End.Col; c++ {
			ref := coord.CellRef{Row: r, Col: c}
			if ref == anchor {
				continue
			}
			rec := sh.Grid.GetRecord(ref)
			if rec.FormulaID == 0 && rec.Spilled {
				sh.Grid.SetValue(ref, value.Empty())
				cleared = append(cleared, ref)
			}
		}
	}
	delete(sh.Spills, anchor)
	return cleared
}

func forEachChunkInRange(sheetID string, rg coord.RangeRef, fn func(chunkBucketKey)) {
	n := rg.Normalize()
	cr1, cr2 := n.Start.Row>>6, n.End.Row>>6
	cc1, cc2 := n.Start.Col>>6, n.End.Col>>6
	for cr := cr1; cr <= cr2; cr++ {
		for cc := cc1; cc <= cc2; cc++ {
			fn(chunkBucketKey{SheetID: sheetID, CR: cr, CC: cc})
		}
	}
}

func (e *Engine) extractStructuredDep(wb *workbook.Workbook, owner CellKey, ref *ast.StructuredRefExpr, pf *parsedFormula) {
	var targetSheet *workbook.Sheet
	var tbl workbook.TableSpec
	found := false
	if ref.TableName != "" {
		for _, sh := range wb.Sheets {
			for _, t := range sh.Tables {
				if strings.EqualFold(t.Name, ref.TableName) {
					targetSheet, tbl, found = sh, t, true
					break
				}
			}
			if found {
				break
			}
		}
	} else if sh, err := wb.SheetByID(owner.SheetID); err == nil {
		for _, t := range sh.Tables {
			if t.Range.Normalize().Contains(owner.Ref) {
				targetSheet, tbl, found = sh, t, true
				break
			}
		}
	}
	if !found {
		return
	}
	rg := tbl.Range.Normalize()
	c1, c2 := rg.Start.Col, rg.End.Col
	if ref.Column != "" {
		want := strings.TrimSpace(ref.Column)
		matched := false
		for c := rg.Start.Col; c <= rg.End.Col; c++ {
			got := strings.TrimSpace(targetSheet.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: c}).DisplayString())
			if strings.EqualFold(got, want) {
				c1, c2 = c, c
				matched = true
				break
			}
		}
		if !matched {
			return
		}
	}
	if ref.ThisRow {
		if owner.Ref.Row < rg.Start.Row || owner.Ref.Row > rg.End.Row {
			return
		}
		if c1 == c2 {
			pf.directDeps = append(pf.directDeps, CellKey{
				SheetID: targetSheet.ID,
				Ref:     coord.CellRef{Row: owner.Ref.Row, Col: c1},
			})
			return
		}
		pf.rangeDeps = append(pf.rangeDeps, rangeSub{
			TargetSheetID: targetSheet.ID,
			Range: coord.RangeRef{
				Start: coord.CellRef{Row: owner.Ref.Row, Col: c1},
				End:   coord.CellRef{Row: owner.Ref.Row, Col: c2},
			},
			Dependent: owner,
		})
		return
	}

	r1 := rg.Start.Row
	if tbl.HasHeaderRow {
		r1 = rg.Start.Row + 1
	}
	r2 := rg.End.Row
	if tbl.HasTotalRow {
		r2 = rg.End.Row - 1
	}
	switch strings.ToUpper(ref.Section) {
	case "#HEADERS":
		r1, r2 = rg.Start.Row, rg.Start.Row
	case "#TOTALS":
		r1, r2 = rg.End.Row, rg.End.Row
	case "#ALL":
		r1, r2 = rg.Start.Row, rg.End.Row
	}
	if r1 <= r2 {
		pf.rangeDeps = append(pf.rangeDeps, rangeSub{
			TargetSheetID: targetSheet.ID,
			Range: coord.RangeRef{
				Start: coord.CellRef{Row: r1, Col: c1},
				End:   coord.CellRef{Row: r2, Col: c2},
			},
			Dependent: owner,
		})
	}
}
