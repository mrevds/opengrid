// Package eval evaluates parsed formula ASTs against a Workbook,
// including dynamic arrays (spilling), LET scopes, Named Ranges, OFFSET/INDIRECT, and SUBTOTAL.
package eval

import (
	"math"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// MaxRangeCells caps materialized range size to guard against accidental whole-sheet OOM.
const MaxRangeCells = 2_000_000

// LambdaVal represents a user-defined Excel 365 LAMBDA(p1, ..., body) closure.
type LambdaVal struct {
	Params  []string
	Body    ast.Expr
	Closure map[string]Result
}

// Result holds either a scalar Value, a dynamic 2D Matrix, or a Lambda closure returned by an expression.
type Result struct {
	Scalar  value.Value
	IsArray bool
	Array   funcs.Matrix
	Lambda  *LambdaVal
	Omitted bool
}

// AsScalar extracts a scalar value from r (top-left element if r is a Matrix).
func (r Result) AsScalar() value.Value {
	if r.IsArray {
		return r.Array.At(0, 0)
	}
	return r.Scalar
}

// Evaluator evaluates formula AST nodes using a Registry and Workbook.
type Evaluator struct {
	Registry *funcs.Registry
	Now      func() time.Time
}

// New creates an Evaluator with the default function registry if reg is nil.
func New(reg *funcs.Registry) *Evaluator {
	if reg == nil {
		reg = funcs.NewDefaultRegistry()
	}
	return &Evaluator{
		Registry: reg,
		Now:      time.Now,
	}
}

// Eval computes the scalar Value of expr in the context of (sheetID, currentRef).
func (e *Evaluator) Eval(wb *workbook.Workbook, sheetID string, currentRef coord.CellRef, expr ast.Expr) value.Value {
	return e.EvalResult(wb, sheetID, currentRef, expr).AsScalar()
}

// EvalResult computes either a scalar or a dynamic array Matrix for expr.
func (e *Evaluator) EvalResult(wb *workbook.Workbook, sheetID string, currentRef coord.CellRef, expr ast.Expr) Result {
	return e.evalWithScope(wb, sheetID, currentRef, expr, nil, 0)
}

func (e *Evaluator) evalWithScope(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	expr ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if expr == nil {
		return Result{Scalar: value.Empty()}
	}
	if depth > 64 {
		return Result{Scalar: value.Error(value.ErrCycle)}
	}
	switch n := expr.(type) {
	case *ast.NumberLit:
		return Result{Scalar: value.Number(n.Val)}
	case *ast.StringLit:
		return Result{Scalar: value.String(n.Val)}
	case *ast.BoolLit:
		return Result{Scalar: value.Bool(n.Val)}
	case *ast.ErrorLit:
		return Result{Scalar: value.Error(n.Code)}
	case *ast.ParenExpr:
		return e.evalWithScope(wb, sheetID, currentRef, n.Inner, scope, depth+1)
	case *ast.NameRefExpr:
		upper := strings.ToUpper(n.Name)
		if scope != nil {
			if bound, ok := scope[upper]; ok {
				return bound
			}
		}
		if refersTo, ok := wb.ResolveName(n.Name); ok {
			parsed, err := parser.Parse(refersTo)
			if err != nil {
				return Result{Scalar: value.Error(value.ErrValue)}
			}
			return e.evalWithScope(wb, sheetID, currentRef, parsed, scope, depth+1)
		}
		return Result{Scalar: value.Error(value.ErrName)}
	case *ast.CellRefExpr:
		sh, ok := resolveSheet(wb, sheetID, n.Ref.Sheet)
		if !ok {
			return Result{Scalar: value.Error(value.ErrRef)}
		}
		return Result{Scalar: sh.ValueAt(n.Ref.Ref)}
	case *ast.SpillRefExpr:
		sh, ok := resolveSheet(wb, sheetID, n.Ref.Sheet)
		if !ok {
			return Result{Scalar: value.Error(value.ErrRef)}
		}
		spillRange, hasSpill := sh.Spills[n.Ref.Ref]
		if !hasSpill {
			return Result{Scalar: sh.ValueAt(n.Ref.Ref)}
		}
		mat, errCode := materializeCoords(sh, spillRange)
		if errCode != value.ErrNone {
			return Result{Scalar: value.Error(errCode)}
		}
		return Result{IsArray: true, Array: mat}
	case *ast.RangeExpr:
		mat, errCode := materializeRange(wb, sheetID, n)
		if errCode != value.ErrNone {
			return Result{Scalar: value.Error(errCode)}
		}
		return Result{IsArray: true, Array: mat}
	case *ast.ArrayLitExpr:
		rows := len(n.Rows)
		cols := 0
		for _, r := range n.Rows {
			if len(r) > cols {
				cols = len(r)
			}
		}
		if rows == 0 || cols == 0 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		data := make([]value.Value, rows*cols)
		for r, rowExprs := range n.Rows {
			for c, el := range rowExprs {
				data[r*cols+c] = e.evalWithScope(wb, sheetID, currentRef, el, scope, depth+1).AsScalar()
			}
		}
		return Result{IsArray: true, Array: funcs.Matrix{Rows: rows, Cols: cols, Data: data}}
	case *ast.Ref3DExpr:
		mat, errCode := materialize3D(wb, n)
		if errCode != value.ErrNone {
			return Result{Scalar: value.Error(errCode)}
		}
		return Result{IsArray: true, Array: mat}
	case *ast.StructuredRefExpr:
		return evalStructuredRef(wb, sheetID, currentRef, n)
	case *ast.UnaryExpr:
		return e.evalUnary(wb, sheetID, currentRef, n, scope, depth)
	case *ast.BinaryExpr:
		return e.evalBinary(wb, sheetID, currentRef, n, scope, depth)
	case *ast.CallExpr:
		return e.evalCall(wb, sheetID, currentRef, n, scope, depth)
	case *ast.InvokeExpr:
		callee := e.evalWithScope(wb, sheetID, currentRef, n.Callee, scope, depth+1)
		if callee.Lambda == nil {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		return e.invokeLambdaExprs(wb, sheetID, currentRef, callee.Lambda, n.Args, scope, depth)
	case *ast.UnionExpr:
		var vals []value.Value
		for _, part := range n.Parts {
			pr := e.evalWithScope(wb, sheetID, currentRef, part, scope, depth+1)
			if pr.IsArray {
				vals = append(vals, pr.Array.Data...)
			} else {
				vals = append(vals, pr.Scalar)
			}
		}
		if len(vals) == 0 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		if len(vals) == 1 {
			return Result{Scalar: vals[0]}
		}
		return Result{IsArray: true, Array: funcs.Matrix{Rows: len(vals), Cols: 1, Data: vals}}
	default:
		return Result{Scalar: value.Error(value.ErrValue)}
	}
}

func (e *Evaluator) evalUnary(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	u *ast.UnaryExpr,
	scope map[string]Result,
	depth int,
) Result {
	res := e.evalWithScope(wb, sheetID, currentRef, u.Operand, scope, depth+1)
	apply := func(v value.Value) value.Value {
		if v.IsError() {
			return v
		}
		if u.Op == "+" {
			return v // unary plus leaves text and booleans untouched
		}
		num, errCode := funcs.ToNumber(v)
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
		switch u.Op {
		case "+":
			return value.Number(num)
		case "-":
			return value.Number(-num)
		case "%":
			return value.Number(num / 100.0)
		default:
			return value.Error(value.ErrValue)
		}
	}
	if res.IsArray {
		out := make([]value.Value, len(res.Array.Data))
		for i, v := range res.Array.Data {
			out[i] = apply(v)
		}
		return Result{IsArray: true, Array: funcs.Matrix{Rows: res.Array.Rows, Cols: res.Array.Cols, Data: out}}
	}
	return Result{Scalar: apply(res.Scalar)}
}

func (e *Evaluator) evalBinary(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	b *ast.BinaryExpr,
	scope map[string]Result,
	depth int,
) Result {
	// Range intersection operator (space): A1:A2 A1:B1 -> A1, empty intersection -> #NULL!
	if b.Op == " " {
		return evalRangeIntersection(wb, sheetID, b.Left, b.Right)
	}
	lr := e.evalWithScope(wb, sheetID, currentRef, b.Left, scope, depth+1)
	rr := e.evalWithScope(wb, sheetID, currentRef, b.Right, scope, depth+1)

	if !lr.IsArray && !rr.IsArray {
		return Result{Scalar: applyBinaryScalar(b.Op, lr.Scalar, rr.Scalar)}
	}

	// Element-wise broadcasting for dynamic array expressions (e.g. FILTER(A1:B5, B1:B5>100)).
	lMat := toMatrix(lr)
	rMat := toMatrix(rr)
	rows := max(lMat.Rows, rMat.Rows)
	cols := max(lMat.Cols, rMat.Cols)
	if rows*cols > MaxRangeCells {
		return Result{Scalar: value.Error(value.ErrNum)}
	}
	out := make([]value.Value, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			lv := broadcastAt(lMat, r, c)
			rv := broadcastAt(rMat, r, c)
			out[r*cols+c] = applyBinaryScalar(b.Op, lv, rv)
		}
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: rows, Cols: cols, Data: out}}
}

func applyBinaryScalar(op string, lv, rv value.Value) value.Value {
	if lv.IsError() {
		return lv
	}
	if rv.IsError() {
		return rv
	}

	switch op {
	case "&":
		ls, e1 := funcs.ToString(lv)
		if e1 != value.ErrNone {
			return value.Error(e1)
		}
		rs, e2 := funcs.ToString(rv)
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		return value.String(ls + rs)

	case "=", "<>", "<", "<=", ">", ">=":
		cmp := funcs.Compare(lv, rv)
		switch op {
		case "=":
			return value.Bool(cmp == 0)
		case "<>":
			return value.Bool(cmp != 0)
		case "<":
			return value.Bool(cmp < 0)
		case "<=":
			return value.Bool(cmp <= 0)
		case ">":
			return value.Bool(cmp > 0)
		case ">=":
			return value.Bool(cmp >= 0)
		}
	}

	ln, e1 := funcs.ToNumber(lv)
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	rn, e2 := funcs.ToNumber(rv)
	if e2 != value.ErrNone {
		return value.Error(e2)
	}

	switch op {
	case "+":
		return value.Number(ln + rn)
	case "-":
		return value.Number(ln - rn)
	case "*":
		return value.Number(ln * rn)
	case "/":
		if rn == 0 {
			return value.Error(value.ErrDiv0)
		}
		return value.Number(ln / rn)
	case "^":
		if ln == 0 && rn == 0 {
			return value.Error(value.ErrNum)
		}
		if ln == 0 && rn < 0 {
			return value.Error(value.ErrDiv0)
		}
		return value.Number(math.Pow(ln, rn))
	default:
		return value.Error(value.ErrValue)
	}
}

func (e *Evaluator) evalCall(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	c *ast.CallExpr,
	scope map[string]Result,
	depth int,
) Result {
	name := funcs.ResolveAlias(c.Name)

	// Lazy special forms and scope-aware built-ins.
	switch name {
	case "IF":
		return e.evalIf(wb, sheetID, currentRef, c.Args, scope, depth)
	case "IFS":
		return e.evalIfs(wb, sheetID, currentRef, c.Args, scope, depth)
	case "IFERROR":
		return e.evalIfError(wb, sheetID, currentRef, c.Args, false, scope, depth)
	case "IFNA":
		return e.evalIfError(wb, sheetID, currentRef, c.Args, true, scope, depth)
	case "SWITCH":
		return e.evalSwitch(wb, sheetID, currentRef, c.Args, scope, depth)
	case "ISFORMULA":
		return Result{Scalar: e.evalIsFormula(wb, sheetID, c.Args)}
	case "FORMULATEXT":
		return Result{Scalar: e.evalFormulaText(wb, sheetID, c.Args)}
	case "SHEET":
		return Result{Scalar: e.evalSheetNum(wb, sheetID, c.Args)}
	case "SHEETS":
		return Result{Scalar: value.Number(float64(len(wb.Sheets)))}
	case "LET":
		return e.evalLet(wb, sheetID, currentRef, c.Args, scope, depth)
	case "LAMBDA":
		return e.evalLambdaDef(c.Args, scope)
	case "MAP":
		return e.evalMap(wb, sheetID, currentRef, c.Args, scope, depth)
	case "REDUCE":
		return e.evalReduce(wb, sheetID, currentRef, c.Args, scope, depth)
	case "SCAN":
		return e.evalScan(wb, sheetID, currentRef, c.Args, scope, depth)
	case "OFFSET":
		return e.evalOffset(wb, sheetID, currentRef, c.Args, scope, depth)
	case "INDIRECT":
		return e.evalIndirect(wb, sheetID, currentRef, c.Args, scope, depth)
	case "SUBTOTAL":
		return Result{Scalar: e.evalSubtotal(wb, sheetID, currentRef, c.Args, scope, depth)}
	}
	if res, handled := e.evalWave2ArrayCall(wb, sheetID, currentRef, name, c.Args, scope, depth); handled {
		return res
	}
	if res, handled := e.evalWave2InfoCall(wb, sheetID, currentRef, name, c.Args, scope, depth); handled {
		return res
	}

	// Check if name resolves to a LET-bound or NameManager-defined LAMBDA!
	if scope != nil {
		if bound, ok := scope[name]; ok && bound.Lambda != nil {
			return e.invokeLambdaExprs(wb, sheetID, currentRef, bound.Lambda, c.Args, scope, depth)
		}
	}
	if refersTo, ok := wb.ResolveName(name); ok {
		if parsed, err := parser.Parse(refersTo); err == nil {
			defRes := e.evalWithScope(wb, sheetID, currentRef, parsed, scope, depth+1)
			if defRes.Lambda != nil {
				return e.invokeLambdaExprs(wb, sheetID, currentRef, defRes.Lambda, c.Args, scope, depth)
			}
		}
	}

	args, errCode := e.evalArgs(wb, sheetID, currentRef, c.Args, scope, depth)
	if errCode != value.ErrNone {
		return Result{Scalar: value.Error(errCode)}
	}

	ctx := funcs.Context{
		SheetID:    sheetID,
		CurrentRef: currentRef,
		Now:        e.Now,
	}

	if strings.EqualFold(name, "INDEX") {
		if mat, ok := funcs.IndexSlice(args); ok {
			return Result{IsArray: true, Array: mat}
		}
	}

	if arrFn, ok := e.Registry.LookupArray(name); ok {
		mat, errC := arrFn(ctx, args)
		if errC != value.ErrNone {
			return Result{Scalar: value.Error(errC)}
		}
		if mat.Rows < 1 || mat.Cols < 1 || len(mat.Data) == 0 {
			return Result{Scalar: value.Empty()}
		}
		return Result{IsArray: true, Array: mat}
	}

	fn, ok := e.Registry.Lookup(name)
	if !ok {
		return Result{Scalar: value.Error(value.ErrName)}
	}
	return Result{Scalar: fn(ctx, args)}
}

func (e *Evaluator) evalArgs(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	exprs []ast.Expr,
	scope map[string]Result,
	depth int,
) ([]funcs.Arg, value.ErrorCode) {
	args := make([]funcs.Arg, len(exprs))
	for i, argExpr := range exprs {
		if argExpr == nil {
			args[i] = funcs.Arg{Omitted: true}
			continue
		}
		switch ae := argExpr.(type) {
		case *ast.RangeExpr:
			mat, errCode := materializeRange(wb, sheetID, ae)
			if errCode != value.ErrNone {
				return nil, errCode
			}
			args[i] = funcs.Arg{IsRange: true, Matrix: mat}
		case *ast.CellRefExpr:
			refCopy := ae.Ref.Ref
			res := e.evalWithScope(wb, sheetID, currentRef, ae, scope, depth+1)
			args[i] = funcs.Arg{Scalar: res.AsScalar(), CellRef: &refCopy}
		default:
			res := e.evalWithScope(wb, sheetID, currentRef, ae, scope, depth+1)
			if res.IsArray {
				args[i] = funcs.Arg{IsRange: true, Matrix: res.Array}
			} else {
				args[i] = funcs.Arg{Scalar: res.Scalar}
			}
		}
	}
	return args, value.ErrNone
}

func (e *Evaluator) evalLet(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	parentScope map[string]Result,
	depth int,
) Result {
	if len(args) < 3 || len(args)%2 == 0 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	local := make(map[string]Result, len(parentScope)+len(args)/2)
	for k, v := range parentScope {
		local[k] = v
	}
	for i := 0; i < len(args)-1; i += 2 {
		nameExpr, ok := args[i].(*ast.NameRefExpr)
		if !ok {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		local[strings.ToUpper(nameExpr.Name)] = e.evalWithScope(wb, sheetID, currentRef, args[i+1], local, depth+1)
	}
	return e.evalWithScope(wb, sheetID, currentRef, args[len(args)-1], local, depth+1)
}

func (e *Evaluator) evalLambdaDef(args []ast.Expr, scope map[string]Result) Result {
	if len(args) < 1 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	params := make([]string, 0, len(args)-1)
	for i := 0; i < len(args)-1; i++ {
		ne, ok := args[i].(*ast.NameRefExpr)
		if !ok {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		params = append(params, strings.ToUpper(ne.Name))
	}
	closure := make(map[string]Result, len(scope))
	for k, v := range scope {
		closure[k] = v
	}
	return Result{
		Lambda: &LambdaVal{
			Params:  params,
			Body:    args[len(args)-1],
			Closure: closure,
		},
	}
}

func (e *Evaluator) invokeLambdaExprs(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	fn *LambdaVal,
	argExprs []ast.Expr,
	callerScope map[string]Result,
	depth int,
) Result {
	if len(argExprs) > len(fn.Params) {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	vals := make([]Result, len(fn.Params))
	for i := range fn.Params {
		if i >= len(argExprs) || argExprs[i] == nil {
			vals[i] = Result{Scalar: value.Empty(), Omitted: true}
			continue
		}
		vals[i] = e.evalWithScope(wb, sheetID, currentRef, argExprs[i], callerScope, depth+1)
	}
	return e.invokeLambdaValues(wb, sheetID, currentRef, fn, vals, depth)
}

func (e *Evaluator) invokeLambdaValues(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	fn *LambdaVal,
	vals []Result,
	depth int,
) Result {
	if len(vals) != len(fn.Params) {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	callScope := make(map[string]Result, len(fn.Closure)+len(fn.Params))
	for k, v := range fn.Closure {
		callScope[k] = v
	}
	for i, p := range fn.Params {
		callScope[p] = vals[i]
	}
	return e.evalWithScope(wb, sheetID, currentRef, fn.Body, callScope, depth+1)
}

func (e *Evaluator) evalMap(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) != 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	arrRes := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	lamRes := e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
	if lamRes.Lambda == nil {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	mat := toMatrix(arrRes)
	out := make([]value.Value, len(mat.Data))
	for i, v := range mat.Data {
		out[i] = e.invokeLambdaValues(wb, sheetID, currentRef, lamRes.Lambda, []Result{{Scalar: v}}, depth+1).AsScalar()
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: mat.Rows, Cols: mat.Cols, Data: out}}
}

func (e *Evaluator) evalReduce(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) != 3 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	acc := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	arrRes := e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
	lamRes := e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1)
	if lamRes.Lambda == nil {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	mat := toMatrix(arrRes)
	for _, v := range mat.Data {
		acc = e.invokeLambdaValues(wb, sheetID, currentRef, lamRes.Lambda, []Result{acc, {Scalar: v}}, depth+1)
	}
	return acc
}

func (e *Evaluator) evalScan(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) != 3 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	acc := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	arrRes := e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
	lamRes := e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1)
	if lamRes.Lambda == nil {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	mat := toMatrix(arrRes)
	out := make([]value.Value, len(mat.Data))
	for i, v := range mat.Data {
		acc = e.invokeLambdaValues(wb, sheetID, currentRef, lamRes.Lambda, []Result{acc, {Scalar: v}}, depth+1)
		out[i] = acc.AsScalar()
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: mat.Rows, Cols: mat.Cols, Data: out}}
}

func (e *Evaluator) evalOffset(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 3 || len(args) > 5 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	var baseSheet string
	var baseStart, baseEnd coord.CellRef
	switch ref := args[0].(type) {
	case *ast.CellRefExpr:
		baseSheet = ref.Ref.Sheet
		baseStart = ref.Ref.Ref
		baseEnd = ref.Ref.Ref
	case *ast.RangeExpr:
		baseSheet = ref.Sheet
		norm := coord.RangeRef{Start: ref.Start.Ref, End: ref.End.Ref}.Normalize()
		baseStart = norm.Start
		baseEnd = norm.End
	default:
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	sh, ok := resolveSheet(wb, sheetID, baseSheet)
	if !ok {
		return Result{Scalar: value.Error(value.ErrRef)}
	}
	dRowF, e1 := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1).AsScalar())
	dColF, e2 := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1).AsScalar())
	if e1 != value.ErrNone || e2 != value.ErrNone {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	h := baseEnd.Row - baseStart.Row + 1
	w := baseEnd.Col - baseStart.Col + 1
	if len(args) >= 4 && args[3] != nil {
		hf, errC := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[3], scope, depth+1).AsScalar())
		if errC != value.ErrNone || hf < 1 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		h = int32(math.Trunc(hf))
	}
	if len(args) == 5 && args[4] != nil {
		wf, errC := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[4], scope, depth+1).AsScalar())
		if errC != value.ErrNone || wf < 1 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		w = int32(math.Trunc(wf))
	}
	start := coord.CellRef{Row: baseStart.Row + int32(math.Trunc(dRowF)), Col: baseStart.Col + int32(math.Trunc(dColF))}
	end := coord.CellRef{Row: start.Row + h - 1, Col: start.Col + w - 1}
	if !start.Valid() || !end.Valid() {
		return Result{Scalar: value.Error(value.ErrRef)}
	}
	if h == 1 && w == 1 {
		return Result{Scalar: sh.ValueAt(start)}
	}
	mat, errCode := materializeCoords(sh, coord.RangeRef{Start: start, End: end})
	if errCode != value.ErrNone {
		return Result{Scalar: value.Error(errCode)}
	}
	return Result{IsArray: true, Array: mat}
}

func (e *Evaluator) evalIndirect(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 1 || len(args) > 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	refStr, errCode := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar())
	if errCode != value.ErrNone {
		return Result{Scalar: value.Error(errCode)}
	}
	parsed, err := parser.Parse("=" + refStr)
	if err != nil {
		return Result{Scalar: value.Error(value.ErrRef)}
	}
	return e.evalWithScope(wb, sheetID, currentRef, parsed, scope, depth+1)
}

// evalSubtotal implements Excel SUBTOTAL(funcNum, range...) ignoring AutoFilter-hidden rows
// (and manually hidden rows when funcNum >= 101).
func (e *Evaluator) evalSubtotal(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) value.Value {
	if len(args) < 2 {
		return value.Error(value.ErrValue)
	}
	codeF, errCode := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	code := int(math.Trunc(codeF))
	ignoreManualHidden := code >= 101
	baseCode := code
	if baseCode >= 100 {
		baseCode -= 100
	}

	var nums []float64
	var nonEmpty int
	for _, ae := range args[1:] {
		rgExpr, ok := ae.(*ast.RangeExpr)
		if !ok {
			v := e.evalWithScope(wb, sheetID, currentRef, ae, scope, depth+1).AsScalar()
			if !v.IsEmpty() {
				nonEmpty++
				if v.Kind == value.KindNumber {
					nums = append(nums, v.Num)
				}
			}
			continue
		}
		sh, ok := resolveSheet(wb, sheetID, rgExpr.Sheet)
		if !ok {
			return value.Error(value.ErrRef)
		}
		norm := coord.RangeRef{Start: rgExpr.Start.Ref, End: rgExpr.End.Ref}.Normalize()
		sh.Grid.RangeRect(norm, func(ref coord.CellRef, rec storage.CellRecord) bool {
			if props, has := sh.RowMeta[ref.Row]; has {
				if props.FilterHidden || (ignoreManualHidden && props.Hidden) {
					return true
				}
			}
			// Like Excel, skip cells that are themselves SUBTOTAL/AGGREGATE results, so a grand
			// total over a range with group subtotals does not count them twice.
			if rec.FormulaID != 0 && isSubtotalFormula(sh.FormulaByID(rec.FormulaID)) {
				return true
			}
			v := sh.Grid.RecordToValue(rec)
			if !v.IsEmpty() {
				nonEmpty++
				if v.Kind == value.KindNumber {
					nums = append(nums, v.Num)
				}
			}
			return true
		})
	}

	switch baseCode {
	case 1: // AVERAGE
		if len(nums) == 0 {
			return value.Error(value.ErrDiv0)
		}
		var s float64
		for _, n := range nums {
			s += n
		}
		return value.Number(s / float64(len(nums)))
	case 2: // COUNT
		return value.Number(float64(len(nums)))
	case 3: // COUNTA
		return value.Number(float64(nonEmpty))
	case 4: // MAX
		if len(nums) == 0 {
			return value.Number(0)
		}
		m := nums[0]
		for _, n := range nums[1:] {
			if n > m {
				m = n
			}
		}
		return value.Number(m)
	case 5: // MIN
		if len(nums) == 0 {
			return value.Number(0)
		}
		m := nums[0]
		for _, n := range nums[1:] {
			if n < m {
				m = n
			}
		}
		return value.Number(m)
	case 9: // SUM
		var s float64
		for _, n := range nums {
			s += n
		}
		return value.Number(s)
	default:
		return value.Error(value.ErrValue)
	}
}

func (e *Evaluator) evalIf(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 2 || len(args) > 3 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	condRes := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	if !condRes.IsArray {
		cond, errCode := funcs.ToBool(condRes.Scalar)
		if errCode != value.ErrNone {
			return Result{Scalar: value.Error(errCode)}
		}
		if cond {
			if args[1] == nil {
				return Result{Scalar: value.Number(0)}
			}
			return e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
		}
		if len(args) == 2 || args[2] == nil {
			return Result{Scalar: value.Bool(false)}
		}
		return e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1)
	}

	trueRes := Result{Scalar: value.Number(0)}
	if args[1] != nil {
		trueRes = e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
	}
	falseRes := Result{Scalar: value.Bool(false)}
	if len(args) == 3 && args[2] != nil {
		falseRes = e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1)
	}

	condMat := toMatrix(condRes)
	trueMat := toMatrix(trueRes)
	falseMat := toMatrix(falseRes)

	rows := max(condMat.Rows, max(trueMat.Rows, falseMat.Rows))
	cols := max(condMat.Cols, max(trueMat.Cols, falseMat.Cols))
	if rows <= 0 || cols <= 0 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	if rows > MaxRangeCells || cols > MaxRangeCells || rows*cols > MaxRangeCells {
		return Result{Scalar: value.Error(value.ErrNum)}
	}

	out := make([]value.Value, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			cv := broadcastAt(condMat, r, c)
			if cv.IsError() {
				out[idx] = cv
				continue
			}
			cond, errCode := funcs.ToBool(cv)
			if errCode != value.ErrNone {
				out[idx] = value.Error(errCode)
				continue
			}
			if cond {
				out[idx] = broadcastAt(trueMat, r, c)
			} else {
				out[idx] = broadcastAt(falseMat, r, c)
			}
		}
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: rows, Cols: cols, Data: out}}
}

func (e *Evaluator) evalIfs(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 2 || len(args)%2 != 0 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	for i := 0; i < len(args); i += 2 {
		cond, errCode := funcs.ToBool(e.evalWithScope(wb, sheetID, currentRef, args[i], scope, depth+1).AsScalar())
		if errCode != value.ErrNone {
			return Result{Scalar: value.Error(errCode)}
		}
		if cond {
			return e.evalWithScope(wb, sheetID, currentRef, args[i+1], scope, depth+1)
		}
	}
	return Result{Scalar: value.Error(value.ErrNA)}
}

func (e *Evaluator) evalIfError(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	naOnly bool,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) != 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	r := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	if r.IsArray || !r.Scalar.IsError() {
		return r
	}
	if naOnly && r.Scalar.Err != value.ErrNA {
		return r
	}
	return e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
}

func (e *Evaluator) evalSwitch(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 3 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	target := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar()
	if target.IsError() {
		return Result{Scalar: target}
	}
	i := 1
	for i+1 < len(args) {
		cand := e.evalWithScope(wb, sheetID, currentRef, args[i], scope, depth+1).AsScalar()
		if !cand.IsError() && funcs.Compare(target, cand) == 0 {
			return e.evalWithScope(wb, sheetID, currentRef, args[i+1], scope, depth+1)
		}
		i += 2
	}
	if i < len(args) {
		return e.evalWithScope(wb, sheetID, currentRef, args[i], scope, depth+1)
	}
	return Result{Scalar: value.Error(value.ErrNA)}
}

func (e *Evaluator) evalIsFormula(wb *workbook.Workbook, sheetID string, args []ast.Expr) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	refExpr, ok := args[0].(*ast.CellRefExpr)
	if !ok {
		return value.Error(value.ErrValue)
	}
	sh, ok := resolveSheet(wb, sheetID, refExpr.Ref.Sheet)
	if !ok {
		return value.Error(value.ErrRef)
	}
	return value.Bool(sh.Grid.GetRecord(refExpr.Ref.Ref).FormulaID != 0)
}

func (e *Evaluator) evalFormulaText(wb *workbook.Workbook, sheetID string, args []ast.Expr) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	refExpr, ok := args[0].(*ast.CellRefExpr)
	if !ok {
		return value.Error(value.ErrNA)
	}
	sh, ok := resolveSheet(wb, sheetID, refExpr.Ref.Sheet)
	if !ok {
		return value.Error(value.ErrRef)
	}
	rec := sh.Grid.GetRecord(refExpr.Ref.Ref)
	if rec.FormulaID == 0 {
		return value.Error(value.ErrNA)
	}
	return value.String(sh.FormulaByID(rec.FormulaID))
}

func (e *Evaluator) evalSheetNum(wb *workbook.Workbook, sheetID string, args []ast.Expr) value.Value {
	targetID := sheetID
	if len(args) == 1 && args[0] != nil {
		if ref, ok := args[0].(*ast.CellRefExpr); ok && ref.Ref.Sheet != "" {
			if sh, err := wb.SheetByName(ref.Ref.Sheet); err == nil {
				targetID = sh.ID
			} else {
				return value.Error(value.ErrRef)
			}
		}
	}
	for i, sh := range wb.Sheets {
		if sh.ID == targetID {
			return value.Number(float64(i + 1))
		}
	}
	return value.Error(value.ErrNA)
}

func materialize3D(wb *workbook.Workbook, ref3d *ast.Ref3DExpr) (funcs.Matrix, value.ErrorCode) {
	startIdx, endIdx := -1, -1
	for i, sh := range wb.Sheets {
		if strings.EqualFold(sh.Name, ref3d.StartSheet) {
			startIdx = i
		}
		if strings.EqualFold(sh.Name, ref3d.EndSheet) {
			endIdx = i
		}
	}
	if startIdx < 0 || endIdx < 0 {
		return funcs.Matrix{}, value.ErrRef
	}
	if startIdx > endIdx {
		startIdx, endIdx = endIdx, startIdx
	}
	var all []value.Value
	norm := ref3d.Range.Normalize()
	for idx := startIdx; idx <= endIdx; idx++ {
		sh := wb.Sheets[idx]
		for r := norm.Start.Row; r <= norm.End.Row; r++ {
			for c := norm.Start.Col; c <= norm.End.Col; c++ {
				all = append(all, sh.ValueAt(coord.CellRef{Row: r, Col: c}))
			}
		}
	}
	return funcs.Matrix{Rows: len(all), Cols: 1, Data: all}, value.ErrNone
}

func resolveSheet(wb *workbook.Workbook, currentSheetID, name string) (*workbook.Sheet, bool) {
	if name == "" {
		sh, err := wb.SheetByID(currentSheetID)
		return sh, err == nil
	}
	sh, err := wb.SheetByName(name)
	return sh, err == nil
}

func materializeRange(wb *workbook.Workbook, currentSheetID string, rgExpr *ast.RangeExpr) (funcs.Matrix, value.ErrorCode) {
	sh, ok := resolveSheet(wb, currentSheetID, rgExpr.Sheet)
	if !ok {
		return funcs.Matrix{}, value.ErrRef
	}
	norm := coord.RangeRef{Start: rgExpr.Start.Ref, End: rgExpr.End.Ref}.Normalize()
	mat, errCode := materializeCoords(sh, norm)
	if errCode != value.ErrNone {
		return mat, errCode
	}
	if rgExpr.TrimMode != 0 {
		mat = trimRangeMatrix(mat, rgExpr.TrimMode)
	}
	return mat, value.ErrNone
}

func evalStructuredRef(wb *workbook.Workbook, currentSheetID string, currentRef coord.CellRef, ref *ast.StructuredRefExpr) Result {
	sh, tbl, ok := findTableForRef(wb, currentSheetID, currentRef, ref.TableName)
	if !ok {
		return Result{Scalar: value.Error(value.ErrRef)}
	}
	rg := tbl.Range.Normalize()
	headerRow := rg.Start.Row
	dataStart := rg.Start.Row
	if tbl.HasHeaderRow {
		dataStart = rg.Start.Row + 1
	}
	dataEnd := rg.End.Row
	if tbl.HasTotalRow {
		dataEnd = rg.End.Row - 1
	}

	c1, c2 := rg.Start.Col, rg.End.Col
	if ref.Column != "" {
		col, found := findTableColumn(sh, rg, headerRow, ref.Column)
		if !found {
			return Result{Scalar: value.Error(value.ErrRef)}
		}
		c1, c2 = col, col
	}

	if ref.ThisRow {
		if currentRef.Row < rg.Start.Row || currentRef.Row > rg.End.Row {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		if c1 == c2 {
			return Result{Scalar: sh.ValueAt(coord.CellRef{Row: currentRef.Row, Col: c1})}
		}
		mat, errCode := materializeCoords(sh, coord.RangeRef{
			Start: coord.CellRef{Row: currentRef.Row, Col: c1},
			End:   coord.CellRef{Row: currentRef.Row, Col: c2},
		})
		if errCode != value.ErrNone {
			return Result{Scalar: value.Error(errCode)}
		}
		return Result{IsArray: true, Array: mat}
	}

	var r1, r2 int32
	switch strings.ToUpper(ref.Section) {
	case "#HEADERS":
		if !tbl.HasHeaderRow {
			return Result{Scalar: value.Error(value.ErrRef)}
		}
		r1, r2 = headerRow, headerRow
	case "#TOTALS":
		if !tbl.HasTotalRow {
			return Result{Scalar: value.Error(value.ErrRef)}
		}
		r1, r2 = rg.End.Row, rg.End.Row
	case "#ALL":
		r1, r2 = rg.Start.Row, rg.End.Row
	default: // "" or "#DATA"
		r1, r2 = dataStart, dataEnd
	}
	if r1 > r2 {
		return Result{Scalar: value.Empty()}
	}
	if r1 == r2 && c1 == c2 {
		return Result{Scalar: sh.ValueAt(coord.CellRef{Row: r1, Col: c1})}
	}
	mat, errCode := materializeCoords(sh, coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: c1},
		End:   coord.CellRef{Row: r2, Col: c2},
	})
	if errCode != value.ErrNone {
		return Result{Scalar: value.Error(errCode)}
	}
	return Result{IsArray: true, Array: mat}
}

func findTableForRef(wb *workbook.Workbook, currentSheetID string, currentRef coord.CellRef, name string) (*workbook.Sheet, workbook.TableSpec, bool) {
	if name != "" {
		for _, sh := range wb.Sheets {
			for _, tbl := range sh.Tables {
				if strings.EqualFold(tbl.Name, name) {
					return sh, tbl, true
				}
			}
		}
		return nil, workbook.TableSpec{}, false
	}
	sh, err := wb.SheetByID(currentSheetID)
	if err != nil {
		return nil, workbook.TableSpec{}, false
	}
	for _, tbl := range sh.Tables {
		if tbl.Range.Normalize().Contains(currentRef) {
			return sh, tbl, true
		}
	}
	return nil, workbook.TableSpec{}, false
}

func findTableColumn(sh *workbook.Sheet, rg coord.RangeRef, headerRow int32, colName string) (int32, bool) {
	want := strings.TrimSpace(colName)
	for c := rg.Start.Col; c <= rg.End.Col; c++ {
		got := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: headerRow, Col: c}).DisplayString())
		if strings.EqualFold(got, want) {
			return c, true
		}
	}
	return 0, false
}

func materializeCoords(sh *workbook.Sheet, norm coord.RangeRef) (funcs.Matrix, value.ErrorCode) {
	if !norm.Valid() {
		return funcs.Matrix{}, value.ErrRef
	}
	// Clamp whole-column (A:D) and whole-row (1:10) ranges to UsedBounds so SUM(A:A) / VLOOKUP(x, A:D, 3, 0)
	// executes in microseconds instead of allocating millions of blank cells!
	if norm.End.Row == coord.MaxRows-1 || norm.End.Col == coord.MaxCols-1 {
		bounds, ok := sh.Grid.UsedBounds()
		if !ok {
			return funcs.Matrix{Sheet: sh.ID, Range: norm, Rows: 1, Cols: 1, Data: []value.Value{value.Empty()}}, value.ErrNone
		}
		if norm.End.Row == coord.MaxRows-1 {
			norm.End.Row = max(norm.Start.Row, bounds.End.Row)
		}
		if norm.End.Col == coord.MaxCols-1 {
			norm.End.Col = max(norm.Start.Col, bounds.End.Col)
		}
	}
	area := norm.Area()
	if area > MaxRangeCells {
		return funcs.Matrix{}, value.ErrNum
	}
	rows := int(norm.End.Row - norm.Start.Row + 1)
	cols := int(norm.End.Col - norm.Start.Col + 1)
	data := make([]value.Value, int(area))
	sh.Grid.RangeRect(norm, func(ref coord.CellRef, rec storage.CellRecord) bool {
		r := int(ref.Row - norm.Start.Row)
		c := int(ref.Col - norm.Start.Col)
		data[r*cols+c] = sh.Grid.RecordToValue(rec)
		return true
	})
	return funcs.Matrix{Sheet: sh.ID, Range: norm, Rows: rows, Cols: cols, Data: data}, value.ErrNone
}

func toMatrix(r Result) funcs.Matrix {
	if r.IsArray {
		return r.Array
	}
	return funcs.Matrix{Rows: 1, Cols: 1, Data: []value.Value{r.Scalar}}
}

func broadcastAt(m funcs.Matrix, r, c int) value.Value {
	rr := r
	if m.Rows == 1 {
		rr = 0
	}
	cc := c
	if m.Cols == 1 {
		cc = 0
	}
	if rr >= m.Rows || cc >= m.Cols {
		return value.Error(value.ErrNA)
	}
	return m.At(rr, cc)
}

func resolveExprRange(wb *workbook.Workbook, sheetID string, expr ast.Expr) (*workbook.Sheet, coord.RangeRef, bool) {
	switch e := expr.(type) {
	case *ast.CellRefExpr:
		sh, ok := resolveSheet(wb, sheetID, e.Ref.Sheet)
		if !ok {
			return nil, coord.RangeRef{}, false
		}
		return sh, coord.RangeRef{Start: e.Ref.Ref, End: e.Ref.Ref}, true
	case *ast.RangeExpr:
		sh, ok := resolveSheet(wb, sheetID, e.Sheet)
		if !ok {
			return nil, coord.RangeRef{}, false
		}
		return sh, coord.RangeRef{Start: e.Start.Ref, End: e.End.Ref}.Normalize(), true
	case *ast.SpillRefExpr:
		sh, ok := resolveSheet(wb, sheetID, e.Ref.Sheet)
		if !ok {
			return nil, coord.RangeRef{}, false
		}
		if rg, has := sh.Spills[e.Ref.Ref]; has {
			return sh, rg.Normalize(), true
		}
		return sh, coord.RangeRef{Start: e.Ref.Ref, End: e.Ref.Ref}, true
	default:
		return nil, coord.RangeRef{}, false
	}
}

func evalRangeIntersection(wb *workbook.Workbook, sheetID string, left, right ast.Expr) Result {
	shL, rgL, okL := resolveExprRange(wb, sheetID, left)
	shR, rgR, okR := resolveExprRange(wb, sheetID, right)
	if !okL || !okR || shL.ID != shR.ID {
		return Result{Scalar: value.Error(value.ErrNull)}
	}
	r1 := max(rgL.Start.Row, rgR.Start.Row)
	r2 := min(rgL.End.Row, rgR.End.Row)
	c1 := max(rgL.Start.Col, rgR.Start.Col)
	c2 := min(rgL.End.Col, rgR.End.Col)
	if r1 > r2 || c1 > c2 {
		return Result{Scalar: value.Error(value.ErrNull)}
	}
	inter := coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: c1},
		End:   coord.CellRef{Row: r2, Col: c2},
	}
	if r1 == r2 && c1 == c2 {
		return Result{Scalar: shL.ValueAt(inter.Start)}
	}
	mat, errCode := materializeCoords(shL, inter)
	if errCode != value.ErrNone {
		return Result{Scalar: value.Error(errCode)}
	}
	return Result{IsArray: true, Array: mat}
}

// isSubtotalFormula reports whether a formula's result is a SUBTOTAL or AGGREGATE, which other
// SUBTOTALs ignore.
func isSubtotalFormula(src string) bool {
	u := strings.ToUpper(src)
	return strings.Contains(u, "SUBTOTAL(") || strings.Contains(u, "AGGREGATE(")
}
