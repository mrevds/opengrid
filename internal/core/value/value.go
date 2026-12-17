// Package value defines typed spreadsheet cell values and Excel-compatible errors.
// It is a leaf package and depends only on the Go standard library.
package value

import (
	"math"
	"strconv"
	"strings"
	"time"
)

var excelEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

// Kind discriminates the runtime type of a spreadsheet Value.
type Kind uint8

const (
	// KindEmpty represents an empty cell.
	KindEmpty Kind = iota
	// KindNumber represents a 64-bit IEEE-754 floating-point value (including Excel serial dates).
	KindNumber
	// KindString represents a UTF-8 text value.
	KindString
	// KindBool represents a boolean value (TRUE / FALSE).
	KindBool
	// KindError represents a spreadsheet calculation error (#DIV/0!, #REF!, etc.).
	KindError
)

// ErrorCode enumerates standard Excel calculation errors.
type ErrorCode uint8

const (
	// ErrNone indicates no error.
	ErrNone ErrorCode = iota
	// ErrDiv0 represents division by zero (#DIV/0!).
	ErrDiv0
	// ErrValue represents an incompatible argument/operand type (#VALUE!).
	ErrValue
	// ErrRef represents an invalid or deleted cell reference (#REF!).
	ErrRef
	// ErrName represents an unrecognized function or identifier (#NAME?).
	ErrName
	// ErrNum represents a numeric overflow, NaN, or domain error (#NUM!).
	ErrNum
	// ErrNA represents a missing lookup match (#N/A).
	ErrNA
	// ErrNull represents an empty range intersection (#NULL!).
	ErrNull
	// ErrCycle represents a circular formula dependency (#CYCLE!).
	ErrCycle
	// ErrSpill represents a blocked dynamic array spill range (#SPILL!).
	ErrSpill
	// ErrCalc represents a calculation engine error such as empty FILTER (#CALC!).
	ErrCalc
)

// String returns the canonical Excel error token.
func (e ErrorCode) String() string {
	switch e {
	case ErrDiv0:
		return "#DIV/0!"
	case ErrValue:
		return "#VALUE!"
	case ErrRef:
		return "#REF!"
	case ErrName:
		return "#NAME?"
	case ErrNum:
		return "#NUM!"
	case ErrNA:
		return "#N/A"
	case ErrNull:
		return "#NULL!"
	case ErrCycle:
		return "#CYCLE!"
	case ErrSpill:
		return "#SPILL!"
	case ErrCalc:
		return "#CALC!"
	default:
		return ""
	}
}

// ParseErrorCode parses a canonical error literal like "#DIV/0!" (case-insensitive).
func ParseErrorCode(s string) (ErrorCode, bool) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "#DIV/0!":
		return ErrDiv0, true
	case "#VALUE!":
		return ErrValue, true
	case "#REF!":
		return ErrRef, true
	case "#NAME?":
		return ErrName, true
	case "#NUM!":
		return ErrNum, true
	case "#N/A":
		return ErrNA, true
	case "#NULL!":
		return ErrNull, true
	case "#CYCLE!":
		return ErrCycle, true
	case "#SPILL!":
		return ErrSpill, true
	case "#CALC!":
		return ErrCalc, true
	default:
		return ErrNone, false
	}
}

// Value is a compact tagged union representing any scalar cell value.
type Value struct {
	Kind Kind
	Num  float64
	Str  string
	Bool bool
	Err  ErrorCode
}

// Empty returns an empty cell value.
func Empty() Value {
	return Value{Kind: KindEmpty}
}

// Number constructs a numeric Value, turning NaN/Inf into #NUM! and normalizing -0 to +0.
func Number(n float64) Value {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return Error(ErrNum)
	}
	if n == 0 {
		n = 0 // clear negative zero
	}
	return Value{Kind: KindNumber, Num: n}
}

// String constructs a text Value.
func String(s string) Value {
	return Value{Kind: KindString, Str: s}
}

// Bool constructs a boolean Value.
func Bool(b bool) Value {
	return Value{Kind: KindBool, Bool: b}
}

// Error constructs an error Value.
func Error(code ErrorCode) Value {
	if code == ErrNone {
		return Empty()
	}
	return Value{Kind: KindError, Err: code}
}

// IsEmpty reports whether v is KindEmpty.
func (v Value) IsEmpty() bool {
	return v.Kind == KindEmpty
}

// IsError reports whether v is KindError.
func (v Value) IsError() bool {
	return v.Kind == KindError
}

// DisplayString returns the default General display representation of v.
func (v Value) DisplayString() string {
	switch v.Kind {
	case KindEmpty:
		return ""
	case KindNumber:
		return strings.Replace(strconv.FormatFloat(v.Num, 'g', 15, 64), "e", "E", 1)
	case KindString:
		return v.Str
	case KindBool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	case KindError:
		return v.Err.String()
	default:
		return ""
	}
}

// ParsedInput holds the result of interpreting raw text typed into a cell.
type ParsedInput struct {
	IsFormula  bool
	IsPercent  bool
	IsDate     bool
	DateFormat string
	// NumFmt is the number format Excel applies for this spelling ("$#,##0.00", "# ?/?"); empty = General.
	NumFmt     string
	FormulaRaw string
	Value      Value
}

// ParseUserInput classifies raw text entered by the user using Excel conventions,
// defaulting to decimal-comma awareness for RU/EU numbers ("12,50", "1,250" -> 1.25)
// while still accepting unambiguous multi-comma thousands ("1,234,567", "1,234.56").
func ParseUserInput(raw string) ParsedInput {
	return ParseUserInputWithLocale(raw, true)
}

// ParseUserInputWithLocale classifies raw text with explicit control over whether a single
// comma followed by 3 digits (e.g. "1,250") is treated as a decimal comma (commaDecimal=true,
// RU/EU locale & semicolon CSV) or an English thousands separator (commaDecimal=false, comma CSV).
func ParseUserInputWithLocale(raw string, commaDecimal bool) ParsedInput {
	if raw == "" {
		return ParsedInput{Value: Empty()}
	}
	if strings.HasPrefix(raw, "=") {
		return ParsedInput{
			IsFormula:  true,
			FormulaRaw: raw,
			Value:      Empty(),
		}
	}
	// Leading single quote forces literal string storage (hidden in display).
	if strings.HasPrefix(raw, "'") {
		return ParsedInput{Value: String(raw[1:])}
	}

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedInput{Value: String(raw)}
	}

	switch strings.ToUpper(trimmed) {
	case "TRUE":
		return ParsedInput{Value: Bool(true)}
	case "FALSE":
		return ParsedInput{Value: Bool(false)}
	}

	if code, ok := ParseErrorCode(trimmed); ok {
		return ParsedInput{Value: Error(code)}
	}

	// Percentage shorthand: "42.5%" or "42,5%" -> 0.425 + IsPercent flag.
	if strings.HasSuffix(trimmed, "%") && len(trimmed) > 1 {
		numPart := strings.TrimSpace(trimmed[:len(trimmed)-1])
		if n, ok := parseLocalizedFloat(numPart, commaDecimal); ok {
			return ParsedInput{
				IsPercent: true,
				Value:     Number(n / 100.0),
			}
		}
	}

	// Date parsing: DD.MM.YYYY, YYYY-MM-DD, DD/MM/YYYY.
	if serial, fmtCode, ok := parseCommonDate(trimmed); ok {
		return ParsedInput{
			IsDate:     true,
			DateFormat: fmtCode,
			Value:      Number(serial),
		}
	}

	if p, ok := parseEntryExtras(trimmed); ok {
		return p
	}

	// Preserve leading-zero codes (e.g. "00123") and >15-digit identifiers
	// (e.g. 20-digit bank account numbers "40817810099910004312") as exact text
	// so IEEE-754 float64 does not drop leading zeros or round digits.
	if isPreservedDigitString(trimmed) {
		return ParsedInput{Value: String(raw)}
	}

	if n, ok := parseLocalizedFloat(trimmed, commaDecimal); ok {
		return ParsedInput{Value: Number(n)}
	}

	return ParsedInput{Value: String(raw)}
}

func isPreservedDigitString(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	if len(s) > 1 && s[0] == '0' {
		return true
	}
	return len(s) > 15
}

func parseLocalizedFloat(s string, commaDecimal bool) (float64, bool) {
	if n, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
		return n, true
	}
	// Support English comma thousands grouping:
	// - Unambiguous when there are 2+ commas ("1,234,567") or comma + dot ("1,234.56").
	// - When commaDecimal is false (e.g. comma-delimited EN CSV), single comma "1,234" is also thousands.
	// - When commaDecimal is true (RU/EU locale or semicolon CSV), "1,250" is treated as decimal 1.25!
	if isCommaThousandsNumber(s) && (!commaDecimal || strings.Count(s, ",") >= 2 || strings.Contains(s, ".")) {
		cleaned := strings.ReplaceAll(s, ",", "")
		if n, err := strconv.ParseFloat(cleaned, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n, true
		}
	}
	// Support RU/EU decimal comma when there is exactly one comma and no dot (e.g. "12,50", "1,250", "1 234,56").
	if strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		cleaned := strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "\u00a0", "")
		cleaned = strings.Replace(cleaned, ",", ".", 1)
		if n, err := strconv.ParseFloat(cleaned, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n, true
		}
	}
	return 0, false
}

// isCommaThousandsNumber reports whether s matches [+-]?[1-9]\d{0,2}(,\d{3})+(\.\d+)?
// so "1,234" parses as 1234 rather than 1.234, while "0,123" and "12,50" remain decimal commas.
func isCommaThousandsNumber(s string) bool {
	if s == "" || !strings.Contains(s, ",") {
		return false
	}
	body := s
	if body[0] == '+' || body[0] == '-' {
		body = body[1:]
	}
	intPart, fracPart, hasDot := strings.Cut(body, ".")
	if hasDot {
		if fracPart == "" {
			return false
		}
		for i := 0; i < len(fracPart); i++ {
			if fracPart[i] < '0' || fracPart[i] > '9' {
				return false
			}
		}
	}
	groups := strings.Split(intPart, ",")
	if len(groups) < 2 {
		return false
	}
	first := groups[0]
	if len(first) < 1 || len(first) > 3 || first[0] < '1' || first[0] > '9' {
		return false
	}
	for i := 1; i < len(first); i++ {
		if first[i] < '0' || first[i] > '9' {
			return false
		}
	}
	for _, g := range groups[1:] {
		if len(g) != 3 {
			return false
		}
		for i := 0; i < 3; i++ {
			if g[i] < '0' || g[i] > '9' {
				return false
			}
		}
	}
	return true
}

func parseCommonDate(s string) (float64, string, bool) {
	layouts := []struct {
		layout string
		fmtOut string
	}{
		{"02.01.2006", "dd.mm.yyyy"},
		{"2006-01-02", "yyyy-mm-dd"},
		{"02/01/2006", "dd.mm.yyyy"},
		{"02.01.2006 15:04", "dd.mm.yyyy hh:mm"},
		{"2006-01-02 15:04", "yyyy-mm-dd hh:mm"},
	}
	for _, l := range layouts {
		if len(s) != len(l.layout) {
			continue
		}
		if t, err := time.Parse(l.layout, s); err == nil {
			serial := float64(t.UTC().Sub(excelEpoch)) / float64(24*time.Hour)
			return serial, l.fmtOut, true
		}
	}
	return 0, "", false
}
