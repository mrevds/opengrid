package analysis

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/funcs"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// ValidationKind aliases workbook.ValidationKind.
type ValidationKind = workbook.ValidationKind

// ValidationRule aliases workbook.ValidationRule.
type ValidationRule = workbook.ValidationRule

// Re-exported Data Validation rule kinds.
const (
	ValList          = workbook.ValList
	ValRange         = workbook.ValRange
	ValNumberBetween = workbook.ValNumberBetween
	ValTextLenMax    = workbook.ValTextLenMax
	ValAny           = workbook.ValAny
	ValWhole         = workbook.ValWhole
	ValDecimal       = workbook.ValDecimal
	ValDate          = workbook.ValDate
	ValTime          = workbook.ValTime
	ValTextLength    = workbook.ValTextLength
	ValCustom        = workbook.ValCustom
)

// DefaultValidationMessage is the text Excel shows when a rule has no custom error message.
const DefaultValidationMessage = "This value doesn't match the data validation restrictions defined for this cell."

// ValidateInput checks raw against all active validation rules covering ref.
func ValidateInput(wb *workbook.Workbook, sheetID string, rules []ValidationRule, ref coord.CellRef, raw string) error {
	if strings.HasPrefix(raw, "=") {
		return nil // formulas bypass static input validation
	}
	for _, rule := range rules {
		if !rule.Range.Normalize().Contains(ref) {
			continue
		}
		if raw == "" {
			if rule.AllowBlank || !rule.Strict {
				continue
			}
			return validationErr(rule, "blank value is not allowed")
		}

		switch rule.Kind {
		case ValList, ValRange:
			opts := resolveValidationOptions(wb, sheetID, rule)
			matched := false
			for _, o := range opts {
				if strings.EqualFold(o, raw) {
					matched = true
					break
				}
			}
			if !matched && rule.Strict {
				return validationErr(rule, fmt.Sprintf("value %q must be one of [%s]", raw, strings.Join(opts, ", ")))
			}

		case ValNumberBetween:
			parsed := value.ParseUserInput(raw).Value
			if parsed.Kind != value.KindNumber || parsed.Num < rule.Min || parsed.Num > rule.Max {
				if rule.Strict {
					return validationErr(rule, fmt.Sprintf("value must be a number between %g and %g", rule.Min, rule.Max))
				}
			}

		case ValTextLenMax:
			if float64(utf8.RuneCountInString(raw)) > rule.Max && rule.Strict {
				return validationErr(rule, fmt.Sprintf("text length exceeds maximum %g", rule.Max))
			}

		case ValWhole, ValDecimal, ValDate, ValTime, ValTextLength, ValCustom:
			if rule.NoErrorAlert {
				continue
			}
			if !satisfiesRule(wb, sheetID, rule, ref, raw) {
				// Warning / Information alerts let the user keep the entry; the UI asks and then
				// re-submits through SetCellInputConfirmed.
				switch rule.AlertStyle {
				case "warning", "information":
					msg := rule.ErrorMessage
					if msg == "" {
						msg = DefaultValidationMessage
					}
					return fmt.Errorf("validation-%s: %s", rule.AlertStyle, msg)
				}
				return validationErr(rule, DefaultValidationMessage)
			}
		}
	}
	return nil
}

// DropdownOptionsForCell returns dropdown list items if ref is covered by a list/range validation rule.
func DropdownOptionsForCell(wb *workbook.Workbook, sheetID string, rules []ValidationRule, ref coord.CellRef) []string {
	for _, rule := range rules {
		if !rule.Range.Normalize().Contains(ref) {
			continue
		}
		if (rule.Kind == ValList || rule.Kind == ValRange) && !rule.HideDropdown {
			return resolveValidationOptions(wb, sheetID, rule)
		}
	}
	return nil
}

func resolveValidationOptions(wb *workbook.Workbook, sheetID string, rule ValidationRule) []string {
	if rule.Kind == ValList {
		return rule.Options
	}
	if rule.SourceRange == nil {
		return nil
	}
	sid := rule.SourceSheetID
	if sid == "" {
		sid = sheetID
	}
	sh, err := wb.SheetByID(sid)
	if err != nil {
		return nil
	}
	var out []string
	seen := make(map[string]struct{})
	sh.Grid.RangeRect(rule.SourceRange.Normalize(), func(_ coord.CellRef, rec storage.CellRecord) bool {
		v := sh.Grid.RecordToValue(rec)
		s := strings.TrimSpace(v.DisplayString())
		if s == "" {
			return true
		}
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			out = append(out, s)
		}
		return true
	})
	return out
}

func validationErr(rule ValidationRule, fallback string) error {
	if rule.ErrorMessage != "" {
		return fmt.Errorf("validation: %s", rule.ErrorMessage)
	}
	return fmt.Errorf("validation: %s", fallback)
}

// operandValue evaluates a rule operand: a constant (number, date, time, text), a cell reference or a formula.
func operandValue(wb *workbook.Workbook, sheetID string, ref coord.CellRef, f string) value.Value {
	f = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(f), "="))
	if f == "" {
		return value.Empty()
	}
	if n, ok := numericInput(f); ok {
		return value.Number(n)
	}
	expr, err := parser.Parse("=" + f)
	if err != nil {
		return value.String(f)
	}
	return eval.New(nil).Eval(wb, sheetID, ref, expr)
}

func compareOp(op string, x, lo, hi float64) bool {
	switch strings.ToLower(op) {
	case "notbetween":
		return x < math.Min(lo, hi) || x > math.Max(lo, hi)
	case "equal":
		return x == lo
	case "notequal":
		return x != lo
	case "greaterthan":
		return x > lo
	case "lessthan":
		return x < lo
	case "greaterthanorequal":
		return x >= lo
	case "lessthanorequal":
		return x <= lo
	default: // between
		return x >= math.Min(lo, hi) && x <= math.Max(lo, hi)
	}
}

// satisfiesRule applies the Excel Allow/Data conditions (whole, decimal, date, time, text length, custom).
func satisfiesRule(wb *workbook.Workbook, sheetID string, rule ValidationRule, ref coord.CellRef, raw string) bool {
	var x float64
	switch rule.Kind {
	case ValTextLength:
		x = float64(utf8.RuneCountInString(raw))
	case ValCustom:
		return customRuleTrue(wb, sheetID, rule, ref, raw)
	default:
		n, ok := numericInput(raw)
		if !ok {
			return false
		}
		x = n
		switch rule.Kind {
		case ValWhole:
			if x != math.Trunc(x) {
				return false
			}
		case ValTime:
			if x < 0 || x >= 1 {
				return false
			}
		}
	}
	v1 := operandValue(wb, sheetID, ref, rule.Formula1)
	v2 := operandValue(wb, sheetID, ref, rule.Formula2)
	if v1.Kind != value.KindNumber {
		return false
	}
	lo, hi := v1.Num, v1.Num
	if v2.Kind == value.KindNumber {
		hi = v2.Num
	}
	return compareOp(rule.Operator, x, lo, hi)
}

// customRuleTrue evaluates a Custom formula with the candidate value temporarily in the cell.
func customRuleTrue(wb *workbook.Workbook, sheetID string, rule ValidationRule, ref coord.CellRef, raw string) bool {
	sh, err := wb.SheetByID(sheetID)
	if err != nil {
		return true
	}
	f := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rule.Formula1), "="))
	if f == "" {
		return true
	}
	expr, err := parser.Parse("=" + f)
	if err != nil {
		return true
	}
	saved := sh.Grid.GetRecord(ref)
	savedStr := sh.Grid.RecordToValue(saved)
	sh.Grid.SetValue(ref, value.ParseUserInput(raw).Value)
	res := eval.New(nil).Eval(wb, sheetID, ref, expr)
	sh.Grid.SetValue(ref, savedStr)
	sh.Grid.SetRecord(ref, saved)
	return (res.Kind == value.KindBool && res.Bool) || (res.Kind == value.KindNumber && res.Num != 0)
}

// numericInput reads typed text as a number the way Excel does when the cell is committed,
// including dates and times ("3/14/2012", "13:30").
func numericInput(raw string) (float64, bool) {
	if p := value.ParseUserInput(raw); !p.IsFormula && p.Value.Kind == value.KindNumber {
		return p.Value.Num, true
	}
	n, errc := funcs.ToNumber(value.String(strings.TrimSpace(raw)))
	return n, errc == value.ErrNone
}
