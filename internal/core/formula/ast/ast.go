// Package ast defines the Abstract Syntax Tree nodes for Excel formulas.
package ast

import (
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

// Expr is implemented by every formula AST node.
type Expr interface {
	exprNode()
	// Format renders the expression back to canonical Excel formula syntax.
	Format() string
}

// NumberLit represents a numeric literal.
type NumberLit struct {
	Val float64
}

func (*NumberLit) exprNode() {}

// Format renders the numeric literal as formula text.
func (n *NumberLit) Format() string {
	return strconv.FormatFloat(n.Val, 'g', 15, 64)
}

// StringLit represents a double-quoted string literal.
type StringLit struct {
	Val string
}

func (*StringLit) exprNode() {}

// Format renders the string literal with Excel double-quote escaping.
func (s *StringLit) Format() string {
	return `"` + strings.ReplaceAll(s.Val, `"`, `""`) + `"`
}

// BoolLit represents TRUE or FALSE.
type BoolLit struct {
	Val bool
}

func (*BoolLit) exprNode() {}

// Format renders the boolean literal as TRUE or FALSE.
func (b *BoolLit) Format() string {
	if b.Val {
		return "TRUE"
	}
	return "FALSE"
}

// ErrorLit represents an explicit error literal like #N/A or #REF!.
type ErrorLit struct {
	Code value.ErrorCode
}

func (*ErrorLit) exprNode() {}

// Format renders the canonical Excel error token.
func (e *ErrorLit) Format() string {
	return e.Code.String()
}

// CellRefExpr references a single cell (optionally on another sheet and/or anchored with $).
type CellRefExpr struct {
	Ref coord.AbsCellRef
}

func (*CellRefExpr) exprNode() {}

// Format renders the cell reference in A1 syntax.
func (c *CellRefExpr) Format() string {
	return c.Ref.String()
}

// RangeExpr references a rectangular range (e.g. A1:B10 or Sheet2!$A$1:C5).
// TrimMode encodes Excel 365 trim-range dot operators: 0=none, 1=leading (.:), 2=trailing (:.), 3=both (.:.).
type RangeExpr struct {
	Sheet    string
	Start    coord.AbsCellRef
	End      coord.AbsCellRef
	TrimMode uint8
}

func (*RangeExpr) exprNode() {}

// Format renders the range reference in A1 syntax.
func (r *RangeExpr) Format() string {
	start := r.Start
	end := r.End
	start.Sheet = ""
	end.Sheet = ""
	sep := ":"
	switch r.TrimMode {
	case 1:
		sep = ".:"
	case 2:
		sep = ":."
	case 3:
		sep = ".:."
	}
	var b strings.Builder
	if r.Sheet != "" {
		b.WriteString(coord.QuoteSheetName(r.Sheet))
		b.WriteByte('!')
	}
	// Preserve whole-column (A:A, $A:$C) and whole-row (1:1, $1:$5) syntax instead of expanding to A1:A1048576.
	if start.Ref.Row == 0 && end.Ref.Row == coord.MaxRows-1 {
		if start.AbsCol {
			b.WriteByte('$')
		}
		b.WriteString(coord.ColToName(start.Ref.Col))
		b.WriteString(sep)
		if end.AbsCol {
			b.WriteByte('$')
		}
		b.WriteString(coord.ColToName(end.Ref.Col))
		return b.String()
	}
	if start.Ref.Col == 0 && end.Ref.Col == coord.MaxCols-1 {
		if start.AbsRow {
			b.WriteByte('$')
		}
		b.WriteString(strconv.Itoa(int(start.Ref.Row) + 1))
		b.WriteString(sep)
		if end.AbsRow {
			b.WriteByte('$')
		}
		b.WriteString(strconv.Itoa(int(end.Ref.Row) + 1))
		return b.String()
	}
	b.WriteString(start.String())
	b.WriteString(sep)
	b.WriteString(end.String())
	return b.String()
}

// UnaryExpr represents prefix (+, -) or postfix (%) unary operators.
type UnaryExpr struct {
	Op      string
	Postfix bool
	Operand Expr
}

func (*UnaryExpr) exprNode() {}

// Format renders the unary operation.
func (u *UnaryExpr) Format() string {
	if u.Postfix {
		return u.Operand.Format() + u.Op
	}
	return u.Op + u.Operand.Format()
}

// BinaryExpr represents a binary operator expression.
type BinaryExpr struct {
	Op    string
	Left  Expr
	Right Expr
}

func (*BinaryExpr) exprNode() {}

// Format renders the binary operation.
func (b *BinaryExpr) Format() string {
	return b.Left.Format() + b.Op + b.Right.Format()
}

// ParenExpr preserves explicit grouping parentheses when formatting formulas back to text.
type ParenExpr struct {
	Inner Expr
}

func (*ParenExpr) exprNode() {}

// Format renders the parenthesized expression.
func (p *ParenExpr) Format() string {
	return "(" + p.Inner.Format() + ")"
}

// CallExpr represents a function invocation like SUM(A1:A10, 5).
type CallExpr struct {
	Name string
	Args []Expr
}

func (*CallExpr) exprNode() {}

// Format renders the function call, preserving lowercase OOXML prefixes (_xlfn./_xlws.).
func (c *CallExpr) Format() string {
	var b strings.Builder
	name := strings.ToUpper(c.Name)
	switch {
	case strings.HasPrefix(name, "_XLFN._XLWS."):
		name = "_xlfn._xlws." + name[len("_XLFN._XLWS."):]
	case strings.HasPrefix(name, "_XLFN."):
		name = "_xlfn." + name[len("_XLFN."):]
	case strings.HasPrefix(name, "_XLWS."):
		name = "_xlws." + name[len("_XLWS."):]
	}
	b.WriteString(name)
	b.WriteByte('(')
	for i, arg := range c.Args {
		if i > 0 {
			b.WriteByte(',')
		}
		if arg != nil {
			b.WriteString(arg.Format())
		}
	}
	b.WriteByte(')')
	return b.String()
}

// InvokeExpr represents calling a dynamic expression such as LAMBDA(a,a+1)(2).
type InvokeExpr struct {
	Callee Expr
	Args   []Expr
}

func (*InvokeExpr) exprNode() {}

// Format renders the dynamic closure invocation.
func (c *InvokeExpr) Format() string {
	var b strings.Builder
	b.WriteString(c.Callee.Format())
	b.WriteByte('(')
	for i, arg := range c.Args {
		if i > 0 {
			b.WriteByte(',')
		}
		if arg != nil {
			b.WriteString(arg.Format())
		}
	}
	b.WriteByte(')')
	return b.String()
}

// UnionExpr represents a parenthesized Excel reference union such as (A1,B1) or (A1:A3,C1:C3).
type UnionExpr struct {
	Parts []Expr
}

func (*UnionExpr) exprNode() {}

// Format renders the parenthesized reference union.
func (u *UnionExpr) Format() string {
	var b strings.Builder
	b.WriteByte('(')
	for i, p := range u.Parts {
		if i > 0 {
			b.WriteByte(',')
		}
		if p != nil {
			b.WriteString(p.Format())
		}
	}
	b.WriteByte(')')
	return b.String()
}

// ShiftRefs returns a copy of expr with all relative cell/range references shifted by (dRow, dCol).
// Out-of-bounds shifted references become ErrorLit(#REF!).
func ShiftRefs(expr Expr, dRow, dCol int32) Expr {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *CellRefExpr:
		shifted, ok := e.Ref.Shift(dRow, dCol)
		if !ok {
			return &ErrorLit{Code: value.ErrRef}
		}
		return &CellRefExpr{Ref: shifted}
	case *SpillRefExpr:
		shifted, ok := e.Ref.Shift(dRow, dCol)
		if !ok {
			return &ErrorLit{Code: value.ErrRef}
		}
		return &SpillRefExpr{Ref: shifted}
	case *RangeExpr:
		s, ok1 := e.Start.Shift(dRow, dCol)
		en, ok2 := e.End.Shift(dRow, dCol)
		if !ok1 || !ok2 {
			return &ErrorLit{Code: value.ErrRef}
		}
		return &RangeExpr{Sheet: e.Sheet, Start: s, End: en, TrimMode: e.TrimMode}
	case *UnaryExpr:
		return &UnaryExpr{Op: e.Op, Postfix: e.Postfix, Operand: ShiftRefs(e.Operand, dRow, dCol)}
	case *BinaryExpr:
		return &BinaryExpr{Op: e.Op, Left: ShiftRefs(e.Left, dRow, dCol), Right: ShiftRefs(e.Right, dRow, dCol)}
	case *ParenExpr:
		return &ParenExpr{Inner: ShiftRefs(e.Inner, dRow, dCol)}
	case *CallExpr:
		args := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			args[i] = ShiftRefs(a, dRow, dCol)
		}
		return &CallExpr{Name: e.Name, Args: args}
	case *InvokeExpr:
		args := make([]Expr, len(e.Args))
		for i, a := range e.Args {
			args[i] = ShiftRefs(a, dRow, dCol)
		}
		return &InvokeExpr{Callee: ShiftRefs(e.Callee, dRow, dCol), Args: args}
	case *UnionExpr:
		parts := make([]Expr, len(e.Parts))
		for i, p := range e.Parts {
			parts[i] = ShiftRefs(p, dRow, dCol)
		}
		return &UnionExpr{Parts: parts}
	default:
		return expr
	}
}

// ArrayLitExpr represents an inline Excel array constant like {1,2,3;4,5,6}.
type ArrayLitExpr struct {
	Rows [][]Expr
}

func (*ArrayLitExpr) exprNode() {}

// Format renders the array constant literal.
func (a *ArrayLitExpr) Format() string {
	var b strings.Builder
	b.WriteByte('{')
	for r, row := range a.Rows {
		if r > 0 {
			b.WriteByte(';')
		}
		for c, el := range row {
			if c > 0 {
				b.WriteByte(',')
			}
			b.WriteString(el.Format())
		}
	}
	b.WriteByte('}')
	return b.String()
}

// Ref3DExpr represents a 3D cross-sheet reference like Jan:Dec!B5 or Jan:Dec!A1:B10.
type Ref3DExpr struct {
	StartSheet string
	EndSheet   string
	Range      coord.RangeRef
}

func (*Ref3DExpr) exprNode() {}

// Format renders the 3D cross-sheet reference.
func (r *Ref3DExpr) Format() string {
	return coord.QuoteSheetName(r.StartSheet+":"+r.EndSheet) + "!" + r.Range.String()
}

// StructuredRefExpr represents an Excel Structured Table reference such as:
// Table1[Amount], Table1[@Price], Table1[#Headers], or [@Price].
type StructuredRefExpr struct {
	TableName string // empty means enclosing table at currentRef
	Column    string
	ThisRow   bool
	Section   string // "", "#HEADERS", "#TOTALS", "#DATA", "#ALL"
}

func (*StructuredRefExpr) exprNode() {}

// Format renders the structured table reference.
func (s *StructuredRefExpr) Format() string {
	var b strings.Builder
	b.WriteString(s.TableName)
	b.WriteByte('[')
	if s.ThisRow {
		b.WriteByte('@')
	}
	if s.Section != "" {
		b.WriteString(s.Section)
		if s.Column != "" {
			b.WriteByte(',')
		}
	}
	b.WriteString(s.Column)
	b.WriteByte(']')
	return b.String()
}
