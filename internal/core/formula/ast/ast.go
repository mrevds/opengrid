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
func (n *NumberLit) Format() string {
	return strconv.FormatFloat(n.Val, 'g', 15, 64)
}

// StringLit represents a double-quoted string literal.
type StringLit struct {
	Val string
}

func (*StringLit) exprNode() {}
func (s *StringLit) Format() string {
	return `"` + strings.ReplaceAll(s.Val, `"`, `""`) + `"`
}

// BoolLit represents TRUE or FALSE.
type BoolLit struct {
	Val bool
}

func (*BoolLit) exprNode() {}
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
func (e *ErrorLit) Format() string {
	return e.Code.String()
}

// CellRefExpr references a single cell (optionally on another sheet and/or anchored with $).
type CellRefExpr struct {
	Ref coord.AbsCellRef
}

func (*CellRefExpr) exprNode() {}
func (c *CellRefExpr) Format() string {
	return c.Ref.String()
}

// RangeExpr references a rectangular range (e.g. A1:B10 or Sheet2!$A$1:C5).
type RangeExpr struct {
	Sheet string
	Start coord.AbsCellRef
	End   coord.AbsCellRef
}

func (*RangeExpr) exprNode() {}
func (r *RangeExpr) Format() string {
	start := r.Start
	end := r.End
	start.Sheet = ""
	end.Sheet = ""
	var b strings.Builder
	if r.Sheet != "" {
		b.WriteString(coord.QuoteSheetName(r.Sheet))
		b.WriteByte('!')
	}
	b.WriteString(start.String())
	b.WriteByte(':')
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
func (b *BinaryExpr) Format() string {
	return b.Left.Format() + b.Op + b.Right.Format()
}

// ParenExpr preserves explicit grouping parentheses when formatting formulas back to text.
type ParenExpr struct {
	Inner Expr
}

func (*ParenExpr) exprNode() {}
func (p *ParenExpr) Format() string {
	return "(" + p.Inner.Format() + ")"
}

// CallExpr represents a function invocation like SUM(A1:A10, 5).
type CallExpr struct {
	Name string
	Args []Expr
}

func (*CallExpr) exprNode() {}
func (c *CallExpr) Format() string {
	var b strings.Builder
	b.WriteString(strings.ToUpper(c.Name))
	b.WriteByte('(')
	for i, arg := range c.Args {
		if i > 0 {
			b.WriteString(", ")
		}
		if arg != nil {
			b.WriteString(arg.Format())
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
		return &RangeExpr{Sheet: e.Sheet, Start: s, End: en}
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
	default:
		return expr
	}
}

// ArrayLitExpr represents an inline Excel array constant like {1,2,3;4,5,6}.
type ArrayLitExpr struct {
	Rows [][]Expr
}

func (*ArrayLitExpr) exprNode() {}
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
