package ast

import (
	"math"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

// NameRefExpr references a workbook-defined named range or constant (e.g. TaxRate, Sales2026).
type NameRefExpr struct {
	Name string
}

func (*NameRefExpr) exprNode() {}

// Format renders the defined name identifier.
func (n *NameRefExpr) Format() string {
	return n.Name
}

// SpillRefExpr references the dynamic spill range anchored at Ref (e.g. D2#).
type SpillRefExpr struct {
	Ref coord.AbsCellRef
}

func (*SpillRefExpr) exprNode() {}

// Format renders the spill reference in A1# syntax.
func (s *SpillRefExpr) Format() string {
	return s.Ref.String() + "#"
}

// StructuralAxis indicates whether a structural edit affects rows or columns.
type StructuralAxis uint8

// Structural edit axes.
const (
	AxisRow StructuralAxis = iota
	AxisCol
)

// ShiftBand limits a structural shift to cells whose coordinate on the perpendicular axis
// lies in [Lo, Hi] (columns for a row shift, rows for a column shift). FullBand covers the whole sheet.
type ShiftBand struct {
	Lo, Hi int32
}

// FullBand is the band used by whole-row / whole-column inserts and deletes.
var FullBand = ShiftBand{Lo: 0, Hi: math.MaxInt32}

func (b ShiftBand) containsCell(ref coord.CellRef, axis StructuralAxis) bool {
	p := ref.Col
	if axis == AxisCol {
		p = ref.Row
	}
	return p >= b.Lo && p <= b.Hi
}

func (b ShiftBand) containsSpan(start, end coord.CellRef, axis StructuralAxis) bool {
	return b.containsCell(start, axis) && b.containsCell(end, axis)
}

// RewriteForStructuralEdit rewrites references targeting targetSheetName when count rows/cols
// are inserted (delta > 0) or deleted (delta < 0) at index atIndex.
// References inside deleted rows/cols become #REF!.
func RewriteForStructuralEdit(expr Expr, formulaSheetName, targetSheetName string, axis StructuralAxis, atIndex, delta int32) (Expr, bool) {
	return RewriteForBandShift(expr, formulaSheetName, targetSheetName, axis, atIndex, delta, FullBand)
}

// RewriteForBandShift is RewriteForStructuralEdit limited to band ("Insert/Delete cells" with shift):
// a cell reference moves only when it lies inside the band; a range moves only when it lies
// entirely inside the band on the perpendicular axis.
func RewriteForBandShift(expr Expr, formulaSheetName, targetSheetName string, axis StructuralAxis, atIndex, delta int32, band ShiftBand) (Expr, bool) {
	if expr == nil || delta == 0 {
		return expr, false
	}
	matchesSheet := func(refSheet string) bool {
		if refSheet == "" {
			return formulaSheetName == targetSheetName
		}
		return refSheet == targetSheetName
	}

	switch e := expr.(type) {
	case *CellRefExpr:
		if !matchesSheet(e.Ref.Sheet) || !band.containsCell(e.Ref.Ref, axis) {
			return e, false
		}
		nextRef, deleted, changed := adjustCellRef(e.Ref, axis, atIndex, delta)
		if deleted {
			return &ErrorLit{Code: value.ErrRef}, true
		}
		if !changed {
			return e, false
		}
		return &CellRefExpr{Ref: nextRef}, true

	case *SpillRefExpr:
		if !matchesSheet(e.Ref.Sheet) || !band.containsCell(e.Ref.Ref, axis) {
			return e, false
		}
		nextRef, deleted, changed := adjustCellRef(e.Ref, axis, atIndex, delta)
		if deleted {
			return &ErrorLit{Code: value.ErrRef}, true
		}
		if !changed {
			return e, false
		}
		return &SpillRefExpr{Ref: nextRef}, true

	case *RangeExpr:
		if !matchesSheet(e.Sheet) || !band.containsSpan(e.Start.Ref, e.End.Ref, axis) {
			return e, false
		}
		ns, ne, deleted, changed := adjustRange(e.Start, e.End, axis, atIndex, delta)
		if deleted {
			return &ErrorLit{Code: value.ErrRef}, true
		}
		if !changed {
			return e, false
		}
		return &RangeExpr{Sheet: e.Sheet, Start: ns, End: ne, TrimMode: e.TrimMode}, true

	case *UnaryExpr:
		op, ch := RewriteForBandShift(e.Operand, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
		if !ch {
			return e, false
		}
		return &UnaryExpr{Op: e.Op, Postfix: e.Postfix, Operand: op}, true

	case *BinaryExpr:
		l, chL := RewriteForBandShift(e.Left, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
		r, chR := RewriteForBandShift(e.Right, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
		if !chL && !chR {
			return e, false
		}
		return &BinaryExpr{Op: e.Op, Left: l, Right: r}, true

	case *ParenExpr:
		in, ch := RewriteForBandShift(e.Inner, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
		if !ch {
			return e, false
		}
		return &ParenExpr{Inner: in}, true

	case *CallExpr:
		anyChanged := false
		nextArgs := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			na, ch := RewriteForBandShift(a, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
			nextArgs[i] = na
			if ch {
				anyChanged = true
			}
		}
		if !anyChanged {
			return e, false
		}
		return &CallExpr{Name: e.Name, Args: nextArgs}, true

	case *InvokeExpr:
		callee, chC := RewriteForBandShift(e.Callee, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
		anyChanged := chC
		nextArgs := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			na, ch := RewriteForBandShift(a, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
			nextArgs[i] = na
			if ch {
				anyChanged = true
			}
		}
		if !anyChanged {
			return e, false
		}
		return &InvokeExpr{Callee: callee, Args: nextArgs}, true

	case *UnionExpr:
		anyChanged := false
		nextParts := make([]Expr, len(e.Parts))
		for i, p := range e.Parts {
			np, ch := RewriteForBandShift(p, formulaSheetName, targetSheetName, axis, atIndex, delta, band)
			nextParts[i] = np
			if ch {
				anyChanged = true
			}
		}
		if !anyChanged {
			return e, false
		}
		return &UnionExpr{Parts: nextParts}, true

	default:
		return e, false
	}
}

func adjustCellRef(a coord.AbsCellRef, axis StructuralAxis, atIndex, delta int32) (coord.AbsCellRef, bool, bool) {
	out := a
	if axis == AxisRow {
		if delta < 0 && a.Ref.Row >= atIndex && a.Ref.Row < atIndex-delta {
			return out, true, true
		}
		if a.Ref.Row >= atIndex {
			out.Ref.Row += delta
			if !out.Ref.Valid() {
				return out, true, true
			}
			return out, false, true
		}
		return out, false, false
	}

	if delta < 0 && a.Ref.Col >= atIndex && a.Ref.Col < atIndex-delta {
		return out, true, true
	}
	if a.Ref.Col >= atIndex {
		out.Ref.Col += delta
		if !out.Ref.Valid() {
			return out, true, true
		}
		return out, false, true
	}
	return out, false, false
}

func adjustRange(start, end coord.AbsCellRef, axis StructuralAxis, atIndex, delta int32) (coord.AbsCellRef, coord.AbsCellRef, bool, bool) {
	ns, ne := start, end
	adjustAxis := func(sVal, eVal int32) (int32, int32, bool, bool) {
		lo, hi := sVal, eVal
		swapped := false
		if lo > hi {
			lo, hi = hi, lo
			swapped = true
		}
		if delta > 0 {
			newLo, newHi := lo, hi
			if lo >= atIndex {
				newLo += delta
			}
			if hi >= atIndex {
				newHi += delta
			}
			if newLo == lo && newHi == hi {
				return sVal, eVal, false, false
			}
			if swapped {
				return newHi, newLo, false, true
			}
			return newLo, newHi, false, true
		}

		// Deletion of [atIndex, delEnd]
		delEnd := atIndex - delta - 1
		if lo >= atIndex && hi <= delEnd {
			return 0, 0, true, true // Entire range deleted -> #REF!
		}
		newLo := lo
		if lo > delEnd {
			newLo += delta
		} else if lo >= atIndex {
			newLo = atIndex
		}
		newHi := hi
		if hi > delEnd {
			newHi += delta
		} else if hi >= atIndex {
			newHi = atIndex - 1
		}
		if newLo > newHi {
			return 0, 0, true, true
		}
		if newLo == lo && newHi == hi {
			return sVal, eVal, false, false
		}
		if swapped {
			return newHi, newLo, false, true
		}
		return newLo, newHi, false, true
	}

	if axis == AxisRow {
		r1, r2, del, ch := adjustAxis(start.Ref.Row, end.Ref.Row)
		if del {
			return ns, ne, true, true
		}
		ns.Ref.Row = r1
		ne.Ref.Row = r2
		if !ns.Ref.Valid() || !ne.Ref.Valid() {
			return ns, ne, true, true
		}
		return ns, ne, false, ch
	}

	c1, c2, del, ch := adjustAxis(start.Ref.Col, end.Ref.Col)
	if del {
		return ns, ne, true, true
	}
	ns.Ref.Col = c1
	ne.Ref.Col = c2
	if !ns.Ref.Valid() || !ne.Ref.Valid() {
		return ns, ne, true, true
	}
	return ns, ne, false, ch
}

// RewriteForSheetRename updates explicit sheet qualifiers referencing oldName to newName across formulas.
func RewriteForSheetRename(expr Expr, oldName, newName string) (Expr, bool) {
	if expr == nil || oldName == "" || newName == "" || strings.EqualFold(oldName, newName) {
		return expr, false
	}
	switch e := expr.(type) {
	case *CellRefExpr:
		if strings.EqualFold(e.Ref.Sheet, oldName) {
			next := e.Ref
			next.Sheet = newName
			return &CellRefExpr{Ref: next}, true
		}
		return e, false
	case *SpillRefExpr:
		if strings.EqualFold(e.Ref.Sheet, oldName) {
			next := e.Ref
			next.Sheet = newName
			return &SpillRefExpr{Ref: next}, true
		}
		return e, false
	case *RangeExpr:
		if strings.EqualFold(e.Sheet, oldName) {
			return &RangeExpr{Sheet: newName, Start: e.Start, End: e.End, TrimMode: e.TrimMode}, true
		}
		return e, false
	case *Ref3DExpr:
		changed := false
		s1, s2 := e.StartSheet, e.EndSheet
		if strings.EqualFold(s1, oldName) {
			s1 = newName
			changed = true
		}
		if strings.EqualFold(s2, oldName) {
			s2 = newName
			changed = true
		}
		if !changed {
			return e, false
		}
		return &Ref3DExpr{StartSheet: s1, EndSheet: s2, Range: e.Range}, true
	case *UnaryExpr:
		op, ch := RewriteForSheetRename(e.Operand, oldName, newName)
		if !ch {
			return e, false
		}
		return &UnaryExpr{Op: e.Op, Postfix: e.Postfix, Operand: op}, true
	case *BinaryExpr:
		l, chL := RewriteForSheetRename(e.Left, oldName, newName)
		r, chR := RewriteForSheetRename(e.Right, oldName, newName)
		if !chL && !chR {
			return e, false
		}
		return &BinaryExpr{Op: e.Op, Left: l, Right: r}, true
	case *ParenExpr:
		in, ch := RewriteForSheetRename(e.Inner, oldName, newName)
		if !ch {
			return e, false
		}
		return &ParenExpr{Inner: in}, true
	case *CallExpr:
		anyCh := false
		nextArgs := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			na, ch := RewriteForSheetRename(a, oldName, newName)
			nextArgs[i] = na
			if ch {
				anyCh = true
			}
		}
		if !anyCh {
			return e, false
		}
		return &CallExpr{Name: e.Name, Args: nextArgs}, true
	case *InvokeExpr:
		callee, chC := RewriteForSheetRename(e.Callee, oldName, newName)
		anyCh := chC
		nextArgs := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			na, ch := RewriteForSheetRename(a, oldName, newName)
			nextArgs[i] = na
			if ch {
				anyCh = true
			}
		}
		if !anyCh {
			return e, false
		}
		return &InvokeExpr{Callee: callee, Args: nextArgs}, true
	case *UnionExpr:
		anyCh := false
		nextParts := make([]Expr, len(e.Parts))
		for i, p := range e.Parts {
			np, ch := RewriteForSheetRename(p, oldName, newName)
			nextParts[i] = np
			if ch {
				anyCh = true
			}
		}
		if !anyCh {
			return e, false
		}
		return &UnionExpr{Parts: nextParts}, true
	case *ArrayLitExpr:
		anyCh := false
		rows := make([][]Expr, len(e.Rows))
		for r, row := range e.Rows {
			rows[r] = make([]Expr, len(row))
			for c, el := range row {
				ne, ch := RewriteForSheetRename(el, oldName, newName)
				rows[r][c] = ne
				if ch {
					anyCh = true
				}
			}
		}
		if !anyCh {
			return e, false
		}
		return &ArrayLitExpr{Rows: rows}, true
	default:
		return expr, false
	}
}

// RewriteFuncNames walks expr and transforms every CallExpr function name via mapFn.
func RewriteFuncNames(expr Expr, mapFn func(string) string) Expr {
	if expr == nil || mapFn == nil {
		return expr
	}
	switch e := expr.(type) {
	case *UnaryExpr:
		return &UnaryExpr{Op: e.Op, Postfix: e.Postfix, Operand: RewriteFuncNames(e.Operand, mapFn)}
	case *BinaryExpr:
		return &BinaryExpr{Op: e.Op, Left: RewriteFuncNames(e.Left, mapFn), Right: RewriteFuncNames(e.Right, mapFn)}
	case *ParenExpr:
		return &ParenExpr{Inner: RewriteFuncNames(e.Inner, mapFn)}
	case *CallExpr:
		args := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			args[i] = RewriteFuncNames(a, mapFn)
		}
		return &CallExpr{Name: mapFn(e.Name), Args: args}
	case *InvokeExpr:
		args := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			args[i] = RewriteFuncNames(a, mapFn)
		}
		return &InvokeExpr{Callee: RewriteFuncNames(e.Callee, mapFn), Args: args}
	case *UnionExpr:
		parts := make([]Expr, len(e.Parts))
		for i, p := range e.Parts {
			parts[i] = RewriteFuncNames(p, mapFn)
		}
		return &UnionExpr{Parts: parts}
	case *ArrayLitExpr:
		rows := make([][]Expr, len(e.Rows))
		for r, row := range e.Rows {
			rows[r] = make([]Expr, len(row))
			for c, el := range row {
				rows[r][c] = RewriteFuncNames(el, mapFn)
			}
		}
		return &ArrayLitExpr{Rows: rows}
	default:
		return expr
	}
}
