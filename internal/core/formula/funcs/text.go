package funcs

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"opengrid/internal/core/value"
)

func registerText(r *Registry) {
	r.Register("LEN", fnLen)
	r.Register("LEFT", fnLeft)
	r.Register("RIGHT", fnRight)
	r.Register("MID", fnMid)
	r.Register("TRIM", fnTrim)
	r.Register("LOWER", fnLower)
	r.Register("UPPER", fnUpper)
	r.Register("PROPER", fnProper)
	r.Register("CONCAT", fnConcat)
	r.Register("CONCATENATE", fnConcat)
	r.Register("TEXTJOIN", fnTextJoin)
	r.Register("FIND", fnFind(true))
	r.Register("SEARCH", fnFind(false))
	r.Register("SUBSTITUTE", fnSubstitute)
	r.Register("REPLACE", fnReplace)
	r.Register("REPT", fnRept)
	r.Register("VALUE", fnValue)
	r.Register("EXACT", fnExact)
	r.Register("CHAR", fnChar)
	r.Register("CODE", fnCode)
}

func fnLen(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(float64(utf8.RuneCountInString(s)))
}

func fnLeft(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := 1
	if len(args) == 2 && !args[1].Omitted {
		nf, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		n = int(math.Trunc(nf))
		if n < 0 {
			return value.Error(value.ErrValue)
		}
	}
	runes := []rune(s)
	if n > len(runes) {
		n = len(runes)
	}
	return value.String(string(runes[:n]))
}

func fnRight(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	n := 1
	if len(args) == 2 && !args[1].Omitted {
		nf, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		n = int(math.Trunc(nf))
		if n < 0 {
			return value.Error(value.ErrValue)
		}
	}
	runes := []rune(s)
	if n > len(runes) {
		n = len(runes)
	}
	return value.String(string(runes[len(runes)-n:]))
}

func fnMid(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	s, e1 := ToString(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	startF, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	lenF, e3 := ToNumber(args[2].AsScalar())
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	start := int(math.Trunc(startF)) - 1
	count := int(math.Trunc(lenF))
	if start < 0 || count < 0 {
		return value.Error(value.ErrValue)
	}
	runes := []rune(s)
	if start >= len(runes) {
		return value.String("")
	}
	end := start + count
	if end > len(runes) {
		end = len(runes)
	}
	return value.String(string(runes[start:end]))
}

func fnTrim(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	// Excel's TRIM only removes ASCII spaces (a non-breaking space stays) and collapses inner runs to one.
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' })
	return value.String(strings.Join(parts, " "))
}

func fnLower(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.String(strings.ToLower(s))
}

func fnUpper(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.String(strings.ToUpper(s))
}

func fnProper(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	runes := []rune(s)
	inWord := false
	for i, r := range runes {
		if unicode.IsLetter(r) {
			if !inWord {
				runes[i] = unicode.ToUpper(r)
				inWord = true
			} else {
				runes[i] = unicode.ToLower(r)
			}
		} else {
			inWord = false
		}
	}
	return value.String(string(runes))
}

func fnConcat(_ Context, args []Arg) value.Value {
	var sb strings.Builder
	var errCode value.ErrorCode
	for _, arg := range args {
		arg.EachValue(func(v value.Value) bool {
			s, e := ToString(v)
			if e != value.ErrNone {
				errCode = e
				return false
			}
			sb.WriteString(s)
			return true
		})
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
	}
	return value.String(sb.String())
}

func fnTextJoin(_ Context, args []Arg) value.Value {
	if len(args) < 3 {
		return value.Error(value.ErrValue)
	}
	delim, e1 := ToString(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	ignoreEmpty, e2 := ToBool(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	var parts []string
	var errCode value.ErrorCode
	for _, arg := range args[2:] {
		arg.EachValue(func(v value.Value) bool {
			if ignoreEmpty && (v.Kind == value.KindEmpty || (v.Kind == value.KindString && v.Str == "")) {
				return true
			}
			s, e := ToString(v)
			if e != value.ErrNone {
				errCode = e
				return false
			}
			parts = append(parts, s)
			return true
		})
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
	}
	return value.String(strings.Join(parts, delim))
}

func fnFind(caseSensitive bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) < 2 || len(args) > 3 {
			return value.Error(value.ErrValue)
		}
		needle, e1 := ToString(args[0].AsScalar())
		if e1 != value.ErrNone {
			return value.Error(e1)
		}
		haystack, e2 := ToString(args[1].AsScalar())
		if e2 != value.ErrNone {
			return value.Error(e2)
		}
		startPos := 1
		if len(args) == 3 && !args[2].Omitted {
			sf, e3 := ToNumber(args[2].AsScalar())
			if e3 != value.ErrNone {
				return value.Error(e3)
			}
			startPos = int(math.Trunc(sf))
		}
		hayRunes := []rune(haystack)
		if startPos < 1 || startPos > len(hayRunes)+1 {
			return value.Error(value.ErrValue)
		}
		sub := string(hayRunes[startPos-1:])
		if !caseSensitive && HasWildcards(needle) {
			rIdx := WildcardSearch(sub, needle)
			if rIdx < 0 {
				return value.Error(value.ErrValue)
			}
			return value.Number(float64(startPos + rIdx))
		}
		if !caseSensitive {
			needle = strings.ToLower(needle)
			sub = strings.ToLower(sub)
		}
		idx := strings.Index(sub, needle)
		if idx < 0 {
			return value.Error(value.ErrValue)
		}
		runeIdx := utf8.RuneCountInString(sub[:idx])
		return value.Number(float64(startPos + runeIdx))
	}
}

func fnSubstitute(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 4 {
		return value.Error(value.ErrValue)
	}
	text, e1 := ToString(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	oldText, e2 := ToString(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	newText, e3 := ToString(args[2].AsScalar())
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	if oldText == "" {
		return value.String(text)
	}
	if len(args) == 3 || args[3].Omitted {
		return value.String(strings.ReplaceAll(text, oldText, newText))
	}
	instF, e4 := ToNumber(args[3].AsScalar())
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	inst := int(math.Trunc(instF))
	if inst < 1 {
		return value.Error(value.ErrValue)
	}
	searchFrom := 0
	for n := 1; ; n++ {
		idx := strings.Index(text[searchFrom:], oldText)
		if idx < 0 {
			return value.String(text)
		}
		pos := searchFrom + idx
		if n == inst {
			return value.String(text[:pos] + newText + text[pos+len(oldText):])
		}
		searchFrom = pos + len(oldText)
	}
}

func fnReplace(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	oldText, e1 := ToString(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	startF, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	numF, e3 := ToNumber(args[2].AsScalar())
	if e3 != value.ErrNone {
		return value.Error(e3)
	}
	newText, e4 := ToString(args[3].AsScalar())
	if e4 != value.ErrNone {
		return value.Error(e4)
	}
	start := int(math.Trunc(startF)) - 1
	count := int(math.Trunc(numF))
	if start < 0 || count < 0 {
		return value.Error(value.ErrValue)
	}
	runes := []rune(oldText)
	if start > len(runes) {
		start = len(runes)
	}
	end := start + count
	if end > len(runes) {
		end = len(runes)
	}
	return value.String(string(runes[:start]) + newText + string(runes[end:]))
}

func fnRept(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	s, e1 := ToString(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	nf, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	n := int(math.Trunc(nf))
	if n < 0 || len(s)*n > 32767 {
		return value.Error(value.ErrValue)
	}
	return value.String(strings.Repeat(s, n))
}

func fnValue(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	sc := args[0].AsScalar()
	if n, e := ToNumber(sc); e == value.ErrNone {
		return value.Number(n)
	}
	if sc.Kind == value.KindError {
		return sc
	}
	if sc.Kind == value.KindString {
		parsed := value.ParseUserInputWithLocale(sc.Str, true)
		if parsed.Value.Kind == value.KindNumber {
			return parsed.Value
		}
		if n, ok := parseAccountingNumber(sc.Str); ok {
			return value.Number(n)
		}
	}
	return value.Error(value.ErrValue)
}

// parseAccountingNumber reads "$1,000", "(5)", "-$5.50" and "1,234.5" like VALUE does.
func parseAccountingNumber(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg, t = true, strings.TrimSpace(t[1:len(t)-1])
	}
	if strings.HasPrefix(t, "-") {
		neg, t = !neg, strings.TrimSpace(t[1:])
	}
	t = strings.TrimLeft(t, "$€£¥")
	t = strings.TrimSpace(t)
	if t == "" || strings.ContainsAny(t, " ") {
		return 0, false
	}
	t = strings.ReplaceAll(t, ",", "")
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if neg {
		f = -f
	}
	return f, true
}

func fnExact(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	a, e1 := ToString(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	b, e2 := ToString(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	return value.Bool(a == b)
}

func fnChar(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	n, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	code := int(math.Trunc(n))
	if code < 1 || code > 255 {
		return value.Error(value.ErrValue)
	}
	return value.String(string(rune(code)))
}

func fnCode(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if len(s) == 0 {
		return value.Error(value.ErrValue)
	}
	r, _ := utf8.DecodeRuneInString(s)
	return value.Number(float64(r))
}
