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

// Step describes one step in the "Evaluate Formula" stepper:
// Formula is the full formula text at this step (starting with "="), HighlightStart/HighlightEnd
// are rune indices inside Formula marking the active subexpression SubExpr, and Result is what
// SubExpr evaluates to before it is substituted into the next step.
type Step struct {
	Formula        string `json:"formula"`
	HighlightStart int    `json:"highlightStart"`
	HighlightEnd   int    `json:"highlightEnd"`
	SubExpr        string `json:"subExpr"`
	Result         string `json:"result"`
	IsError        bool   `json:"isError"`
	Explanation    string `json:"explanation,omitempty"`
}

// EvaluateSteps produces an ordered bottom-up step-by-step evaluation trace of rawFormula.
func (e *Evaluator) EvaluateSteps(wb *workbook.Workbook, sheetID string, currentRef coord.CellRef, rawFormula string) ([]Step, error) {
	trimmed := strings.TrimSpace(rawFormula)
	if !strings.HasPrefix(trimmed, "=") {
		return nil, fmt.Errorf("cell does not contain a formula")
	}
	expr, err := parser.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("formula parse error: %w", err)
	}

	const maxSteps = 64
	steps := make([]Step, 0, 8)
	cur := expr

	for stepIdx := 0; stepIdx < maxSteps; stepIdx++ {
		target := nextEvaluableNode(cur)
		if target == nil {
			break
		}
		formulaBody, hs, he, found := formatWithHighlight(cur, target)
		if !found {
			break
		}
		fullFormula := "=" + formulaBody
		// Shift highlight offsets by 1 rune for the leading "=".
		hs++
		he++

		res := e.EvalResult(wb, sheetID, currentRef, target)
		resText, resLit := resultToStepLiteral(res)
		isErr := res.Scalar.Kind == value.KindError && !res.IsArray
		var errExp string
		if isErr {
			errExp = e.ExplainError(wb, sheetID, currentRef, fullFormula, res.Scalar.Err)
		}

		steps = append(steps, Step{
			Formula:        fullFormula,
			HighlightStart: hs,
			HighlightEnd:   he,
			SubExpr:        target.Format(),
			Result:         resText,
			IsError:        isErr,
			Explanation:    errExp,
		})

		if resLit == nil || target == cur {
			break
		}
		cur = replaceNode(cur, target, resLit)
	}

	// Append final resolved value step so the user sees the completed result clearly.
	finalRes := e.EvalResult(wb, sheetID, currentRef, expr)
	finalText, _ := resultToStepLiteral(finalRes)
	finalErr := finalRes.Scalar.Kind == value.KindError && !finalRes.IsArray
	var finalExp string
	if finalErr {
		finalExp = e.ExplainError(wb, sheetID, currentRef, trimmed, finalRes.Scalar.Err)
	}
	steps = append(steps, Step{
		Formula:        finalText,
		HighlightStart: 0,
		HighlightEnd:   len([]rune(finalText)),
		SubExpr:        finalText,
		Result:         finalText,
		IsError:        finalErr,
		Explanation:    finalExp,
	})
	return steps, nil
}

func isLiteralNode(expr ast.Expr) bool {
	switch expr.(type) {
	case nil, *ast.NumberLit, *ast.StringLit, *ast.BoolLit, *ast.ErrorLit, *ast.ArrayLitExpr:
		return true
	default:
		return false
	}
}

// nextEvaluableNode finds the leftmost innermost non-literal AST node to evaluate next.
// Lazy forms (LET/LAMBDA/MAP/REDUCE/SCAN/BYROW/BYCOL/MAKEARRAY/GROUPBY/PIVOTBY/ISREF/AREAS/CELL)
// are evaluated as a single node once reached so scope bindings and reference ASTs stay intact.
func nextEvaluableNode(expr ast.Expr) ast.Expr {
	if isLiteralNode(expr) {
		return nil
	}
	switch n := expr.(type) {
	case *ast.ParenExpr:
		if inner := nextEvaluableNode(n.Inner); inner != nil {
			return inner
		}
		return n
	case *ast.UnaryExpr:
		if inner := nextEvaluableNode(n.Operand); inner != nil {
			return inner
		}
		return n
	case *ast.BinaryExpr:
		if left := nextEvaluableNode(n.Left); left != nil {
			return left
		}
		if right := nextEvaluableNode(n.Right); right != nil {
			return right
		}
		return n
	case *ast.CallExpr:
		upper := funcs.ResolveAlias(n.Name)
		if isOpaqueStepCall(upper) {
			return n
		}
		// Evaluate non-range scalar arguments bottom-up; leave RangeExpr/UnionExpr for the call itself
		// (so SUM(A1:A3) evaluates SUM(A1:A3) directly instead of spilling a huge matrix literal).
		for _, arg := range n.Args {
			if arg == nil {
				continue
			}
			switch arg.(type) {
			case *ast.RangeExpr, *ast.Ref3DExpr, *ast.StructuredRefExpr, *ast.UnionExpr, *ast.SpillRefExpr:
				continue
			}
			if sub := nextEvaluableNode(arg); sub != nil {
				return sub
			}
		}
		return n
	case *ast.InvokeExpr:
		return n
	default:
		// CellRefExpr, NameRefExpr, RangeExpr, SpillRefExpr, StructuredRefExpr, Ref3DExpr, UnionExpr
		return expr
	}
}

func isOpaqueStepCall(canonical string) bool {
	switch canonical {
	case "LET", "LAMBDA", "MAP", "REDUCE", "SCAN", "BYROW", "BYCOL", "MAKEARRAY",
		"GROUPBY", "PIVOTBY", "ISOMITTED", "ISREF", "AREAS", "CELL", "ISFORMULA",
		"FORMULATEXT", "OFFSET", "INDIRECT", "SUBTOTAL", "GETPIVOTDATA":
		return true
	default:
		return false
	}
}

// formatWithHighlight renders root to formula text while tracking rune offsets [start, end)
// of the exact pointer target inside the rendered string.
func formatWithHighlight(root, target ast.Expr) (text string, start, end int, found bool) {
	var b strings.Builder
	runeLen := 0
	var walk func(expr ast.Expr)
	walk = func(expr ast.Expr) {
		if expr == nil {
			return
		}
		if expr == target && !found {
			s := expr.Format()
			start = runeLen
			b.WriteString(s)
			runeLen += len([]rune(s))
			end = runeLen
			found = true
			return
		}
		switch n := expr.(type) {
		case *ast.ParenExpr:
			b.WriteByte('(')
			runeLen++
			walk(n.Inner)
			b.WriteByte(')')
			runeLen++
		case *ast.UnaryExpr:
			if n.Postfix {
				walk(n.Operand)
				b.WriteString(n.Op)
				runeLen += len([]rune(n.Op))
			} else {
				b.WriteString(n.Op)
				runeLen += len([]rune(n.Op))
				walk(n.Operand)
			}
		case *ast.BinaryExpr:
			walk(n.Left)
			b.WriteString(n.Op)
			runeLen += len([]rune(n.Op))
			walk(n.Right)
		case *ast.CallExpr:
			b.WriteString(n.Name)
			runeLen += len([]rune(n.Name))
			b.WriteByte('(')
			runeLen++
			for i, arg := range n.Args {
				if i > 0 {
					b.WriteString(", ")
					runeLen += 2
				}
				if arg != nil {
					walk(arg)
				}
			}
			b.WriteByte(')')
			runeLen++
		default:
			s := expr.Format()
			b.WriteString(s)
			runeLen += len([]rune(s))
		}
	}
	walk(root)
	return b.String(), start, end, found
}

// replaceNode returns a shallow copy of root with pointer target replaced by replacement.
func replaceNode(root, target, replacement ast.Expr) ast.Expr {
	if root == nil {
		return nil
	}
	if root == target {
		return replacement
	}
	switch n := root.(type) {
	case *ast.ParenExpr:
		inner := replaceNode(n.Inner, target, replacement)
		if isLiteralNode(inner) && inner == replacement {
			// Preserve parens until next step so the step visually shows (val) -> val.
			return &ast.ParenExpr{Inner: inner}
		}
		return &ast.ParenExpr{Inner: inner}
	case *ast.UnaryExpr:
		return &ast.UnaryExpr{Op: n.Op, Postfix: n.Postfix, Operand: replaceNode(n.Operand, target, replacement)}
	case *ast.BinaryExpr:
		return &ast.BinaryExpr{Op: n.Op, Left: replaceNode(n.Left, target, replacement), Right: replaceNode(n.Right, target, replacement)}
	case *ast.CallExpr:
		args := make([]ast.Expr, len(n.Args))
		for i, a := range n.Args {
			args[i] = replaceNode(a, target, replacement)
		}
		return &ast.CallExpr{Name: n.Name, Args: args}
	default:
		return root
	}
}

func resultToStepLiteral(res Result) (string, ast.Expr) {
	if res.IsArray {
		mat := res.Array
		if mat.Rows*mat.Cols > 16 {
			return fmt.Sprintf("{Array %d×%d}", mat.Rows, mat.Cols), nil
		}
		rows := make([][]ast.Expr, mat.Rows)
		for r := 0; r < mat.Rows; r++ {
			rows[r] = make([]ast.Expr, mat.Cols)
			for c := 0; c < mat.Cols; c++ {
				_, lit := scalarToStepLiteral(mat.At(r, c))
				rows[r][c] = lit
			}
		}
		arr := &ast.ArrayLitExpr{Rows: rows}
		return arr.Format(), arr
	}
	return scalarToStepLiteral(res.Scalar)
}

func scalarToStepLiteral(v value.Value) (string, ast.Expr) {
	switch v.Kind {
	case value.KindEmpty:
		return "0", &ast.NumberLit{Val: 0}
	case value.KindNumber:
		lit := &ast.NumberLit{Val: v.Num}
		return lit.Format(), lit
	case value.KindString:
		lit := &ast.StringLit{Val: v.Str}
		return lit.Format(), lit
	case value.KindBool:
		lit := &ast.BoolLit{Val: v.Bool}
		return lit.Format(), lit
	case value.KindError:
		lit := &ast.ErrorLit{Code: v.Err}
		return lit.Format(), lit
	default:
		return "0", &ast.NumberLit{Val: 0}
	}
}
