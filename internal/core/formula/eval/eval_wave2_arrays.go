package eval

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func (e *Evaluator) evalWave2ArrayCall(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	name string,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) (Result, bool) {
	switch name {
	case "BYROW":
		return e.evalByRow(wb, sheetID, currentRef, args, scope, depth), true
	case "BYCOL":
		return e.evalByCol(wb, sheetID, currentRef, args, scope, depth), true
	case "MAKEARRAY":
		return e.evalMakeArray(wb, sheetID, currentRef, args, scope, depth), true
	case "ISOMITTED":
		return e.evalIsOmitted(args, scope), true
	case "TRIMRANGE":
		return e.evalTrimRange(wb, sheetID, currentRef, args, scope, depth), true
	case "GROUPBY":
		return e.evalGroupBy(wb, sheetID, currentRef, args, scope, depth), true
	case "PIVOTBY":
		return e.evalPivotBy(wb, sheetID, currentRef, args, scope, depth), true
	default:
		return Result{}, false
	}
}

// trimRangeMatrix trims leading/trailing blank rows and columns according to TrimMode:
// 1 = leading (.:), 2 = trailing (:.), 3 = both (.:.).
func trimRangeMatrix(mat funcs.Matrix, trimMode uint8) funcs.Matrix {
	if trimMode == 0 || trimMode > 3 {
		return mat
	}
	return trimMatrix(mat, int(trimMode), int(trimMode))
}

func trimMatrix(mat funcs.Matrix, trimRows, trimCols int) funcs.Matrix {
	emptyOne := func() funcs.Matrix {
		rg := coord.RangeRef{Start: mat.Range.Start, End: mat.Range.Start}
		return funcs.Matrix{Sheet: mat.Sheet, Range: rg, Rows: 1, Cols: 1, Data: []value.Value{value.Empty()}}
	}
	if mat.Rows <= 0 || mat.Cols <= 0 {
		return emptyOne()
	}

	rStart, rEnd := 0, mat.Rows-1
	cStart, cEnd := 0, mat.Cols-1

	isRowEmpty := func(r int) bool {
		base := r * mat.Cols
		for c := 0; c < mat.Cols; c++ {
			if !mat.Data[base+c].IsEmpty() {
				return false
			}
		}
		return true
	}
	if trimRows == 1 || trimRows == 3 {
		for rStart <= rEnd && isRowEmpty(rStart) {
			rStart++
		}
	}
	if trimRows == 2 || trimRows == 3 {
		for rEnd >= rStart && isRowEmpty(rEnd) {
			rEnd--
		}
	}
	if rStart > rEnd {
		return emptyOne()
	}

	isColEmpty := func(c int) bool {
		for r := rStart; r <= rEnd; r++ {
			if !mat.Data[r*mat.Cols+c].IsEmpty() {
				return false
			}
		}
		return true
	}
	if trimCols == 1 || trimCols == 3 {
		for cStart <= cEnd && isColEmpty(cStart) {
			cStart++
		}
	}
	if trimCols == 2 || trimCols == 3 {
		for cEnd >= cStart && isColEmpty(cEnd) {
			cEnd--
		}
	}
	if cStart > cEnd {
		return emptyOne()
	}

	if rStart == 0 && rEnd == mat.Rows-1 && cStart == 0 && cEnd == mat.Cols-1 {
		return mat
	}

	outRows := rEnd - rStart + 1
	outCols := cEnd - cStart + 1
	outData := make([]value.Value, outRows*outCols)
	for r := 0; r < outRows; r++ {
		srcBase := (rStart + r) * mat.Cols
		dstBase := r * outCols
		for c := 0; c < outCols; c++ {
			outData[dstBase+c] = mat.Data[srcBase+cStart+c]
		}
	}
	var outRange coord.RangeRef
	if mat.Sheet != "" {
		outRange = coord.RangeRef{
			Start: coord.CellRef{Row: mat.Range.Start.Row + int32(rStart), Col: mat.Range.Start.Col + int32(cStart)},
			End:   coord.CellRef{Row: mat.Range.Start.Row + int32(rEnd), Col: mat.Range.Start.Col + int32(cEnd)},
		}
	}
	return funcs.Matrix{
		Sheet: mat.Sheet,
		Range: outRange,
		Rows:  outRows,
		Cols:  outCols,
		Data:  outData,
	}
}

// wave2Callable represents either a LAMBDA closure or an eta-reduced built-in function name.
type wave2Callable struct {
	lambda  *LambdaVal
	etaName string
}

func (c wave2Callable) isTwoArg() bool {
	if c.lambda != nil {
		return len(c.lambda.Params) == 2
	}
	return c.etaName == "PERCENTOF"
}

func (e *Evaluator) resolveCallable(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	expr ast.Expr,
	scope map[string]Result,
	depth int,
) (wave2Callable, value.ErrorCode) {
	for {
		p, ok := expr.(*ast.ParenExpr)
		if !ok {
			break
		}
		expr = p.Inner
	}
	if expr == nil {
		return wave2Callable{}, value.ErrValue
	}
	if nr, ok := expr.(*ast.NameRefExpr); ok {
		upper := strings.ToUpper(nr.Name)
		if scope != nil {
			if bound, found := scope[upper]; found && bound.Lambda != nil {
				return wave2Callable{lambda: bound.Lambda}, value.ErrNone
			}
		}
		if refersTo, found := wb.ResolveName(nr.Name); found {
			if parsed, err := parser.Parse(refersTo); err == nil {
				defRes := e.evalWithScope(wb, sheetID, currentRef, parsed, scope, depth+1)
				if defRes.Lambda != nil {
					return wave2Callable{lambda: defRes.Lambda}, value.ErrNone
				}
			}
		}
		en := funcs.ResolveAlias(nr.Name)
		if _, found := e.Registry.Lookup(en); found {
			return wave2Callable{etaName: en}, value.ErrNone
		}
		if _, found := e.Registry.LookupArray(en); found {
			return wave2Callable{etaName: en}, value.ErrNone
		}
		return wave2Callable{}, value.ErrName
	}

	res := e.evalWithScope(wb, sheetID, currentRef, expr, scope, depth+1)
	if res.Lambda != nil {
		return wave2Callable{lambda: res.Lambda}, value.ErrNone
	}
	if !res.IsArray && res.Scalar.IsError() {
		return wave2Callable{}, res.Scalar.Err
	}
	return wave2Callable{}, value.ErrValue
}

func (e *Evaluator) invokeCallableMatrix1(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	fn wave2Callable,
	arg funcs.Matrix,
	depth int,
) Result {
	if fn.lambda != nil {
		if len(fn.lambda.Params) != 1 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		return e.invokeLambdaValues(wb, sheetID, currentRef, fn.lambda, []Result{{IsArray: true, Array: arg}}, depth+1)
	}
	return e.invokeEtaArgs(sheetID, currentRef, fn.etaName, []funcs.Arg{{IsRange: true, Matrix: arg}})
}

func (e *Evaluator) invokeCallableMatrix2(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	fn wave2Callable,
	arg1, arg2 funcs.Matrix,
	depth int,
) Result {
	if fn.lambda != nil {
		if len(fn.lambda.Params) != 2 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		return e.invokeLambdaValues(wb, sheetID, currentRef, fn.lambda, []Result{
			{IsArray: true, Array: arg1},
			{IsArray: true, Array: arg2},
		}, depth+1)
	}
	return e.invokeEtaArgs(sheetID, currentRef, fn.etaName, []funcs.Arg{
		{IsRange: true, Matrix: arg1},
		{IsRange: true, Matrix: arg2},
	})
}

func (e *Evaluator) invokeEtaArgs(sheetID string, currentRef coord.CellRef, etaName string, fnArgs []funcs.Arg) Result {
	ctx := funcs.Context{
		SheetID:    sheetID,
		CurrentRef: currentRef,
		Now:        e.Now,
	}
	if arrFn, ok := e.Registry.LookupArray(etaName); ok {
		mat, errC := arrFn(ctx, fnArgs)
		if errC != value.ErrNone {
			return Result{Scalar: value.Error(errC)}
		}
		if mat.Rows == 1 && mat.Cols == 1 {
			return Result{Scalar: mat.At(0, 0)}
		}
		return Result{IsArray: true, Array: mat}
	}
	if scalarFn, ok := e.Registry.Lookup(etaName); ok {
		return Result{Scalar: scalarFn(ctx, fnArgs)}
	}
	return Result{Scalar: value.Error(value.ErrName)}
}

func requireScalarResult(res Result) (value.Value, value.ErrorCode) {
	if res.Lambda != nil {
		return value.Value{}, value.ErrCalc
	}
	if res.IsArray && (res.Array.Rows > 1 || res.Array.Cols > 1) {
		return value.Value{}, value.ErrCalc
	}
	return res.AsScalar(), value.ErrNone
}

// --- BYROW ---

func (e *Evaluator) evalByRow(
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
	fn, errC := e.resolveCallable(wb, sheetID, currentRef, args[1], scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if fn.lambda != nil && len(fn.lambda.Params) != 1 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	mat := toMatrix(arrRes)
	out := make([]value.Value, mat.Rows)
	for r := 0; r < mat.Rows; r++ {
		rowData := make([]value.Value, mat.Cols)
		copy(rowData, mat.Data[r*mat.Cols:(r+1)*mat.Cols])
		rowMat := funcs.Matrix{Rows: 1, Cols: mat.Cols, Data: rowData}
		res := e.invokeCallableMatrix1(wb, sheetID, currentRef, fn, rowMat, depth)
		sv, calcErr := requireScalarResult(res)
		if calcErr != value.ErrNone {
			return Result{Scalar: value.Error(calcErr)}
		}
		out[r] = sv
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: mat.Rows, Cols: 1, Data: out}}
}

// --- BYCOL ---

func (e *Evaluator) evalByCol(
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
	fn, errC := e.resolveCallable(wb, sheetID, currentRef, args[1], scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if fn.lambda != nil && len(fn.lambda.Params) != 1 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	mat := toMatrix(arrRes)
	out := make([]value.Value, mat.Cols)
	for c := 0; c < mat.Cols; c++ {
		colData := make([]value.Value, mat.Rows)
		for r := 0; r < mat.Rows; r++ {
			colData[r] = mat.Data[r*mat.Cols+c]
		}
		colMat := funcs.Matrix{Rows: mat.Rows, Cols: 1, Data: colData}
		res := e.invokeCallableMatrix1(wb, sheetID, currentRef, fn, colMat, depth)
		sv, calcErr := requireScalarResult(res)
		if calcErr != value.ErrNone {
			return Result{Scalar: value.Error(calcErr)}
		}
		out[c] = sv
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: 1, Cols: mat.Cols, Data: out}}
}

// --- MAKEARRAY ---

func (e *Evaluator) evalMakeArray(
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
	rVal := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar()
	cVal := e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1).AsScalar()
	rf, e1 := funcs.ToNumber(rVal)
	if e1 != value.ErrNone {
		return Result{Scalar: value.Error(e1)}
	}
	cf, e2 := funcs.ToNumber(cVal)
	if e2 != value.ErrNone {
		return Result{Scalar: value.Error(e2)}
	}
	rows := int(math.Trunc(rf))
	cols := int(math.Trunc(cf))
	if rows < 1 || cols < 1 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	if rows > MaxRangeCells || cols > MaxRangeCells || int64(rows)*int64(cols) > MaxRangeCells {
		return Result{Scalar: value.Error(value.ErrNum)}
	}

	fn, errC := e.resolveCallable(wb, sheetID, currentRef, args[2], scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if fn.lambda != nil && len(fn.lambda.Params) != 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	out := make([]value.Value, rows*cols)
	for r := 1; r <= rows; r++ {
		rv := value.Number(float64(r))
		for c := 1; c <= cols; c++ {
			cv := value.Number(float64(c))
			var res Result
			if fn.lambda != nil {
				res = e.invokeLambdaValues(wb, sheetID, currentRef, fn.lambda, []Result{{Scalar: rv}, {Scalar: cv}}, depth+1)
			} else {
				res = e.invokeEtaArgs(sheetID, currentRef, fn.etaName, []funcs.Arg{{Scalar: rv}, {Scalar: cv}})
			}
			sv, calcErr := requireScalarResult(res)
			if calcErr != value.ErrNone {
				return Result{Scalar: value.Error(calcErr)}
			}
			out[(r-1)*cols+(c-1)] = sv
		}
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: rows, Cols: cols, Data: out}}
}

// --- ISOMITTED ---

func (e *Evaluator) evalIsOmitted(args []ast.Expr, scope map[string]Result) Result {
	if len(args) != 1 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	arg := args[0]
	for {
		p, ok := arg.(*ast.ParenExpr)
		if !ok {
			break
		}
		arg = p.Inner
	}
	if arg == nil {
		return Result{Scalar: value.Bool(true)}
	}
	if nr, ok := arg.(*ast.NameRefExpr); ok && scope != nil {
		if bound, found := scope[strings.ToUpper(nr.Name)]; found {
			return Result{Scalar: value.Bool(bound.Omitted)}
		}
	}
	return Result{Scalar: value.Bool(false)}
}

// --- TRIMRANGE ---

func (e *Evaluator) evalTrimRange(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 1 || len(args) > 3 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	arrRes := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	if !arrRes.IsArray && arrRes.Scalar.IsError() {
		return arrRes
	}
	trimRows := 3
	if len(args) >= 2 && args[1] != nil {
		f, errC := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1).AsScalar())
		if errC != value.ErrNone {
			return Result{Scalar: value.Error(errC)}
		}
		trimRows = int(math.Trunc(f))
		if trimRows < 0 || trimRows > 3 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
	}
	trimCols := 3
	if len(args) == 3 && args[2] != nil {
		f, errC := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1).AsScalar())
		if errC != value.ErrNone {
			return Result{Scalar: value.Error(errC)}
		}
		trimCols = int(math.Trunc(f))
		if trimCols < 0 || trimCols > 3 {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
	}
	out := trimMatrix(toMatrix(arrRes), trimRows, trimCols)
	if out.Rows == 1 && out.Cols == 1 {
		return Result{Scalar: out.At(0, 0)}
	}
	return Result{IsArray: true, Array: out}
}

// --- Shared GROUPBY / PIVOTBY Helpers ---

func resolveHeaderMode(values funcs.Matrix, argProvided bool, headerArg int) (hasHeaders, showHeaders bool, errCode value.ErrorCode) {
	if !argProvided {
		// Excel auto-detect: treat row 0 as headers if row 0 of values is text and row 1 is not text.
		if values.Rows >= 2 {
			firstText := false
			secondNonText := false
			for c := 0; c < values.Cols; c++ {
				v0 := values.At(0, c)
				v1 := values.At(1, c)
				if v0.Kind == value.KindString {
					firstText = true
					if v1.Kind != value.KindString {
						secondNonText = true
					}
				}
			}
			if firstText && secondNonText {
				return true, false, value.ErrNone
			}
		}
		return false, false, value.ErrNone
	}
	switch headerArg {
	case 0:
		return false, false, value.ErrNone
	case 1:
		return true, false, value.ErrNone
	case 2:
		return false, true, value.ErrNone
	case 3:
		return true, true, value.ErrNone
	default:
		return false, false, value.ErrValue
	}
}

func (e *Evaluator) evalOptionalInt(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	idx int,
	defaultVal int,
	scope map[string]Result,
	depth int,
) (int, bool, value.ErrorCode) {
	if idx >= len(args) || args[idx] == nil {
		return defaultVal, false, value.ErrNone
	}
	v := e.evalWithScope(wb, sheetID, currentRef, args[idx], scope, depth+1).AsScalar()
	if v.IsEmpty() {
		return defaultVal, false, value.ErrNone
	}
	f, errC := funcs.ToNumber(v)
	if errC != value.ErrNone {
		return 0, true, errC
	}
	return int(math.Trunc(f)), true, value.ErrNone
}

func (e *Evaluator) evalSortOrder(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	idx int,
	maxCol int,
	scope map[string]Result,
	depth int,
) ([]int, value.ErrorCode) {
	if idx >= len(args) || args[idx] == nil {
		return nil, value.ErrNone
	}
	res := e.evalWithScope(wb, sheetID, currentRef, args[idx], scope, depth+1)
	if !res.IsArray && res.Scalar.IsEmpty() {
		return nil, value.ErrNone
	}
	mat := toMatrix(res)
	out := make([]int, 0, len(mat.Data))
	for _, v := range mat.Data {
		f, errC := funcs.ToNumber(v)
		if errC != value.ErrNone {
			return nil, errC
		}
		n := int(math.Trunc(f))
		if n == 0 || n > maxCol || -n > maxCol {
			return nil, value.ErrValue
		}
		out = append(out, n)
	}
	return out, value.ErrNone
}

func (e *Evaluator) evalFilterRows(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	idx int,
	totalRows int,
	startRow int,
	scope map[string]Result,
	depth int,
) ([]int, value.ErrorCode) {
	if idx >= len(args) || args[idx] == nil {
		rows := make([]int, 0, max(0, totalRows-startRow))
		for r := startRow; r < totalRows; r++ {
			rows = append(rows, r)
		}
		return rows, value.ErrNone
	}
	fRes := e.evalWithScope(wb, sheetID, currentRef, args[idx], scope, depth+1)
	if !fRes.IsArray && fRes.Scalar.IsError() {
		return nil, fRes.Scalar.Err
	}
	fMat := toMatrix(fRes)
	if fMat.Rows != totalRows || fMat.Cols != 1 {
		return nil, value.ErrValue
	}
	rows := make([]int, 0, max(0, totalRows-startRow))
	for r := startRow; r < totalRows; r++ {
		keep, errC := funcs.ToBool(fMat.At(r, 0))
		if errC != value.ErrNone {
			return nil, errC
		}
		if keep {
			rows = append(rows, r)
		}
	}
	return rows, value.ErrNone
}

func canonicalValKey(v value.Value) string {
	switch v.Kind {
	case value.KindEmpty:
		return "E"
	case value.KindNumber:
		return "N:" + strconv.FormatFloat(v.Num, 'g', 15, 64)
	case value.KindString:
		return "S:" + strings.ToLower(v.Str)
	case value.KindBool:
		if v.Bool {
			return "B:1"
		}
		return "B:0"
	case value.KindError:
		return "X:" + strconv.Itoa(int(v.Err))
	default:
		return "U"
	}
}

// compareGroupVal provides a strict weak ordering for GROUPBY/PIVOTBY keys and aggregates:
// Number < String (case-insensitive) < Bool < Error < Empty.
func compareGroupVal(a, b value.Value) int {
	if a.Kind == b.Kind {
		switch a.Kind {
		case value.KindEmpty:
			return 0
		case value.KindError:
			if a.Err < b.Err {
				return -1
			}
			if a.Err > b.Err {
				return 1
			}
			return 0
		default:
			return funcs.Compare(a, b)
		}
	}
	rank := func(k value.Kind) int {
		switch k {
		case value.KindNumber:
			return 1
		case value.KindString:
			return 2
		case value.KindBool:
			return 3
		case value.KindError:
			return 4
		default: // KindEmpty sorts last
			return 5
		}
	}
	return rank(a.Kind) - rank(b.Kind)
}

func extractColVector(mat funcs.Matrix, rows []int, col int) funcs.Matrix {
	data := make([]value.Value, len(rows))
	for i, r := range rows {
		data[i] = mat.At(r, col)
	}
	return funcs.Matrix{Rows: len(rows), Cols: 1, Data: data}
}

func (e *Evaluator) evalAggValue(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	fn wave2Callable,
	values funcs.Matrix,
	subsetRows []int,
	denomRows []int,
	valCol int,
	depth int,
) (value.Value, value.ErrorCode) {
	subMat := extractColVector(values, subsetRows, valCol)
	var res Result
	if fn.isTwoArg() {
		denMat := extractColVector(values, denomRows, valCol)
		res = e.invokeCallableMatrix2(wb, sheetID, currentRef, fn, subMat, denMat, depth)
	} else {
		res = e.invokeCallableMatrix1(wb, sheetID, currentRef, fn, subMat, depth)
	}
	return requireScalarResult(res)
}

func makeFieldHeaders(mat funcs.Matrix, prefix string, hasHeaders bool) []value.Value {
	headers := make([]value.Value, mat.Cols)
	for c := 0; c < mat.Cols; c++ {
		if hasHeaders {
			headers[c] = mat.At(0, c)
		} else {
			headers[c] = value.String(fmt.Sprintf("%s %d", prefix, c+1))
		}
	}
	return headers
}

// --- GROUPBY ---

type groupTreeNode struct {
	key      value.Value
	keys     []value.Value // prefix keys from level 0..level
	rows     []int
	agg      []value.Value
	children []*groupTreeNode
	childMap map[string]*groupTreeNode
}

func (e *Evaluator) evalGroupBy(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 3 || len(args) > 8 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	rowFieldsRes := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
	if !rowFieldsRes.IsArray && rowFieldsRes.Scalar.IsError() {
		return rowFieldsRes
	}
	valuesRes := e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
	if !valuesRes.IsArray && valuesRes.Scalar.IsError() {
		return valuesRes
	}
	rowFields := toMatrix(rowFieldsRes)
	values := toMatrix(valuesRes)
	if rowFields.Rows != values.Rows || rowFields.Rows == 0 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	fn, errC := e.resolveCallable(wb, sheetID, currentRef, args[2], scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if fn.lambda != nil && len(fn.lambda.Params) != 1 && len(fn.lambda.Params) != 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	headerArg, hasHeaderArg, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 3, 0, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	hasHeaders, showHeaders, errC := resolveHeaderMode(values, hasHeaderArg, headerArg)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}

	totalDepth, _, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 4, 1, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if totalDepth < -2 || totalDepth > 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	K := rowFields.Cols
	V := values.Cols
	if (totalDepth == 2 || totalDepth == -2) && K < 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	sortOrder, errC := e.evalSortOrder(wb, sheetID, currentRef, args, 5, K+V, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}

	startRow := 0
	if hasHeaders {
		startRow = 1
	}
	filteredRows, errC := e.evalFilterRows(wb, sheetID, currentRef, args, 6, rowFields.Rows, startRow, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if len(filteredRows) == 0 {
		return Result{Scalar: value.Error(value.ErrCalc)}
	}

	fieldRel, _, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 7, 0, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if fieldRel != 0 && fieldRel != 1 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	if fieldRel == 1 && (totalDepth == 2 || totalDepth == -2) {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	// Build hierarchical grouping tree over levels 0..K-1.
	root := &groupTreeNode{
		rows:     filteredRows,
		childMap: make(map[string]*groupTreeNode),
	}
	for _, r := range filteredRows {
		cur := root
		for level := 0; level < K; level++ {
			kv := rowFields.At(r, level)
			ck := canonicalValKey(kv)
			child, ok := cur.childMap[ck]
			if !ok {
				prefix := make([]value.Value, level+1)
				copy(prefix, cur.keys)
				prefix[level] = kv
				child = &groupTreeNode{
					key:      kv,
					keys:     prefix,
					childMap: make(map[string]*groupTreeNode),
				}
				cur.childMap[ck] = child
				cur.children = append(cur.children, child)
			}
			child.rows = append(child.rows, r)
			cur = child
		}
	}

	// Compute aggregates on nodes that need them (all leaves, plus internal nodes when needed for sorting or subtotals).
	var computeNodeAgg func(n *groupTreeNode) value.ErrorCode
	computeNodeAgg = func(n *groupTreeNode) value.ErrorCode {
		n.agg = make([]value.Value, V)
		for v := 0; v < V; v++ {
			val, calcErr := e.evalAggValue(wb, sheetID, currentRef, fn, values, n.rows, filteredRows, v, depth)
			if calcErr != value.ErrNone {
				return calcErr
			}
			n.agg[v] = val
		}
		for _, ch := range n.children {
			if err := computeNodeAgg(ch); err != value.ErrNone {
				return err
			}
		}
		return value.ErrNone
	}
	if err := computeNodeAgg(root); err != value.ErrNone {
		return Result{Scalar: value.Error(err)}
	}

	outCols := K + V
	var outRows [][]value.Value

	// Optional header row.
	if showHeaders {
		hdr := make([]value.Value, outCols)
		rHdrs := makeFieldHeaders(rowFields, "Row Field", hasHeaders)
		vHdrs := makeFieldHeaders(values, "Value", hasHeaders)
		copy(hdr[:K], rHdrs)
		copy(hdr[K:], vHdrs)
		outRows = append(outRows, hdr)
	}

	makeGrandTotalRow := func() []value.Value {
		row := make([]value.Value, outCols)
		row[0] = value.String("Total")
		for c := 1; c < K; c++ {
			row[c] = value.Empty()
		}
		copy(row[K:], root.agg)
		return row
	}

	if totalDepth < 0 {
		outRows = append(outRows, makeGrandTotalRow())
	}

	if fieldRel == 1 {
		// Flat table sorting across all leaf nodes.
		var leaves []*groupTreeNode
		var collectLeaves func(n *groupTreeNode, level int)
		collectLeaves = func(n *groupTreeNode, level int) {
			if level == K {
				leaves = append(leaves, n)
				return
			}
			for _, ch := range n.children {
				collectLeaves(ch, level+1)
			}
		}
		collectLeaves(root, 0)

		effectiveSort := sortOrder
		if len(effectiveSort) == 0 {
			effectiveSort = make([]int, K)
			for i := 0; i < K; i++ {
				effectiveSort[i] = i + 1
			}
		}
		sort.SliceStable(leaves, func(i, j int) bool {
			return compareLeafNodes(leaves[i], leaves[j], K, effectiveSort) < 0
		})
		for _, lf := range leaves {
			row := make([]value.Value, outCols)
			copy(row[:K], lf.keys)
			copy(row[K:], lf.agg)
			outRows = append(outRows, row)
		}
	} else {
		// Hierarchical sorting and optional subtotals.
		var sortTree func(n *groupTreeNode, level int)
		sortTree = func(n *groupTreeNode, level int) {
			if len(n.children) == 0 {
				return
			}
			sort.SliceStable(n.children, func(i, j int) bool {
				return compareTreeSiblings(n.children[i], n.children[j], level, K, sortOrder) < 0
			})
			for _, ch := range n.children {
				sortTree(ch, level+1)
			}
		}
		sortTree(root, 0)

		makeSubtotalRow := func(n *groupTreeNode) []value.Value {
			row := make([]value.Value, outCols)
			copy(row[:len(n.keys)], n.keys)
			for c := len(n.keys); c < K; c++ {
				row[c] = value.Empty()
			}
			copy(row[K:], n.agg)
			return row
		}

		var emitTree func(n *groupTreeNode, level int)
		emitTree = func(n *groupTreeNode, level int) {
			for _, ch := range n.children {
				if level == K-1 {
					row := make([]value.Value, outCols)
					copy(row[:K], ch.keys)
					copy(row[K:], ch.agg)
					outRows = append(outRows, row)
				} else {
					if totalDepth == -2 {
						outRows = append(outRows, makeSubtotalRow(ch))
					}
					emitTree(ch, level+1)
					if totalDepth == 2 {
						outRows = append(outRows, makeSubtotalRow(ch))
					}
				}
			}
		}
		emitTree(root, 0)
	}

	if totalDepth > 0 {
		outRows = append(outRows, makeGrandTotalRow())
	}

	return rowsToResult(outRows, outCols)
}

func compareLeafNodes(a, b *groupTreeNode, k int, sortOrder []int) int {
	for _, s := range sortOrder {
		col := s
		desc := false
		if col < 0 {
			col = -col
			desc = true
		}
		idx := col - 1
		var va, vb value.Value
		if idx < k {
			va, vb = a.keys[idx], b.keys[idx]
		} else {
			va, vb = a.agg[idx-k], b.agg[idx-k]
		}
		c := compareGroupVal(va, vb)
		if c != 0 {
			if desc {
				return -c
			}
			return c
		}
	}
	for i := 0; i < k; i++ {
		if c := compareGroupVal(a.keys[i], b.keys[i]); c != 0 {
			return c
		}
	}
	return 0
}

func compareTreeSiblings(a, b *groupTreeNode, level, k int, sortOrder []int) int {
	for _, s := range sortOrder {
		col := s
		desc := false
		if col < 0 {
			col = -col
			desc = true
		}
		idx := col - 1
		var c int
		switch {
		case idx == level:
			c = compareGroupVal(a.key, b.key)
		case idx >= k:
			c = compareGroupVal(a.agg[idx-k], b.agg[idx-k])
		default:
			continue
		}
		if c != 0 {
			if desc {
				return -c
			}
			return c
		}
	}
	return compareGroupVal(a.key, b.key)
}

// --- PIVOTBY ---

type pivotAxisKind uint8

const (
	pivotAxisLeaf pivotAxisKind = iota
	pivotAxisSubtotal
	pivotAxisGrandTotal
)

type pivotAxisEntry struct {
	kind       pivotAxisKind
	keys       []value.Value // length = fieldCols
	rows       []int
	parentRows []int
	rowSet     map[int]struct{}
}

func (e *Evaluator) evalPivotBy(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) Result {
	if len(args) < 4 || len(args) > 11 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	if args[0] == nil && args[1] == nil {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	valuesRes := e.evalWithScope(wb, sheetID, currentRef, args[2], scope, depth+1)
	if !valuesRes.IsArray && valuesRes.Scalar.IsError() {
		return valuesRes
	}
	values := toMatrix(valuesRes)
	if values.Rows == 0 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}
	totalRows := values.Rows
	V := values.Cols

	var rowFields funcs.Matrix
	K := 0
	if args[0] != nil {
		rfRes := e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1)
		if !rfRes.IsArray && rfRes.Scalar.IsError() {
			return rfRes
		}
		rowFields = toMatrix(rfRes)
		if rowFields.Rows != totalRows {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		K = rowFields.Cols
	}

	var colFields funcs.Matrix
	C := 0
	if args[1] != nil {
		cfRes := e.evalWithScope(wb, sheetID, currentRef, args[1], scope, depth+1)
		if !cfRes.IsArray && cfRes.Scalar.IsError() {
			return cfRes
		}
		colFields = toMatrix(cfRes)
		if colFields.Rows != totalRows {
			return Result{Scalar: value.Error(value.ErrValue)}
		}
		C = colFields.Cols
	}

	fn, errC := e.resolveCallable(wb, sheetID, currentRef, args[3], scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if fn.lambda != nil && len(fn.lambda.Params) != 1 && len(fn.lambda.Params) != 2 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	headerArg, hasHeaderArg, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 4, 0, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	hasHeaders, showHeaders, errC := resolveHeaderMode(values, hasHeaderArg, headerArg)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}

	defaultRowTotal := 1
	if K == 0 {
		defaultRowTotal = 0
	}
	rowTotalDepth, _, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 5, defaultRowTotal, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if rowTotalDepth < -2 || rowTotalDepth > 2 || ((rowTotalDepth == 2 || rowTotalDepth == -2) && K < 2) {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	rowSortOrder, errC := e.evalSortOrder(wb, sheetID, currentRef, args, 6, max(1, K+V), scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}

	defaultColTotal := 1
	if C == 0 {
		defaultColTotal = 0
	}
	colTotalDepth, _, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 7, defaultColTotal, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if colTotalDepth < -2 || colTotalDepth > 2 || ((colTotalDepth == 2 || colTotalDepth == -2) && C < 2) {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	colSortOrder, errC := e.evalSortOrder(wb, sheetID, currentRef, args, 8, max(1, C+V), scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}

	startRow := 0
	if hasHeaders {
		startRow = 1
	}
	filteredRows, errC := e.evalFilterRows(wb, sheetID, currentRef, args, 9, totalRows, startRow, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if len(filteredRows) == 0 {
		return Result{Scalar: value.Error(value.ErrCalc)}
	}

	relativeTo, _, errC := e.evalOptionalInt(wb, sheetID, currentRef, args, 10, 0, scope, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	if relativeTo < 0 || relativeTo > 4 {
		return Result{Scalar: value.Error(value.ErrValue)}
	}

	rowEntries, errC := e.buildPivotAxis(wb, sheetID, currentRef, rowFields, K, values, fn, filteredRows, rowTotalDepth, rowSortOrder, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}
	colEntries, errC := e.buildPivotAxis(wb, sheetID, currentRef, colFields, C, values, fn, filteredRows, colTotalDepth, colSortOrder, depth)
	if errC != value.ErrNone {
		return Result{Scalar: value.Error(errC)}
	}

	outCols := K + len(colEntries)*V
	var outRows [][]value.Value

	// Column-group key header rows (C rows).
	var colFieldHdrs []value.Value
	if C > 0 && showHeaders {
		colFieldHdrs = makeFieldHeaders(colFields, "Column Field", hasHeaders)
	}
	for level := 0; level < C; level++ {
		hdr := make([]value.Value, outCols)
		if showHeaders && K > 0 {
			hdr[K-1] = colFieldHdrs[level]
		}
		for ci, ce := range colEntries {
			base := K + ci*V
			if level < len(ce.keys) {
				hdr[base] = ce.keys[level]
			}
		}
		outRows = append(outRows, hdr)
	}

	// Row-field & value header row (shown when showHeaders is true, or when V > 1 and hasHeaders).
	if showHeaders || (V > 1 && hasHeaders) {
		hdr := make([]value.Value, outCols)
		if K > 0 && showHeaders {
			rHdrs := makeFieldHeaders(rowFields, "Row Field", hasHeaders)
			copy(hdr[:K], rHdrs)
		}
		vHdrs := makeFieldHeaders(values, "Value", hasHeaders)
		for ci := range colEntries {
			base := K + ci*V
			for v := 0; v < V; v++ {
				hdr[base+v] = vHdrs[v]
			}
		}
		outRows = append(outRows, hdr)
	}

	// Data, subtotal, and grand-total rows.
	for _, re := range rowEntries {
		row := make([]value.Value, outCols)
		for k := 0; k < K && k < len(re.keys); k++ {
			row[k] = re.keys[k]
		}
		for ci, ce := range colEntries {
			inter := intersectRows(re.rows, ce.rowSet)
			base := K + ci*V
			if len(inter) == 0 {
				continue
			}
			var denom []int
			if fn.isTwoArg() {
				switch relativeTo {
				case 0: // Column Totals
					denom = ce.rows
				case 1: // Row Totals
					denom = re.rows
				case 2: // Grand Total
					denom = filteredRows
				case 3: // Parent Col Total
					denom = intersectRows(re.rows, makeRowSet(ce.parentRows))
					if len(denom) == 0 {
						denom = filteredRows
					}
				case 4: // Parent Row Total
					denom = intersectRows(re.parentRows, ce.rowSet)
					if len(denom) == 0 {
						denom = filteredRows
					}
				}
			}
			for v := 0; v < V; v++ {
				val, calcErr := e.evalAggValue(wb, sheetID, currentRef, fn, values, inter, denom, v, depth)
				if calcErr != value.ErrNone {
					return Result{Scalar: value.Error(calcErr)}
				}
				row[base+v] = val
			}
		}
		outRows = append(outRows, row)
	}

	return rowsToResult(outRows, outCols)
}

func (e *Evaluator) buildPivotAxis(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	fields funcs.Matrix,
	fieldCount int,
	values funcs.Matrix,
	fn wave2Callable,
	filteredRows []int,
	totalDepth int,
	sortOrder []int,
	depth int,
) ([]pivotAxisEntry, value.ErrorCode) {
	if fieldCount == 0 {
		// Single aggregate bucket covering all filtered rows.
		return []pivotAxisEntry{{
			kind:       pivotAxisGrandTotal,
			rows:       filteredRows,
			parentRows: filteredRows,
			rowSet:     makeRowSet(filteredRows),
		}}, value.ErrNone
	}

	root := &groupTreeNode{
		rows:     filteredRows,
		childMap: make(map[string]*groupTreeNode),
	}
	for _, r := range filteredRows {
		cur := root
		for level := 0; level < fieldCount; level++ {
			kv := fields.At(r, level)
			ck := canonicalValKey(kv)
			child, ok := cur.childMap[ck]
			if !ok {
				prefix := make([]value.Value, level+1)
				copy(prefix, cur.keys)
				prefix[level] = kv
				child = &groupTreeNode{
					key:      kv,
					keys:     prefix,
					childMap: make(map[string]*groupTreeNode),
				}
				cur.childMap[ck] = child
				cur.children = append(cur.children, child)
			}
			child.rows = append(child.rows, r)
			cur = child
		}
	}

	V := values.Cols
	// Only compute axis-level aggregates if sortOrder references a value column.
	needsAgg := false
	for _, s := range sortOrder {
		col := s
		if col < 0 {
			col = -col
		}
		if col > fieldCount {
			needsAgg = true
			break
		}
	}
	if needsAgg {
		var computeAgg func(n *groupTreeNode) value.ErrorCode
		computeAgg = func(n *groupTreeNode) value.ErrorCode {
			n.agg = make([]value.Value, V)
			for v := 0; v < V; v++ {
				val, calcErr := e.evalAggValue(wb, sheetID, currentRef, fn, values, n.rows, filteredRows, v, depth)
				if calcErr != value.ErrNone {
					return calcErr
				}
				n.agg[v] = val
			}
			for _, ch := range n.children {
				if err := computeAgg(ch); err != value.ErrNone {
					return err
				}
			}
			return value.ErrNone
		}
		if err := computeAgg(root); err != value.ErrNone {
			return nil, err
		}
	}

	var sortTree func(n *groupTreeNode, level int)
	sortTree = func(n *groupTreeNode, level int) {
		if len(n.children) == 0 {
			return
		}
		sort.SliceStable(n.children, func(i, j int) bool {
			return compareTreeSiblings(n.children[i], n.children[j], level, fieldCount, sortOrder) < 0
		})
		for _, ch := range n.children {
			sortTree(ch, level+1)
		}
	}
	sortTree(root, 0)

	makeGrandTotal := func() pivotAxisEntry {
		keys := make([]value.Value, fieldCount)
		keys[0] = value.String("Total")
		return pivotAxisEntry{
			kind:       pivotAxisGrandTotal,
			keys:       keys,
			rows:       filteredRows,
			parentRows: filteredRows,
			rowSet:     makeRowSet(filteredRows),
		}
	}

	var entries []pivotAxisEntry
	if totalDepth < 0 {
		entries = append(entries, makeGrandTotal())
	}

	var emit func(n *groupTreeNode, parent *groupTreeNode, level int)
	emit = func(n *groupTreeNode, parent *groupTreeNode, level int) {
		for _, ch := range n.children {
			pRows := filteredRows
			if parent != nil && level > 0 {
				pRows = n.rows
			}
			if level == fieldCount-1 {
				keys := make([]value.Value, fieldCount)
				copy(keys, ch.keys)
				entries = append(entries, pivotAxisEntry{
					kind:       pivotAxisLeaf,
					keys:       keys,
					rows:       ch.rows,
					parentRows: pRows,
					rowSet:     makeRowSet(ch.rows),
				})
			} else {
				makeSub := func() pivotAxisEntry {
					keys := make([]value.Value, fieldCount)
					copy(keys, ch.keys)
					return pivotAxisEntry{
						kind:       pivotAxisSubtotal,
						keys:       keys,
						rows:       ch.rows,
						parentRows: pRows,
						rowSet:     makeRowSet(ch.rows),
					}
				}
				if totalDepth == -2 {
					entries = append(entries, makeSub())
				}
				emit(ch, n, level+1)
				if totalDepth == 2 {
					entries = append(entries, makeSub())
				}
			}
		}
	}
	emit(root, nil, 0)

	if totalDepth > 0 {
		entries = append(entries, makeGrandTotal())
	}

	return entries, value.ErrNone
}

func makeRowSet(rows []int) map[int]struct{} {
	s := make(map[int]struct{}, len(rows))
	for _, r := range rows {
		s[r] = struct{}{}
	}
	return s
}

func intersectRows(rows []int, set map[int]struct{}) []int {
	out := make([]int, 0, min(len(rows), len(set)))
	for _, r := range rows {
		if _, ok := set[r]; ok {
			out = append(out, r)
		}
	}
	return out
}

func rowsToResult(rows [][]value.Value, cols int) Result {
	if len(rows) == 0 || cols == 0 {
		return Result{Scalar: value.Error(value.ErrCalc)}
	}
	if len(rows) > MaxRangeCells || cols > MaxRangeCells || int64(len(rows))*int64(cols) > MaxRangeCells {
		return Result{Scalar: value.Error(value.ErrNum)}
	}
	data := make([]value.Value, len(rows)*cols)
	for r, row := range rows {
		copy(data[r*cols:(r+1)*cols], row)
	}
	if len(rows) == 1 && cols == 1 {
		return Result{Scalar: data[0]}
	}
	return Result{IsArray: true, Array: funcs.Matrix{Rows: len(rows), Cols: cols, Data: data}}
}
