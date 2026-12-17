package eval

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func (e *Evaluator) evalWave2InfoCall(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	name string,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) (Result, bool) {
	switch name {
	case "CELL":
		return Result{Scalar: e.evalCellInfo(wb, sheetID, currentRef, args, scope, depth)}, true
	case "INFO":
		return Result{Scalar: e.evalEnvInfo(wb, sheetID, currentRef, args, scope, depth)}, true
	case "ISREF":
		return Result{Scalar: e.evalIsRef(wb, sheetID, currentRef, args, scope, depth)}, true
	case "AREAS":
		return Result{Scalar: e.evalAreas(wb, sheetID, currentRef, args, scope, depth)}, true
	case "GETPIVOTDATA":
		return Result{Scalar: e.evalGetPivotData(wb, sheetID, currentRef, args, scope, depth)}, true
	default:
		return Result{}, false
	}
}

// resolveRefTarget resolves an AST expression that produces a cell or range reference into its
// target worksheet and normalized range (top-left cell is rg.Start).
func (e *Evaluator) resolveRefTarget(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	expr ast.Expr,
	scope map[string]Result,
	depth int,
) (*workbook.Sheet, coord.RangeRef, value.ErrorCode) {
	if expr == nil {
		return nil, coord.RangeRef{}, value.ErrValue
	}
	if depth > 64 {
		return nil, coord.RangeRef{}, value.ErrCycle
	}

	switch n := expr.(type) {
	case *ast.ParenExpr:
		return e.resolveRefTarget(wb, sheetID, currentRef, n.Inner, scope, depth+1)

	case *ast.CellRefExpr:
		sh, ok := resolveSheet(wb, sheetID, n.Ref.Sheet)
		if !ok || !n.Ref.Ref.Valid() {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		return sh, coord.RangeRef{Start: n.Ref.Ref, End: n.Ref.Ref}, value.ErrNone

	case *ast.RangeExpr:
		sh, ok := resolveSheet(wb, sheetID, n.Sheet)
		if !ok {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		norm := coord.RangeRef{Start: n.Start.Ref, End: n.End.Ref}.Normalize()
		if !norm.Valid() {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		return sh, norm, value.ErrNone

	case *ast.SpillRefExpr:
		sh, ok := resolveSheet(wb, sheetID, n.Ref.Sheet)
		if !ok || !n.Ref.Ref.Valid() {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		if rg, has := sh.Spills[n.Ref.Ref]; has {
			return sh, rg.Normalize(), value.ErrNone
		}
		return sh, coord.RangeRef{Start: n.Ref.Ref, End: n.Ref.Ref}, value.ErrNone

	case *ast.UnionExpr:
		if len(n.Parts) == 0 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		return e.resolveRefTarget(wb, sheetID, currentRef, n.Parts[0], scope, depth+1)

	case *ast.StructuredRefExpr:
		sh, rg, errCode := resolveStructuredRefRange(wb, sheetID, currentRef, n)
		return sh, rg, errCode

	case *ast.NameRefExpr:
		if refersTo, ok := wb.ResolveName(n.Name); ok {
			parsed, err := parser.Parse(refersTo)
			if err != nil {
				return nil, coord.RangeRef{}, value.ErrValue
			}
			return e.resolveRefTarget(wb, sheetID, currentRef, parsed, scope, depth+1)
		}
		return nil, coord.RangeRef{}, value.ErrName

	case *ast.BinaryExpr:
		if n.Op != " " {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		shL, rgL, e1 := e.resolveRefTarget(wb, sheetID, currentRef, n.Left, scope, depth+1)
		if e1 != value.ErrNone {
			return nil, coord.RangeRef{}, e1
		}
		shR, rgR, e2 := e.resolveRefTarget(wb, sheetID, currentRef, n.Right, scope, depth+1)
		if e2 != value.ErrNone {
			return nil, coord.RangeRef{}, e2
		}
		if shL.ID != shR.ID {
			return nil, coord.RangeRef{}, value.ErrNull
		}
		r1 := max(rgL.Start.Row, rgR.Start.Row)
		r2 := min(rgL.End.Row, rgR.End.Row)
		c1 := max(rgL.Start.Col, rgR.Start.Col)
		c2 := min(rgL.End.Col, rgR.End.Col)
		if r1 > r2 || c1 > c2 {
			return nil, coord.RangeRef{}, value.ErrNull
		}
		return shL, coord.RangeRef{
			Start: coord.CellRef{Row: r1, Col: c1},
			End:   coord.CellRef{Row: r2, Col: c2},
		}, value.ErrNone

	case *ast.CallExpr:
		return e.resolveCallRefTarget(wb, sheetID, currentRef, n, scope, depth+1)

	case *ast.ErrorLit:
		return nil, coord.RangeRef{}, n.Code

	default:
		return nil, coord.RangeRef{}, value.ErrValue
	}
}

func (e *Evaluator) resolveCallRefTarget(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	c *ast.CallExpr,
	scope map[string]Result,
	depth int,
) (*workbook.Sheet, coord.RangeRef, value.ErrorCode) {
	fnName := funcs.ResolveAlias(c.Name)
	switch fnName {
	case "INDIRECT":
		if len(c.Args) < 1 || len(c.Args) > 2 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		refStr, errCode := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, c.Args[0], scope, depth+1).AsScalar())
		if errCode != value.ErrNone {
			return nil, coord.RangeRef{}, errCode
		}
		parsed, err := parser.Parse("=" + refStr)
		if err != nil {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		return e.resolveRefTarget(wb, sheetID, currentRef, parsed, scope, depth+1)

	case "OFFSET":
		if len(c.Args) < 3 || len(c.Args) > 5 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		sh, baseRg, errCode := e.resolveRefTarget(wb, sheetID, currentRef, c.Args[0], scope, depth+1)
		if errCode != value.ErrNone {
			return nil, coord.RangeRef{}, errCode
		}
		dRowF, e1 := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[1], scope, depth+1).AsScalar())
		dColF, e2 := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[2], scope, depth+1).AsScalar())
		if e1 != value.ErrNone || e2 != value.ErrNone {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		h := baseRg.End.Row - baseRg.Start.Row + 1
		w := baseRg.End.Col - baseRg.Start.Col + 1
		if len(c.Args) >= 4 && c.Args[3] != nil {
			hf, errC := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[3], scope, depth+1).AsScalar())
			if errC != value.ErrNone || hf < 1 {
				return nil, coord.RangeRef{}, value.ErrValue
			}
			h = int32(math.Trunc(hf))
		}
		if len(c.Args) == 5 && c.Args[4] != nil {
			wf, errC := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[4], scope, depth+1).AsScalar())
			if errC != value.ErrNone || wf < 1 {
				return nil, coord.RangeRef{}, value.ErrValue
			}
			w = int32(math.Trunc(wf))
		}
		start := coord.CellRef{Row: baseRg.Start.Row + int32(math.Trunc(dRowF)), Col: baseRg.Start.Col + int32(math.Trunc(dColF))}
		end := coord.CellRef{Row: start.Row + h - 1, Col: start.Col + w - 1}
		if !start.Valid() || !end.Valid() {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		return sh, coord.RangeRef{Start: start, End: end}, value.ErrNone

	case "INDEX":
		if len(c.Args) < 2 || len(c.Args) > 3 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		sh, baseRg, errCode := e.resolveRefTarget(wb, sheetID, currentRef, c.Args[0], scope, depth+1)
		if errCode != value.ErrNone {
			return nil, coord.RangeRef{}, errCode
		}
		rows := int(baseRg.End.Row - baseRg.Start.Row + 1)
		cols := int(baseRg.End.Col - baseRg.Start.Col + 1)
		rowNum := 1
		if c.Args[1] != nil {
			rf, e1 := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[1], scope, depth+1).AsScalar())
			if e1 != value.ErrNone {
				return nil, coord.RangeRef{}, e1
			}
			rowNum = int(math.Trunc(rf))
		}
		colNum := 1
		if len(c.Args) == 3 && c.Args[2] != nil {
			cf, e2 := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[2], scope, depth+1).AsScalar())
			if e2 != value.ErrNone {
				return nil, coord.RangeRef{}, e2
			}
			colNum = int(math.Trunc(cf))
		}
		if rows == 1 && len(c.Args) == 2 {
			colNum = rowNum
			rowNum = 1
		}
		if rowNum < 0 || rowNum > rows || colNum < 0 || colNum > cols {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		r1, r2 := baseRg.Start.Row, baseRg.End.Row
		if rowNum > 0 {
			r1 = baseRg.Start.Row + int32(rowNum-1)
			r2 = r1
		}
		c1, c2 := baseRg.Start.Col, baseRg.End.Col
		if colNum > 0 {
			c1 = baseRg.Start.Col + int32(colNum-1)
			c2 = c1
		}
		return sh, coord.RangeRef{
			Start: coord.CellRef{Row: r1, Col: c1},
			End:   coord.CellRef{Row: r2, Col: c2},
		}, value.ErrNone

	case "IF":
		if len(c.Args) < 2 || len(c.Args) > 3 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		cond, errCode := funcs.ToBool(e.evalWithScope(wb, sheetID, currentRef, c.Args[0], scope, depth+1).AsScalar())
		if errCode != value.ErrNone {
			return nil, coord.RangeRef{}, errCode
		}
		if cond {
			return e.resolveRefTarget(wb, sheetID, currentRef, c.Args[1], scope, depth+1)
		}
		if len(c.Args) < 3 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		return e.resolveRefTarget(wb, sheetID, currentRef, c.Args[2], scope, depth+1)

	case "CHOOSE":
		if len(c.Args) < 2 {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		idxF, errCode := funcs.ToNumber(e.evalWithScope(wb, sheetID, currentRef, c.Args[0], scope, depth+1).AsScalar())
		if errCode != value.ErrNone {
			return nil, coord.RangeRef{}, errCode
		}
		idx := int(math.Trunc(idxF))
		if idx < 1 || idx >= len(c.Args) {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		return e.resolveRefTarget(wb, sheetID, currentRef, c.Args[idx], scope, depth+1)

	default:
		return nil, coord.RangeRef{}, value.ErrValue
	}
}

func resolveStructuredRefRange(
	wb *workbook.Workbook,
	currentSheetID string,
	currentRef coord.CellRef,
	ref *ast.StructuredRefExpr,
) (*workbook.Sheet, coord.RangeRef, value.ErrorCode) {
	sh, tbl, ok := findTableForRef(wb, currentSheetID, currentRef, ref.TableName)
	if !ok {
		return nil, coord.RangeRef{}, value.ErrRef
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
			return nil, coord.RangeRef{}, value.ErrRef
		}
		c1, c2 = col, col
	}

	if ref.ThisRow {
		if currentRef.Row < rg.Start.Row || currentRef.Row > rg.End.Row {
			return nil, coord.RangeRef{}, value.ErrValue
		}
		return sh, coord.RangeRef{
			Start: coord.CellRef{Row: currentRef.Row, Col: c1},
			End:   coord.CellRef{Row: currentRef.Row, Col: c2},
		}, value.ErrNone
	}

	var r1, r2 int32
	switch strings.ToUpper(ref.Section) {
	case "#HEADERS":
		if !tbl.HasHeaderRow {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		r1, r2 = headerRow, headerRow
	case "#TOTALS":
		if !tbl.HasTotalRow {
			return nil, coord.RangeRef{}, value.ErrRef
		}
		r1, r2 = rg.End.Row, rg.End.Row
	case "#ALL":
		r1, r2 = rg.Start.Row, rg.End.Row
	default:
		r1, r2 = dataStart, dataEnd
	}
	if r1 > r2 {
		return nil, coord.RangeRef{}, value.ErrRef
	}
	return sh, coord.RangeRef{
		Start: coord.CellRef{Row: r1, Col: c1},
		End:   coord.CellRef{Row: r2, Col: c2},
	}, value.ErrNone
}

// evalCellInfo implements Excel CELL(info_type, [reference]).
func (e *Evaluator) evalCellInfo(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	infoTypeRaw, errCode := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	infoType := strings.ToLower(strings.TrimSpace(infoTypeRaw))

	var targetSheet *workbook.Sheet
	var targetRef coord.CellRef
	if len(args) == 1 || args[1] == nil {
		sh, ok := resolveSheet(wb, sheetID, "")
		if !ok {
			return value.Error(value.ErrRef)
		}
		targetSheet = sh
		targetRef = currentRef
	} else {
		sh, rg, rc := e.resolveRefTarget(wb, sheetID, currentRef, args[1], scope, depth+1)
		if rc != value.ErrNone {
			return value.Error(rc)
		}
		targetSheet = sh
		targetRef = rg.Start
	}

	switch infoType {
	case "address":
		addr := fmt.Sprintf("$%s$%d", coord.ColToName(targetRef.Col), targetRef.Row+1)
		if targetSheet.ID != sheetID {
			escaped := strings.ReplaceAll(targetSheet.Name, "'", "''")
			addr = "'" + escaped + "'!" + addr
		}
		return value.String(addr)

	case "col":
		return value.Number(float64(targetRef.Col + 1))

	case "row":
		return value.Number(float64(targetRef.Row + 1))

	case "contents":
		v := targetSheet.ValueAt(targetRef)
		if v.IsEmpty() {
			return value.Number(0)
		}
		return v

	case "type":
		v := targetSheet.ValueAt(targetRef)
		switch v.Kind {
		case value.KindEmpty:
			return value.String("b")
		case value.KindString:
			return value.String("l")
		default:
			return value.String("v")
		}

	case "width":
		return value.Number(math.Round(targetSheet.ColWidth(targetRef.Col) / 8.0))

	case "format":
		numFmt := cellStyleOf(wb, targetSheet, targetRef).NumFmt
		return value.String(excelCellFormatCode(numFmt))

	case "filename":
		if wb.FilePath == "" {
			return value.String("")
		}
		dir := filepath.Dir(wb.FilePath)
		base := filepath.Base(wb.FilePath)
		if dir == "." || dir == "" {
			return value.String("[" + base + "]" + targetSheet.Name)
		}
		return value.String(filepath.Join(dir, "["+base+"]") + targetSheet.Name)

	case "sheetname":
		return value.String(targetSheet.Name)

	case "prefix":
		st := cellStyleOf(wb, targetSheet, targetRef)
		switch st.Align.Horizontal {
		case style.HAlignLeft:
			return value.String("'")
		case style.HAlignRight:
			return value.String(`"`)
		case style.HAlignCenter:
			return value.String("^")
		default:
			if targetSheet.ValueAt(targetRef).Kind == value.KindString {
				return value.String("'")
			}
			return value.String("")
		}

	case "protect":
		if targetSheet.UnlockedCells[targetRef] {
			return value.Number(0)
		}
		return value.Number(1)

	case "color":
		numFmt := cellStyleOf(wb, targetSheet, targetRef).NumFmt
		secs := splitNumFmtSections(numFmt)
		if len(secs) >= 2 && hasColorTag(secs[1]) {
			return value.Number(1)
		}
		return value.Number(0)

	case "parentheses":
		numFmt := cellStyleOf(wb, targetSheet, targetRef).NumFmt
		secs := splitNumFmtSections(numFmt)
		if len(secs) >= 1 && strings.Contains(stripQuoted(secs[0]), "(") {
			return value.Number(1)
		}
		return value.Number(0)

	default:
		return value.Error(value.ErrValue)
	}
}

func cellStyleOf(wb *workbook.Workbook, sh *workbook.Sheet, ref coord.CellRef) style.Style {
	if wb.Styles == nil {
		return style.Style{}
	}
	rec := sh.Grid.GetRecord(ref)
	return wb.Styles.Get(rec.StyleID)
}

func splitNumFmtSections(numFmt string) []string {
	var sections []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(numFmt); i++ {
		ch := numFmt[i]
		if ch == '\\' && !inQuote && i+1 < len(numFmt) {
			cur.WriteByte(ch)
			i++
			cur.WriteByte(numFmt[i])
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
		}
		if ch == ';' && !inQuote {
			sections = append(sections, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	sections = append(sections, cur.String())
	return sections
}

func stripQuoted(s string) string {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && !inQuote && i+1 < len(s) {
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func hasColorTag(sec string) bool {
	lower := strings.ToLower(sec)
	for _, tag := range []string{"[red]", "[blue]", "[green]", "[cyan]", "[magenta]", "[yellow]", "[white]", "[black]", "[color"} {
		if strings.Contains(lower, tag) {
			return true
		}
	}
	return false
}

// excelCellFormatCode maps an Excel number format string to the code returned by CELL("format").
func excelCellFormatCode(numFmt string) string {
	trimmed := strings.TrimSpace(numFmt)
	if trimmed == "" || strings.EqualFold(trimmed, "General") || trimmed == "@" {
		return "G"
	}
	sec0 := splitNumFmtSections(trimmed)[0]

	// Strip quoted literals, escaped chars, and bracket tags while tracking currency tags.
	var clean strings.Builder
	hasCurrency := false
	inQuote := false
	inBracket := false
	for i := 0; i < len(sec0); i++ {
		ch := sec0[i]
		if inQuote {
			if ch == '"' {
				inQuote = false
			}
			continue
		}
		if inBracket {
			if ch == ']' {
				inBracket = false
			}
			continue
		}
		switch ch {
		case '"':
			inQuote = true
		case '[':
			inBracket = true
			if i+1 < len(sec0) && sec0[i+1] == '$' {
				hasCurrency = true
			}
		case '\\':
			i++
		default:
			clean.WriteByte(ch)
		}
	}
	c := clean.String()
	if strings.ContainsAny(c, "$€£¥") || strings.Contains(c, "₽") {
		hasCurrency = true
	}

	upper := strings.ToUpper(c)
	hasPct := strings.Contains(c, "%")
	hasSci := strings.Contains(upper, "E+") || strings.Contains(upper, "E-")

	if !hasCurrency && !hasPct && !hasSci {
		lower := strings.ToLower(c)
		hasY := strings.Contains(lower, "y")
		hasD := strings.Contains(lower, "d")
		hasM := strings.Contains(lower, "m")
		hasH := strings.Contains(lower, "h")
		hasS := strings.Contains(lower, "s")
		hasAMPM := strings.Contains(lower, "am/pm") || strings.Contains(lower, "a/p")
		hasMMM := strings.Contains(lower, "mmm")

		if hasD || hasY || (hasM && !hasH && !hasS) {
			switch {
			case hasD && hasM && hasY:
				if hasMMM {
					return "D1"
				}
				return "D4"
			case hasD && hasM:
				if hasMMM {
					return "D2"
				}
				return "D5"
			case hasM && hasY:
				return "D3"
			default:
				return "D4"
			}
		}
		if hasH || hasS {
			if hasAMPM {
				if hasS {
					return "D6"
				}
				return "D7"
			}
			if hasS {
				return "D8"
			}
			return "D9"
		}
	}

	dec := countFormatDecimals(c)
	decStr := strconv.Itoa(dec)
	switch {
	case hasSci:
		return "S" + decStr
	case hasPct:
		return "P" + decStr
	case hasCurrency:
		return "C" + decStr
	case strings.Contains(c, "#,") || strings.Contains(c, "0,"):
		return "," + decStr
	case strings.ContainsAny(c, "0#"):
		return "F" + decStr
	default:
		return "G"
	}
}

func countFormatDecimals(cleanFmt string) int {
	dot := strings.IndexByte(cleanFmt, '.')
	if dot < 0 {
		return 0
	}
	n := 0
	for i := dot + 1; i < len(cleanFmt); i++ {
		switch cleanFmt[i] {
		case '0', '#', '?':
			n++
		default:
			return n
		}
	}
	return n
}

// evalEnvInfo implements Excel INFO(type_text).
func (e *Evaluator) evalEnvInfo(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	typeRaw, errCode := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	switch strings.ToLower(strings.TrimSpace(typeRaw)) {
	case "directory":
		if wb.FilePath != "" {
			return value.String(filepath.Dir(wb.FilePath))
		}
		return value.String(".")
	case "numfile":
		return value.Number(float64(len(wb.Sheets)))
	case "origin":
		return value.String("$A$1")
	case "osversion":
		return value.String("OpenGrid (" + runtime.GOOS + ")")
	case "recalc":
		return value.String("Automatic")
	case "release":
		return value.String("16.0")
	case "system":
		if runtime.GOOS == "darwin" {
			return value.String("mac")
		}
		return value.String("pcdos")
	default:
		return value.Error(value.ErrValue)
	}
}

// evalIsRef implements Excel ISREF(value) by inspecting the AST before scalar evaluation.
func (e *Evaluator) evalIsRef(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	return value.Bool(e.isValidRefExpr(wb, sheetID, currentRef, args[0], scope, depth+1))
}

func (e *Evaluator) isValidRefExpr(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	expr ast.Expr,
	scope map[string]Result,
	depth int,
) bool {
	if expr == nil || depth > 64 {
		return false
	}
	switch n := expr.(type) {
	case *ast.ParenExpr:
		return e.isValidRefExpr(wb, sheetID, currentRef, n.Inner, scope, depth+1)
	case *ast.Ref3DExpr:
		return valid3DRef(wb, n)
	case *ast.UnionExpr:
		if len(n.Parts) == 0 {
			return false
		}
		for _, p := range n.Parts {
			if !e.isValidRefExpr(wb, sheetID, currentRef, p, scope, depth+1) {
				return false
			}
		}
		return true
	case *ast.CellRefExpr, *ast.RangeExpr, *ast.SpillRefExpr, *ast.StructuredRefExpr, *ast.NameRefExpr, *ast.CallExpr, *ast.BinaryExpr:
		_, _, errCode := e.resolveRefTarget(wb, sheetID, currentRef, expr, scope, depth+1)
		return errCode == value.ErrNone
	default:
		return false
	}
}

func valid3DRef(wb *workbook.Workbook, ref3d *ast.Ref3DExpr) bool {
	if !ref3d.Range.Valid() {
		return false
	}
	hasStart, hasEnd := false, false
	for _, sh := range wb.Sheets {
		if strings.EqualFold(sh.Name, ref3d.StartSheet) {
			hasStart = true
		}
		if strings.EqualFold(sh.Name, ref3d.EndSheet) {
			hasEnd = true
		}
	}
	return hasStart && hasEnd
}

// evalAreas implements Excel AREAS(reference).
func (e *Evaluator) evalAreas(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	cnt, errCode := e.countAreasExpr(wb, sheetID, currentRef, args[0], scope, depth+1)
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	return value.Number(float64(cnt))
}

func (e *Evaluator) countAreasExpr(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	expr ast.Expr,
	scope map[string]Result,
	depth int,
) (int, value.ErrorCode) {
	if expr == nil {
		return 0, value.ErrValue
	}
	if depth > 64 {
		return 0, value.ErrCycle
	}
	switch n := expr.(type) {
	case *ast.ParenExpr:
		return e.countAreasExpr(wb, sheetID, currentRef, n.Inner, scope, depth+1)
	case *ast.UnionExpr:
		if len(n.Parts) == 0 {
			return 0, value.ErrValue
		}
		total := 0
		for _, part := range n.Parts {
			c, errCode := e.countAreasExpr(wb, sheetID, currentRef, part, scope, depth+1)
			if errCode != value.ErrNone {
				return 0, errCode
			}
			total += c
		}
		return total, value.ErrNone
	case *ast.Ref3DExpr:
		if !valid3DRef(wb, n) {
			return 0, value.ErrRef
		}
		return 1, value.ErrNone
	case *ast.NameRefExpr:
		if refersTo, ok := wb.ResolveName(n.Name); ok {
			parsed, err := parser.Parse(refersTo)
			if err != nil {
				return 0, value.ErrValue
			}
			return e.countAreasExpr(wb, sheetID, currentRef, parsed, scope, depth+1)
		}
		return 0, value.ErrName
	case *ast.CallExpr:
		if funcs.ResolveAlias(n.Name) == "INDIRECT" {
			if len(n.Args) < 1 || len(n.Args) > 2 {
				return 0, value.ErrValue
			}
			refStr, errCode := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, n.Args[0], scope, depth+1).AsScalar())
			if errCode != value.ErrNone {
				return 0, errCode
			}
			parsed, err := parser.Parse("=" + refStr)
			if err != nil {
				return 0, value.ErrRef
			}
			return e.countAreasExpr(wb, sheetID, currentRef, parsed, scope, depth+1)
		}
		_, _, errCode := e.resolveRefTarget(wb, sheetID, currentRef, expr, scope, depth+1)
		if errCode != value.ErrNone {
			return 0, errCode
		}
		return 1, value.ErrNone
	case *ast.CellRefExpr, *ast.RangeExpr, *ast.SpillRefExpr, *ast.StructuredRefExpr, *ast.BinaryExpr:
		_, _, errCode := e.resolveRefTarget(wb, sheetID, currentRef, expr, scope, depth+1)
		if errCode != value.ErrNone {
			return 0, errCode
		}
		return 1, value.ErrNone
	case *ast.ErrorLit:
		return 0, n.Code
	default:
		return 0, value.ErrValue
	}
}

// evalGetPivotData implements Excel GETPIVOTDATA(data_field, pivot_table, [field1, item1], ...).
func (e *Evaluator) evalGetPivotData(
	wb *workbook.Workbook,
	sheetID string,
	currentRef coord.CellRef,
	args []ast.Expr,
	scope map[string]Result,
	depth int,
) value.Value {
	if len(args) < 2 || (len(args)-2)%2 != 0 {
		return value.Error(value.ErrValue)
	}

	dataFieldRaw, errCode := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, args[0], scope, depth+1).AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	dataField := strings.TrimSpace(dataFieldRaw)
	if dataField == "" {
		return value.Error(value.ErrRef)
	}

	pivSh, _, refErr := e.resolveRefTarget(wb, sheetID, currentRef, args[1], scope, depth+1)
	if refErr != value.ErrNone || pivSh.Pivot == nil {
		return value.Error(value.ErrRef)
	}

	meta := pivSh.Pivot
	bounds, ok := pivSh.Grid.UsedBounds()
	if !ok {
		return value.Error(value.ErrRef)
	}

	hasSubRow := meta.SubRowFieldCol >= 0
	hasColField := meta.ColFieldCol >= 0
	dataStartCol := int32(1)
	if hasSubRow {
		dataStartCol = 2
	}

	// Resolve canonical field names from the pivot sheet headers and source table header row.
	rowFieldName := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: 0, Col: 0}).DisplayString())
	subRowFieldName := ""
	if hasSubRow {
		subRowFieldName = strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: 0, Col: 1}).DisplayString())
	}
	colFieldName := ""
	valFieldName := ""
	filterFieldName := ""

	if srcSh, err := wb.SheetByID(meta.SourceSheetID); err == nil {
		srcNorm := meta.SourceRange.Normalize()
		hdr := func(relCol int32) string {
			if relCol < 0 {
				return ""
			}
			return strings.TrimSpace(srcSh.ValueAt(coord.CellRef{
				Row: srcNorm.Start.Row,
				Col: srcNorm.Start.Col + relCol,
			}).DisplayString())
		}
		if rowFieldName == "" {
			rowFieldName = hdr(meta.RowFieldCol)
		}
		if hasSubRow && subRowFieldName == "" {
			subRowFieldName = hdr(meta.SubRowFieldCol)
		}
		colFieldName = hdr(meta.ColFieldCol)
		valFieldName = hdr(meta.ValueFieldCol)
		filterFieldName = hdr(meta.FilterFieldCol)
	}

	if !matchesPivotDataField(dataField, valFieldName, meta.Agg, pivSh, dataStartCol, hasColField) {
		return value.Error(value.ErrRef)
	}

	// Parse [field_k, item_k] pairs.
	var wantRow, wantSubRow, wantCol *string
	for i := 2; i < len(args); i += 2 {
		fStr, e1 := funcs.ToString(e.evalWithScope(wb, sheetID, currentRef, args[i], scope, depth+1).AsScalar())
		if e1 != value.ErrNone {
			return value.Error(e1)
		}
		itemVal := e.evalWithScope(wb, sheetID, currentRef, args[i+1], scope, depth+1).AsScalar()
		if itemVal.IsError() {
			return itemVal
		}
		field := strings.TrimSpace(fStr)
		item := strings.TrimSpace(itemVal.DisplayString())

		switch {
		case rowFieldName != "" && strings.EqualFold(field, rowFieldName):
			if wantRow != nil && !strings.EqualFold(*wantRow, item) {
				return value.Error(value.ErrRef)
			}
			v := item
			wantRow = &v
		case hasSubRow && subRowFieldName != "" && strings.EqualFold(field, subRowFieldName):
			if wantSubRow != nil && !strings.EqualFold(*wantSubRow, item) {
				return value.Error(value.ErrRef)
			}
			v := item
			wantSubRow = &v
		case hasColField && colFieldName != "" && strings.EqualFold(field, colFieldName):
			if wantCol != nil && !strings.EqualFold(*wantCol, item) {
				return value.Error(value.ErrRef)
			}
			v := item
			wantCol = &v
		case meta.FilterFieldCol >= 0 && filterFieldName != "" && strings.EqualFold(field, filterFieldName):
			if !strings.EqualFold(item, strings.TrimSpace(meta.FilterValue)) {
				return value.Error(value.ErrRef)
			}
		default:
			return value.Error(value.ErrRef)
		}
	}

	// Determine target column on the pivot sheet.
	targetCol := int32(-1)
	switch {
	case !hasColField:
		targetCol = dataStartCol
	case wantCol == nil:
		// Grand Total column is labeled "Общий итог" (typically bounds.End.Col).
		for c := bounds.End.Col; c >= dataStartCol; c-- {
			h := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: 0, Col: c}).DisplayString())
			if strings.EqualFold(h, "Общий итог") || strings.EqualFold(h, "Grand Total") {
				targetCol = c
				break
			}
		}
	default:
		for c := dataStartCol; c <= bounds.End.Col; c++ {
			h := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: 0, Col: c}).DisplayString())
			if strings.EqualFold(h, "Общий итог") || strings.EqualFold(h, "Grand Total") {
				continue
			}
			if strings.EqualFold(h, *wantCol) {
				targetCol = c
				break
			}
		}
	}
	if targetCol < 0 {
		return value.Error(value.ErrRef)
	}

	// Determine target row on the pivot sheet.
	targetRow := findPivotTargetRow(pivSh, bounds.End.Row, hasSubRow, wantRow, wantSubRow)
	if targetRow < 0 {
		return value.Error(value.ErrRef)
	}
	return pivSh.ValueAt(coord.CellRef{Row: targetRow, Col: targetCol})
}

func matchesPivotDataField(
	dataField, valFieldName, agg string,
	pivSh *workbook.Sheet,
	dataStartCol int32,
	hasColField bool,
) bool {
	if valFieldName != "" && strings.EqualFold(dataField, valFieldName) {
		return true
	}
	if agg != "" && strings.EqualFold(dataField, agg) {
		return true
	}
	if valFieldName != "" && agg != "" {
		if strings.EqualFold(dataField, agg+" of "+valFieldName) {
			return true
		}
		if strings.EqualFold(dataField, agg+"("+valFieldName+")") {
			return true
		}
		var ruPrefix string
		switch strings.ToUpper(agg) {
		case "SUM":
			ruPrefix = "Сумма по полю "
		case "COUNT":
			ruPrefix = "Количество по полю "
		case "AVERAGE":
			ruPrefix = "Среднее по полю "
		case "MIN":
			ruPrefix = "Минимум по полю "
		case "MAX":
			ruPrefix = "Максимум по полю "
		}
		if ruPrefix != "" && strings.EqualFold(dataField, ruPrefix+valFieldName) {
			return true
		}
	}
	if !hasColField {
		hdr := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: 0, Col: dataStartCol}).DisplayString())
		if hdr != "" && strings.EqualFold(dataField, hdr) {
			return true
		}
	}
	return false
}

func findPivotTargetRow(
	pivSh *workbook.Sheet,
	lastRow int32,
	hasSubRow bool,
	wantRow, wantSubRow *string,
) int32 {
	if wantRow == nil && wantSubRow == nil {
		for r := lastRow; r >= 1; r-- {
			c0 := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: r, Col: 0}).DisplayString())
			if strings.EqualFold(c0, "Общий итог") || strings.EqualFold(c0, "Grand Total") {
				return r
			}
		}
		return -1
	}

	if !hasSubRow {
		if wantRow == nil {
			return -1
		}
		for r := int32(1); r <= lastRow; r++ {
			c0 := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: r, Col: 0}).DisplayString())
			if strings.EqualFold(c0, "Общий итог") || strings.EqualFold(c0, "Grand Total") {
				continue
			}
			if strings.EqualFold(c0, *wantRow) {
				return r
			}
		}
		return -1
	}

	// 2-level row pivot layout: detail rows inherit primary group from non-empty col 0,
	// and each group ends with a "<group> Total" (or legacy "<group> Итог") subtotal row whose col 1 is empty.
	currentPrimary := ""
	subOnlyMatch := int32(-1)
	subOnlyCount := 0
	for r := int32(1); r <= lastRow; r++ {
		c0 := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: r, Col: 0}).DisplayString())
		c1 := strings.TrimSpace(pivSh.ValueAt(coord.CellRef{Row: r, Col: 1}).DisplayString())
		if strings.EqualFold(c0, "Общий итог") || strings.EqualFold(c0, "Grand Total") {
			continue
		}
		if c1 == "" && (strings.HasSuffix(c0, " Total") || strings.HasSuffix(c0, " Итог")) {
			grp := strings.TrimSuffix(strings.TrimSuffix(c0, " Total"), " Итог")
			if wantRow != nil && wantSubRow == nil && strings.EqualFold(grp, *wantRow) {
				return r
			}
			continue
		}
		if c0 != "" {
			currentPrimary = c0
		}
		switch {
		case wantRow != nil && wantSubRow != nil:
			if strings.EqualFold(currentPrimary, *wantRow) && strings.EqualFold(c1, *wantSubRow) {
				return r
			}
		case wantRow == nil && wantSubRow != nil:
			if strings.EqualFold(c1, *wantSubRow) {
				subOnlyMatch = r
				subOnlyCount++
			}
		}
	}
	if wantRow == nil && wantSubRow != nil && subOnlyCount == 1 {
		return subOnlyMatch
	}
	return -1
}
