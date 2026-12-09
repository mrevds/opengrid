package analysis

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"opengrid/internal/core/coord"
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
)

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
		if rule.Kind == ValList || rule.Kind == ValRange {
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
