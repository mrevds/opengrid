package analysis

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// FormulaIssueKind classifies findings from Sheet Error Checking.
type FormulaIssueKind string

// Supported error-checking issue kinds.
const (
	IssueError               FormulaIssueKind = "error"
	IssueNumberAsText        FormulaIssueKind = "number_as_text"
	IssueInconsistentFormula FormulaIssueKind = "inconsistent_formula"
	IssueEmptyRef            FormulaIssueKind = "empty_ref"
)

// FormulaIssue describes one diagnostic item found on a worksheet.
type FormulaIssue struct {
	SheetID string           `json:"sheetId"`
	Row     int32            `json:"row"`
	Col     int32            `json:"col"`
	Addr    string           `json:"addr"`
	Kind    FormulaIssueKind `json:"kind"`
	Title   string           `json:"title"`
	Detail  string           `json:"detail"`
	Formula string           `json:"formula,omitempty"`
	Value   string           `json:"value"`
}

// CheckSheetErrors scans sh for Excel-style formula and data diagnostics:
// 1) formula evaluation errors (#DIV/0!, #N/A, #REF!, #VALUE!, #NAME?, #NUM!, #SPILL!, #CALC!),
// 2) numbers stored as text,
// 3) formulas inconsistent with their immediate vertical neighbors in the same column,
// 4) formulas referencing empty cells.
func CheckSheetErrors(wb *workbook.Workbook, sh *workbook.Sheet) []FormulaIssue {
	bounds, ok := sh.Grid.UsedBounds()
	if !ok {
		return []FormulaIssue{}
	}

	type formulaEntry struct {
		ref    coord.CellRef
		raw    string
		parsed ast.Expr
		relSig string
	}
	formulas := make(map[coord.CellRef]formulaEntry)
	var issues []FormulaIssue

	sh.Grid.RangeRect(bounds, func(ref coord.CellRef, rec storage.CellRecord) bool {
		val := sh.Grid.RecordToValue(rec)
		raw := ""
		if rec.FormulaID != 0 {
			raw = sh.RawInputAt(ref)
		}

		// 1. Formula/cell errors.
		if val.Kind == value.KindError {
			issues = append(issues, FormulaIssue{
				SheetID: sh.ID,
				Row:     ref.Row,
				Col:     ref.Col,
				Addr:    ref.String(),
				Kind:    IssueError,
				Title:   "Formula error (" + val.Err.String() + ")",
				Detail:  explainErrorCode(val.Err),
				Formula: raw,
				Value:   val.DisplayString(),
			})
		}

		// 2. Number stored as text (non-formula string that parses cleanly as a finite number).
		if rec.FormulaID == 0 && val.Kind == value.KindString {
			if _, ok := ParseTextNumberCandidate(val.Str); ok {
				issues = append(issues, FormulaIssue{
					SheetID: sh.ID,
					Row:     ref.Row,
					Col:     ref.Col,
					Addr:    ref.String(),
					Kind:    IssueNumberAsText,
					Title:   "Number stored as text",
					Detail:  fmt.Sprintf("Value %q is stored as text and ignored by SUM/AVERAGE.", val.Str),
					Value:   val.Str,
				})
			}
		}

		if raw != "" {
			if expr, err := parser.Parse(raw); err == nil {
				sig := ast.ShiftRefs(expr, -ref.Row, -ref.Col).Format()
				formulas[ref] = formulaEntry{ref: ref, raw: raw, parsed: expr, relSig: sig}
			}
		}
		return true
	})

	// 3 & 4. Inconsistent column formulas and references to empty cells.
	for ref, fe := range formulas {
		above, hasAbove := formulas[coord.CellRef{Row: ref.Row - 1, Col: ref.Col}]
		below, hasBelow := formulas[coord.CellRef{Row: ref.Row + 1, Col: ref.Col}]
		if hasAbove && hasBelow && above.relSig == below.relSig && fe.relSig != above.relSig {
			issues = append(issues, FormulaIssue{
				SheetID: sh.ID,
				Row:     ref.Row,
				Col:     ref.Col,
				Addr:    ref.String(),
				Kind:    IssueInconsistentFormula,
				Title:   "Inconsistent formula",
				Detail:  fmt.Sprintf("Formula in %s differs from adjacent formulas in column %s.", ref.String(), coord.ColToName(ref.Col)),
				Formula: fe.raw,
				Value:   sh.ValueAt(ref).DisplayString(),
			})
		}

		if emptyAddrs := findEmptyCellRefs(wb, sh, fe.parsed); len(emptyAddrs) > 0 {
			issues = append(issues, FormulaIssue{
				SheetID: sh.ID,
				Row:     ref.Row,
				Col:     ref.Col,
				Addr:    ref.String(),
				Kind:    IssueEmptyRef,
				Title:   "Formula refers to empty cells",
				Detail:  "Formula references empty cells: " + strings.Join(emptyAddrs, ", ") + ".",
				Formula: fe.raw,
				Value:   sh.ValueAt(ref).DisplayString(),
			})
		}
	}

	slices.SortFunc(issues, func(a, b FormulaIssue) int {
		if a.Row != b.Row {
			return int(a.Row - b.Row)
		}
		if a.Col != b.Col {
			return int(a.Col - b.Col)
		}
		return strings.Compare(string(a.Kind), string(b.Kind))
	})
	return issues
}

// ParseTextNumberCandidate checks whether s looks like an accidentally text-stored number
// (ignoring leading-zero identifiers like "007" and 15+ digit account/INN codes).
func ParseTextNumberCandidate(s string) (float64, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, false
	}
	// Strip spaces/NBSP used as thousands separators and normalize decimal comma.
	clean := strings.NewReplacer(" ", "", "\u00a0", "", ",", ".").Replace(trimmed)
	if clean == "" {
		return 0, false
	}
	// Preserve leading-zero codes (e.g. "00123") and long IDs (accounts, INN, OGRN).
	unsigned := strings.TrimLeft(clean, "+-")
	if len(unsigned) >= 2 && unsigned[0] == '0' && unsigned[1] != '.' {
		return 0, false
	}
	digits := 0
	for i := 0; i < len(unsigned); i++ {
		if unsigned[i] >= '0' && unsigned[i] <= '9' {
			digits++
		}
	}
	if digits == 0 || digits >= 15 {
		return 0, false
	}
	n, err := strconv.ParseFloat(clean, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func findEmptyCellRefs(wb *workbook.Workbook, currentSheet *workbook.Sheet, expr ast.Expr) []string {
	seen := make(map[string]struct{})
	var out []string
	var walk func(n ast.Expr)
	walk = func(n ast.Expr) {
		if n == nil {
			return
		}
		switch e := n.(type) {
		case *ast.CellRefExpr:
			targetSh := currentSheet
			if e.Ref.Sheet != "" {
				var err error
				targetSh, err = wb.SheetByName(e.Ref.Sheet)
				if err != nil {
					return
				}
			}
			rec := targetSh.Grid.GetRecord(e.Ref.Ref)
			if rec.Kind == value.KindEmpty && rec.FormulaID == 0 {
				label := e.Ref.Ref.String()
				if e.Ref.Sheet != "" {
					label = e.Ref.Sheet + "!" + label
				}
				if _, dup := seen[label]; !dup {
					seen[label] = struct{}{}
					out = append(out, label)
				}
			}
		case *ast.ParenExpr:
			walk(e.Inner)
		case *ast.UnaryExpr:
			walk(e.Operand)
		case *ast.BinaryExpr:
			walk(e.Left)
			walk(e.Right)
		case *ast.CallExpr:
			for _, a := range e.Args {
				walk(a)
			}
		case *ast.InvokeExpr:
			walk(e.Callee)
			for _, a := range e.Args {
				walk(a)
			}
		case *ast.UnionExpr:
			for _, p := range e.Parts {
				walk(p)
			}
		}
	}
	walk(expr)
	return out
}

func explainErrorCode(code value.ErrorCode) string {
	switch code {
	case value.ErrDiv0:
		return "Division by zero or an empty cell."
	case value.ErrNA:
		return "Value not available (#N/A)."
	case value.ErrRef:
		return "Invalid cell reference — row, column, or sheet was deleted."
	case value.ErrName:
		return "Unrecognized function or defined name."
	case value.ErrValue:
		return "Wrong type of argument or operand (e.g., text instead of number)."
	case value.ErrNum:
		return "Invalid numeric value (e.g., square root of a negative number)."
	case value.ErrSpill:
		return "Dynamic array spill range is blocked by non-empty cells."
	case value.ErrCalc:
		return "Array calculation error (e.g., empty FILTER result)."
	case value.ErrCycle:
		return "Circular reference detected."
	default:
		return "Formula calculation error."
	}
}
