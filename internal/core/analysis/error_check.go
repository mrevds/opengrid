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

// FormulaIssueKind classifies findings from Sheet Error Checking ("Проверка ошибок").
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
				Title:   "Ошибка в ячейке (" + val.Err.String() + ")",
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
					Title:   "Число сохранено как текст",
					Detail:  fmt.Sprintf("Значение «%s» хранится как текст и не участвует в СУММ/СРЗНАЧ.", val.Str),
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
				Title:   "Несогласованная формула",
				Detail:  fmt.Sprintf("Формула в %s отличается от соседних формул в столбце %s.", ref.String(), coord.ColToName(ref.Col)),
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
				Title:   "Ссылка на пустую ячейку",
				Detail:  "Формула ссылается на пустые ячейки: " + strings.Join(emptyAddrs, ", ") + ".",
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
		return "Деление на ноль или пустую ячейку."
	case value.ErrNA:
		return "Искомое значение не найдено (#Н/Д)."
	case value.ErrRef:
		return "Недопустимая ссылка — строка, столбец или лист были удалены."
	case value.ErrName:
		return "Неизвестное имя функции или диапазона."
	case value.ErrValue:
		return "Неверный тип аргумента или операнда (например, текст вместо числа)."
	case value.ErrNum:
		return "Некорректное числовое значение (например, корень из отрицательного числа)."
	case value.ErrSpill:
		return "Область переноса динамического массива перекрыта непустыми ячейками."
	case value.ErrCalc:
		return "Ошибка вычисления массива (например, пустой результат фильтра)."
	case value.ErrCycle:
		return "Обнаружена циклическая ссылка."
	default:
		return "Ошибка вычисления формулы."
	}
}
