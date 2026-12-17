package eval

import (
	"fmt"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ExplainError returns a plain-language explanation of why errCode occurred for rawFormula at ref.
func (e *Evaluator) ExplainError(wb *workbook.Workbook, sheetID string, ref coord.CellRef, rawFormula string, errCode value.ErrorCode) string {
	var parsed ast.Expr
	if strings.HasPrefix(strings.TrimSpace(rawFormula), "=") {
		parsed, _ = parser.Parse(rawFormula)
	}

	switch errCode {
	case value.ErrDiv0:
		return e.explainDiv0(wb, sheetID, ref, parsed)
	case value.ErrName:
		return e.explainName(wb, parsed)
	case value.ErrSpill:
		return e.explainSpill(wb, sheetID, ref, parsed)
	case value.ErrRef:
		return "Invalid cell reference (#REF!): a referenced row, column, or sheet was deleted or shifted out of bounds."
	case value.ErrNA:
		return explainNA(parsed)
	case value.ErrValue:
		return explainValueErr(parsed)
	case value.ErrNum:
		return "Numeric error (#NUM!): a calculation produced an invalid or out-of-range number (for example, square root of a negative number)."
	case value.ErrNull:
		return "Null intersection (#NULL!): specified ranges do not overlap."
	case value.ErrCalc:
		if strings.Contains(strings.ToUpper(rawFormula), "PY(") {
			return funcs.PythonBlockReason()
		}
		return "Calculation error (#CALC!): formula could not produce a valid array or scalar result."
	default:
		return fmt.Sprintf("Formula error %s.", errCode.String())
	}
}

// ExplainError computes a plain-language error explanation using a default evaluator.
func ExplainError(wb *workbook.Workbook, sheetID string, ref coord.CellRef, rawFormula string, errCode value.ErrorCode) string {
	return New(nil).ExplainError(wb, sheetID, ref, rawFormula, errCode)
}

func (e *Evaluator) explainDiv0(wb *workbook.Workbook, sheetID string, ref coord.CellRef, parsed ast.Expr) string {
	candidates := findDivisorNodes(parsed)
	var div ast.Expr
	if len(candidates) > 0 {
		div = candidates[0]
		if wb != nil {
			for _, cand := range candidates {
				if resultHasZero(e.EvalResult(wb, sheetID, ref, cand)) {
					div = cand
					break
				}
			}
		}
	}
	if cr, ok := div.(*ast.CellRefExpr); ok {
		if wb != nil {
			if sh, okSh := resolveSheet(wb, sheetID, cr.Ref.Sheet); okSh {
				v := sh.ValueAt(cr.Ref.Ref)
				if v.Kind == value.KindEmpty {
					return fmt.Sprintf("Division by zero (#DIV/0!): cell %s is empty (treated as 0).", cr.Ref.String())
				}
				return fmt.Sprintf("Division by zero (#DIV/0!): cell %s evaluates to %s.", cr.Ref.String(), v.DisplayString())
			}
		}
		return fmt.Sprintf("Division by zero (#DIV/0!): divisor %s is zero or empty.", cr.Ref.String())
	}
	if div != nil {
		return fmt.Sprintf("Division by zero (#DIV/0!): divisor %s evaluates to 0.", div.Format())
	}
	return "Division by zero (#DIV/0!): divisor or denominator is 0 or an empty cell."
}

func isZeroValue(v value.Value) bool {
	return v.Kind == value.KindEmpty ||
		(v.Kind == value.KindNumber && v.Num == 0) ||
		(v.Kind == value.KindBool && !v.Bool)
}

func resultHasZero(res Result) bool {
	if res.IsArray {
		for _, v := range res.Array.Data {
			if isZeroValue(v) {
				return true
			}
		}
		return false
	}
	return isZeroValue(res.Scalar)
}

func findDivisorNodes(expr ast.Expr) []ast.Expr {
	var found []ast.Expr
	visitAST(expr, func(n ast.Expr) bool {
		switch t := n.(type) {
		case *ast.BinaryExpr:
			if t.Op == "/" {
				found = append(found, t.Right)
			}
		case *ast.CallExpr:
			up := funcs.ResolveAlias(t.Name)
			if (up == "MOD" || up == "QUOTIENT") && len(t.Args) >= 2 {
				found = append(found, t.Args[1])
			}
		}
		return true
	})
	return found
}

func isEvaluatorSpecialForm(canonical string) bool {
	switch canonical {
	case "IF", "IFS", "IFERROR", "IFNA", "SWITCH",
		"LET", "LAMBDA", "MAP", "REDUCE", "SCAN",
		"BYROW", "BYCOL", "MAKEARRAY", "ISOMITTED", "TRIMRANGE", "GROUPBY", "PIVOTBY",
		"OFFSET", "INDIRECT", "SUBTOTAL",
		"CELL", "INFO", "ISREF", "AREAS", "ISFORMULA", "FORMULATEXT", "GETPIVOTDATA",
		"SHEET", "SHEETS":
		return true
	default:
		return false
	}
}

func cloneScopeSet(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src)+4)
	for k, v := range src {
		out[k] = v
	}
	return out
}

func findBadName(wb *workbook.Workbook, reg *funcs.Registry, expr ast.Expr, bound map[string]bool) (badFn, badName string) {
	if expr == nil {
		return "", ""
	}
	switch n := expr.(type) {
	case *ast.ParenExpr:
		return findBadName(wb, reg, n.Inner, bound)
	case *ast.UnaryExpr:
		return findBadName(wb, reg, n.Operand, bound)
	case *ast.BinaryExpr:
		if fn, nm := findBadName(wb, reg, n.Left, bound); fn != "" || nm != "" {
			return fn, nm
		}
		return findBadName(wb, reg, n.Right, bound)
	case *ast.InvokeExpr:
		if fn, nm := findBadName(wb, reg, n.Callee, bound); fn != "" || nm != "" {
			return fn, nm
		}
		for _, a := range n.Args {
			if fn, nm := findBadName(wb, reg, a, bound); fn != "" || nm != "" {
				return fn, nm
			}
		}
	case *ast.UnionExpr:
		for _, p := range n.Parts {
			if fn, nm := findBadName(wb, reg, p, bound); fn != "" || nm != "" {
				return fn, nm
			}
		}
	case *ast.ArrayLitExpr:
		for _, row := range n.Rows {
			for _, el := range row {
				if fn, nm := findBadName(wb, reg, el, bound); fn != "" || nm != "" {
					return fn, nm
				}
			}
		}
	case *ast.NameRefExpr:
		up := strings.ToUpper(n.Name)
		if bound[up] {
			return "", ""
		}
		if wb != nil {
			if _, ok := wb.ResolveName(n.Name); ok {
				return "", ""
			}
		}
		return "", n.Name
	case *ast.CallExpr:
		canonical := funcs.ResolveAlias(n.Name)
		switch canonical {
		case "LET":
			local := cloneScopeSet(bound)
			if len(n.Args) >= 3 && len(n.Args)%2 == 1 {
				for i := 0; i < len(n.Args)-1; i += 2 {
					if fn, nm := findBadName(wb, reg, n.Args[i+1], local); fn != "" || nm != "" {
						return fn, nm
					}
					if ne, ok := n.Args[i].(*ast.NameRefExpr); ok {
						local[strings.ToUpper(ne.Name)] = true
					}
				}
				return findBadName(wb, reg, n.Args[len(n.Args)-1], local)
			}
		case "LAMBDA":
			if len(n.Args) >= 1 {
				local := cloneScopeSet(bound)
				for i := 0; i < len(n.Args)-1; i++ {
					if ne, ok := n.Args[i].(*ast.NameRefExpr); ok {
						local[strings.ToUpper(ne.Name)] = true
					} else if fn, nm := findBadName(wb, reg, n.Args[i], bound); fn != "" || nm != "" {
						return fn, nm
					}
				}
				return findBadName(wb, reg, n.Args[len(n.Args)-1], local)
			}
		}

		known := isEvaluatorSpecialForm(canonical) || bound[canonical]
		if !known {
			if _, ok := reg.Lookup(canonical); ok {
				known = true
			} else if _, ok := reg.LookupArray(canonical); ok {
				known = true
			} else if wb != nil {
				if _, ok := wb.ResolveName(n.Name); ok {
					known = true
				} else if _, ok := wb.ResolveName(canonical); ok {
					known = true
				}
			}
		}
		if !known {
			return n.Name, ""
		}
		for _, a := range n.Args {
			if fn, nm := findBadName(wb, reg, a, bound); fn != "" || nm != "" {
				return fn, nm
			}
		}
	}
	return "", ""
}

func (e *Evaluator) explainName(wb *workbook.Workbook, parsed ast.Expr) string {
	reg := e.Registry
	if reg == nil {
		reg = funcs.NewDefaultRegistry()
	}
	badFn, badName := findBadName(wb, reg, parsed, nil)
	if badFn != "" {
		return fmt.Sprintf("Unrecognized function name %q (#NAME?). Check function spelling or missing quotes around text.", badFn)
	}
	if badName != "" {
		return fmt.Sprintf("Unrecognized name %q (#NAME?). Define this named range or enclose text in double quotes.", badName)
	}
	return "Unrecognized name or function (#NAME?). Check spelling of function names, named ranges, or enclose text in double quotes."
}

func (e *Evaluator) explainSpill(wb *workbook.Workbook, sheetID string, ref coord.CellRef, parsed ast.Expr) string {
	if wb != nil && parsed != nil {
		sh, err := wb.SheetByID(sheetID)
		if err == nil {
			res := e.EvalResult(wb, sheetID, ref, parsed)
			if res.IsArray && res.Array.Rows > 0 && res.Array.Cols > 0 {
				for r := ref.Row; r < ref.Row+int32(res.Array.Rows); r++ {
					for c := ref.Col; c < ref.Col+int32(res.Array.Cols); c++ {
						cur := coord.CellRef{Row: r, Col: c}
						if cur == ref {
							continue
						}
						if !sh.ValueAt(cur).IsEmpty() || sh.Grid.GetRecord(cur).FormulaID != 0 {
							return fmt.Sprintf("Spill range (%dx%d) is blocked by non-empty cell %s (#SPILL!). Clear or move %s.",
								res.Array.Rows, res.Array.Cols, cur.String(), cur.String())
						}
					}
				}
			}
		}
	}
	return "Spill range blocked (#SPILL!): dynamic array result extends onto non-empty or merged cells."
}

func explainNA(parsed ast.Expr) string {
	var lookupFn string
	visitAST(parsed, func(n ast.Expr) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			up := funcs.ResolveAlias(c.Name)
			switch up {
			case "VLOOKUP", "HLOOKUP", "XLOOKUP", "MATCH", "XMATCH", "LOOKUP", "INDEX":
				lookupFn = up
				return false
			}
		}
		return true
	})
	if lookupFn != "" {
		return fmt.Sprintf("Value not found (#N/A): %s could not find a match for the lookup value in the search range.", lookupFn)
	}
	return "Value not available (#N/A): a formula argument or lookup key returned no match."
}

func explainValueErr(parsed ast.Expr) string {
	var op string
	visitAST(parsed, func(n ast.Expr) bool {
		if b, ok := n.(*ast.BinaryExpr); ok {
			op = b.Op
			return false
		}
		return true
	})
	if op != "" {
		return fmt.Sprintf("Wrong value type (#VALUE!): operator %q cannot coerce text or an incompatible operand to a number or date.", op)
	}
	return "Wrong value type (#VALUE!): a function or operator received text or an incompatible type where a number or date was expected."
}

func visitAST(expr ast.Expr, fn func(ast.Expr) bool) {
	if expr == nil || !fn(expr) {
		return
	}
	switch n := expr.(type) {
	case *ast.ParenExpr:
		visitAST(n.Inner, fn)
	case *ast.UnaryExpr:
		visitAST(n.Operand, fn)
	case *ast.BinaryExpr:
		visitAST(n.Left, fn)
		visitAST(n.Right, fn)
	case *ast.CallExpr:
		for _, a := range n.Args {
			visitAST(a, fn)
		}
	case *ast.InvokeExpr:
		visitAST(n.Callee, fn)
		for _, a := range n.Args {
			visitAST(a, fn)
		}
	}
}
