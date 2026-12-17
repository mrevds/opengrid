package funcs

import (
	"math"
	"math/cmplx"
	"strconv"
	"strings"
	"unicode/utf8"

	"opengrid/internal/core/value"
)

// registerParityMissing registers the 39 Excel parity functions:
// byte-oriented DBCS text (*B), complex number math (COMPLEX + 25 IM*),
// width/phonetic functions (ASC, JIS, DBCS, PHONETIC), and normal distribution
// helpers (GAUSS, PHI).
func registerParityMissing(r *Registry) {
	// Byte-oriented DBCS text functions (7)
	r.Register("LENB", fnLenB)
	r.Register("LEFTB", fnLeftB)
	r.Register("RIGHTB", fnRightB)
	r.Register("MIDB", fnMidB)
	r.Register("FINDB", fnFindB(true))
	r.Register("SEARCHB", fnFindB(false))
	r.Register("REPLACEB", fnReplaceB)

	// Complex number functions (26)
	r.Register("COMPLEX", fnComplex)
	r.Register("IMREAL", unaryComplexToReal(func(c complex128) (float64, value.ErrorCode) {
		return real(c), value.ErrNone
	}))
	r.Register("IMAGINARY", unaryComplexToReal(func(c complex128) (float64, value.ErrorCode) {
		return imag(c), value.ErrNone
	}))
	r.Register("IMABS", unaryComplexToReal(func(c complex128) (float64, value.ErrorCode) {
		a := cmplx.Abs(c)
		if math.IsNaN(a) || math.IsInf(a, 0) {
			return 0, value.ErrNum
		}
		return a, value.ErrNone
	}))
	r.Register("IMARGUMENT", unaryComplexToReal(func(c complex128) (float64, value.ErrorCode) {
		if real(c) == 0 && imag(c) == 0 {
			return 0, value.ErrNum
		}
		return cmplx.Phase(c), value.ErrNone
	}))
	r.Register("IMCONJUGATE", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Conj(c), value.ErrNone
	}))
	r.Register("IMSUM", fnImSum)
	r.Register("IMSUB", fnImSub)
	r.Register("IMPRODUCT", fnImProduct)
	r.Register("IMDIV", fnImDiv)
	r.Register("IMPOWER", fnImPower)
	r.Register("IMSQRT", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Sqrt(c), value.ErrNone
	}))
	r.Register("IMEXP", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Exp(c), value.ErrNone
	}))
	r.Register("IMLN", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		if c == 0 {
			return 0, value.ErrNum
		}
		return cmplx.Log(c), value.ErrNone
	}))
	r.Register("IMLOG10", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		if c == 0 {
			return 0, value.ErrNum
		}
		return cmplx.Log10(c), value.ErrNone
	}))
	r.Register("IMLOG2", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		if c == 0 {
			return 0, value.ErrNum
		}
		return cmplx.Log(c) / complex(math.Ln2, 0), value.ErrNone
	}))
	r.Register("IMSIN", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Sin(c), value.ErrNone
	}))
	r.Register("IMCOS", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Cos(c), value.ErrNone
	}))
	r.Register("IMTAN", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		cos := cmplx.Cos(c)
		if cos == 0 {
			return 0, value.ErrNum
		}
		return cmplx.Sin(c) / cos, value.ErrNone
	}))
	r.Register("IMCSC", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		sin := cmplx.Sin(c)
		if sin == 0 {
			return 0, value.ErrNum
		}
		return 1 / sin, value.ErrNone
	}))
	r.Register("IMSEC", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		cos := cmplx.Cos(c)
		if cos == 0 {
			return 0, value.ErrNum
		}
		return 1 / cos, value.ErrNone
	}))
	r.Register("IMCOT", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		sin := cmplx.Sin(c)
		if sin == 0 {
			return 0, value.ErrNum
		}
		return cmplx.Cos(c) / sin, value.ErrNone
	}))
	r.Register("IMSINH", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Sinh(c), value.ErrNone
	}))
	r.Register("IMCOSH", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		return cmplx.Cosh(c), value.ErrNone
	}))
	r.Register("IMCSCH", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		sinh := cmplx.Sinh(c)
		if sinh == 0 {
			return 0, value.ErrNum
		}
		return 1 / sinh, value.ErrNone
	}))
	r.Register("IMSECH", unaryComplexToComplex(func(c complex128) (complex128, value.ErrorCode) {
		cosh := cmplx.Cosh(c)
		if cosh == 0 {
			return 0, value.ErrNum
		}
		return 1 / cosh, value.ErrNone
	}))

	// Width & phonetic functions (4)
	r.Register("ASC", fnAsc)
	r.Register("JIS", fnJis)
	r.Register("DBCS", fnJis)
	r.Register("PHONETIC", fnPhonetic)

	// Statistical parity functions (2)
	r.Register("GAUSS", unaryRealMath(func(z float64) float64 {
		return 0.5 * math.Erf(z/math.Sqrt2)
	}))
	r.Register("PHI", unaryRealMath(func(x float64) float64 {
		return (1.0 / math.Sqrt(2*math.Pi)) * math.Exp(-0.5*x*x)
	}))
}

// --- DBCS Byte Text Helpers & Functions ---

// dbcsByteWidth returns the Excel DBCS byte length of a rune:
// 2 bytes for CJK, Fullwidth, and East Asian Wide runes (Hangul Jamo/Syllables,
// CJK Radicals/Symbols/Ideographs including ideographic space U+3000, Hiragana,
// Katakana, Fullwidth ASCII U+FF01..U+FF60, Fullwidth currency/symbols
// U+FFE0..U+FFE6, and CJK Ext B+), and 1 byte for ASCII and halfwidth runes
// (including halfwidth Katakana U+FF61..U+FF9F).
func dbcsByteWidth(r rune) int {
	switch {
	case r <= 0x007F:
		return 1
	case r >= 0x1100 && r <= 0x115F:
		return 2
	case r >= 0x2E80 && r <= 0x4DBF:
		return 2
	case r >= 0x4E00 && r <= 0x9FFF:
		return 2
	case r >= 0xA000 && r <= 0xA4CF:
		return 2
	case r >= 0xAC00 && r <= 0xD7AF:
		return 2
	case r >= 0xF900 && r <= 0xFAFF:
		return 2
	case r >= 0xFE10 && r <= 0xFE6F:
		return 2
	case r >= 0xFF01 && r <= 0xFF60:
		return 2
	case r >= 0xFFE0 && r <= 0xFFE6:
		return 2
	case r >= 0x20000 && r <= 0x3FFFF:
		return 2
	default:
		return 1
	}
}

func dbcsRunesLen(runes []rune) int {
	total := 0
	for _, r := range runes {
		total += dbcsByteWidth(r)
	}
	return total
}

func dbcsStringLen(s string) int {
	total := 0
	for _, r := range s {
		total += dbcsByteWidth(r)
	}
	return total
}

func fnLenB(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(float64(dbcsStringLen(s)))
}

func parseEdgeBytesArgs(args []Arg) (string, int, value.ErrorCode) {
	if len(args) < 1 || len(args) > 2 {
		return "", 0, value.ErrValue
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return "", 0, e
	}
	n := 1
	if len(args) == 2 && !args[1].Omitted {
		nf, e2 := ToNumber(args[1].AsScalar())
		if e2 != value.ErrNone {
			return "", 0, e2
		}
		n = int(math.Trunc(nf))
		if n < 0 {
			return "", 0, value.ErrValue
		}
	}
	return s, n, value.ErrNone
}

func fnLeftB(_ Context, args []Arg) value.Value {
	s, n, e := parseEdgeBytesArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	runes := []rune(s)
	used := 0
	cut := 0
	for cut < len(runes) {
		w := dbcsByteWidth(runes[cut])
		if used+w > n {
			break
		}
		used += w
		cut++
	}
	return value.String(string(runes[:cut]))
}

func fnRightB(_ Context, args []Arg) value.Value {
	s, n, e := parseEdgeBytesArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	runes := []rune(s)
	used := 0
	start := len(runes)
	for start > 0 {
		w := dbcsByteWidth(runes[start-1])
		if used+w > n {
			break
		}
		used += w
		start--
	}
	return value.String(string(runes[start:]))
}

func fnMidB(_ Context, args []Arg) value.Value {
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
	startByte := int(math.Trunc(startF))
	numBytes := int(math.Trunc(lenF))
	if startByte < 1 || numBytes < 0 {
		return value.Error(value.ErrValue)
	}
	if numBytes == 0 {
		return value.String("")
	}
	endByte := startByte + numBytes - 1
	var sb strings.Builder
	pos := 1
	for _, r := range s {
		w := dbcsByteWidth(r)
		if pos >= startByte && pos+w-1 <= endByte {
			sb.WriteRune(r)
		}
		pos += w
	}
	return value.String(sb.String())
}

func fnFindB(caseSensitive bool) Fn {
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
		startByte := 1
		if len(args) == 3 && !args[2].Omitted {
			sf, e3 := ToNumber(args[2].AsScalar())
			if e3 != value.ErrNone {
				return value.Error(e3)
			}
			startByte = int(math.Trunc(sf))
		}
		hayRunes := []rune(haystack)
		totalBytes := dbcsRunesLen(hayRunes)
		if startByte < 1 || startByte > totalBytes+1 {
			return value.Error(value.ErrValue)
		}
		if needle == "" {
			return value.Number(float64(startByte))
		}

		// Locate first rune starting at or after startByte.
		startRune := len(hayRunes)
		subStartByte := totalBytes + 1
		pos := 1
		for i, r := range hayRunes {
			if pos >= startByte {
				startRune = i
				subStartByte = pos
				break
			}
			pos += dbcsByteWidth(r)
		}
		sub := string(hayRunes[startRune:])

		if !caseSensitive && HasWildcards(needle) {
			rIdx := WildcardSearch(sub, needle)
			if rIdx < 0 {
				return value.Error(value.ErrValue)
			}
			return value.Number(float64(subStartByte + dbcsRunesLen(hayRunes[startRune:startRune+rIdx])))
		}

		searchNeedle, searchSub := needle, sub
		if !caseSensitive {
			searchNeedle = strings.ToLower(needle)
			searchSub = strings.ToLower(sub)
		}
		idx := strings.Index(searchSub, searchNeedle)
		if idx < 0 {
			return value.Error(value.ErrValue)
		}
		runeIdx := utf8.RuneCountInString(searchSub[:idx])
		if startRune+runeIdx > len(hayRunes) {
			runeIdx = len(hayRunes) - startRune
		}
		return value.Number(float64(subStartByte + dbcsRunesLen(hayRunes[startRune:startRune+runeIdx])))
	}
}

func fnReplaceB(_ Context, args []Arg) value.Value {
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
	startByte := int(math.Trunc(startF))
	numBytes := int(math.Trunc(numF))
	if startByte < 1 || numBytes < 0 {
		return value.Error(value.ErrValue)
	}

	var prefix, suffix strings.Builder
	pos := 1
	for _, r := range oldText {
		w := dbcsByteWidth(r)
		if numBytes == 0 {
			if pos < startByte {
				prefix.WriteRune(r)
			} else {
				suffix.WriteRune(r)
			}
		} else {
			if pos+w-1 < startByte {
				prefix.WriteRune(r)
			} else if pos >= startByte+numBytes {
				suffix.WriteRune(r)
			}
		}
		pos += w
	}
	return value.String(prefix.String() + newText + suffix.String())
}

// --- Complex Number Helpers & Functions ---

func isStrictDecimalFloat(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && c != '.' && c != '+' && c != '-' && c != 'e' && c != 'E' {
			return false
		}
	}
	return true
}

func parseStrictFloat(s string) (float64, bool) {
	if !isStrictDecimalFloat(s) {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f == 0 {
		f = 0
	}
	return f, true
}

// parseComplex parses an Excel complex number string (e.g. "3+4i", "-2.5-j",
// "i", "5", "1e-3+2e2i"). Returns suffix "" when no i/j unit is present so
// real numbers do not conflict with "i" or "j" arguments.
func parseComplex(raw string) (float64, float64, string, value.ErrorCode) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, "", value.ErrNum
	}
	last := s[len(s)-1]
	if last != 'i' && last != 'j' {
		re, ok := parseStrictFloat(s)
		if !ok {
			return 0, 0, "", value.ErrNum
		}
		return re, 0, "", value.ErrNone
	}

	suffix := string(last)
	body := s[:len(s)-1]
	switch body {
	case "", "+":
		return 0, 1, suffix, value.ErrNone
	case "-":
		return 0, -1, suffix, value.ErrNone
	}

	// Find a single top-level '+' or '-' separating real and imaginary parts
	// (ignoring signs inside scientific notation exponents like 1e-3).
	splitIdx := -1
	for i := 1; i < len(body); i++ {
		if (body[i] == '+' || body[i] == '-') && body[i-1] != 'e' && body[i-1] != 'E' {
			if splitIdx != -1 {
				return 0, 0, "", value.ErrNum
			}
			splitIdx = i
		}
	}

	if splitIdx == -1 {
		im, ok := parseStrictFloat(body)
		if !ok {
			return 0, 0, "", value.ErrNum
		}
		return 0, im, suffix, value.ErrNone
	}

	re, ok := parseStrictFloat(body[:splitIdx])
	if !ok {
		return 0, 0, "", value.ErrNum
	}
	imPart := body[splitIdx:]
	var im float64
	switch imPart {
	case "+":
		im = 1
	case "-":
		im = -1
	default:
		im, ok = parseStrictFloat(imPart)
		if !ok {
			return 0, 0, "", value.ErrNum
		}
	}
	return re, im, suffix, value.ErrNone
}

func parseComplexValue(v value.Value) (complex128, string, value.ErrorCode) {
	switch v.Kind {
	case value.KindError:
		return 0, "", v.Err
	case value.KindEmpty:
		return 0, "", value.ErrNone
	case value.KindNumber:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return 0, "", value.ErrNum
		}
		n := v.Num
		if n == 0 {
			n = 0
		}
		return complex(n, 0), "", value.ErrNone
	case value.KindString:
		re, im, suffix, err := parseComplex(v.Str)
		if err != value.ErrNone {
			return 0, "", err
		}
		return complex(re, im), suffix, value.ErrNone
	default:
		return 0, "", value.ErrValue
	}
}

func mergeSuffix(cur, next string) (string, value.ErrorCode) {
	if next == "" {
		return cur, value.ErrNone
	}
	if cur == "" {
		return next, value.ErrNone
	}
	if cur != next {
		return "", value.ErrValue
	}
	return cur, value.ErrNone
}

func isFiniteComplex(c complex128) bool {
	re, im := real(c), imag(c)
	return !math.IsNaN(re) && !math.IsInf(re, 0) && !math.IsNaN(im) && !math.IsInf(im, 0)
}

func formatComplex(c complex128, suffix string) value.Value {
	if !isFiniteComplex(c) {
		return value.Error(value.ErrNum)
	}
	if suffix == "" {
		suffix = "i"
	}
	re, im := real(c), imag(c)
	if re == 0 {
		re = 0
	}
	if im == 0 {
		im = 0
	}
	if im == 0 {
		return value.String(strconv.FormatFloat(re, 'g', 15, 64))
	}

	var imPart string
	switch im {
	case 1:
		imPart = suffix
	case -1:
		imPart = "-" + suffix
	default:
		imPart = strconv.FormatFloat(im, 'g', 15, 64) + suffix
	}
	if re == 0 {
		return value.String(imPart)
	}
	rePart := strconv.FormatFloat(re, 'g', 15, 64)
	if im > 0 {
		return value.String(rePart + "+" + imPart)
	}
	return value.String(rePart + imPart)
}

func unaryComplexToReal(fn func(complex128) (float64, value.ErrorCode)) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		c, _, err := parseComplexValue(args[0].AsScalar())
		if err != value.ErrNone {
			return value.Error(err)
		}
		res, err := fn(c)
		if err != value.ErrNone {
			return value.Error(err)
		}
		if math.IsNaN(res) || math.IsInf(res, 0) {
			return value.Error(value.ErrNum)
		}
		if res == 0 {
			res = 0
		}
		return value.Number(res)
	}
}

func unaryComplexToComplex(fn func(complex128) (complex128, value.ErrorCode)) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		c, suffix, err := parseComplexValue(args[0].AsScalar())
		if err != value.ErrNone {
			return value.Error(err)
		}
		res, err := fn(c)
		if err != value.ErrNone {
			return value.Error(err)
		}
		return formatComplex(res, suffix)
	}
}

func fnComplex(_ Context, args []Arg) value.Value {
	if len(args) < 2 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	re, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	im, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	suffix := "i"
	if len(args) == 3 && !args[2].Omitted {
		s, e3 := ToString(args[2].AsScalar())
		if e3 != value.ErrNone {
			return value.Error(e3)
		}
		if s != "i" && s != "j" {
			return value.Error(value.ErrValue)
		}
		suffix = s
	}
	return formatComplex(complex(re, im), suffix)
}

func reduceComplexArgs(args []Arg, identity complex128, step func(acc, item complex128) complex128) value.Value {
	if len(args) == 0 {
		return value.Error(value.ErrValue)
	}
	acc := identity
	suffix := ""
	hasAny := false
	for _, arg := range args {
		if arg.IsRange {
			for _, v := range arg.Matrix.Data {
				if v.Kind == value.KindError {
					return v
				}
				if v.Kind == value.KindEmpty {
					continue
				}
				c, s, err := parseComplexValue(v)
				if err != value.ErrNone {
					return value.Error(err)
				}
				suffix, err = mergeSuffix(suffix, s)
				if err != value.ErrNone {
					return value.Error(err)
				}
				acc = step(acc, c)
				hasAny = true
			}
			continue
		}
		if arg.Omitted {
			continue
		}
		if arg.CellRef != nil && arg.Scalar.Kind == value.KindEmpty {
			continue
		}
		c, s, err := parseComplexValue(arg.Scalar)
		if err != value.ErrNone {
			return value.Error(err)
		}
		suffix, err = mergeSuffix(suffix, s)
		if err != value.ErrNone {
			return value.Error(err)
		}
		acc = step(acc, c)
		hasAny = true
	}
	if !hasAny {
		return value.String("0")
	}
	return formatComplex(acc, suffix)
}

func fnImSum(_ Context, args []Arg) value.Value {
	return reduceComplexArgs(args, 0, func(acc, item complex128) complex128 {
		return acc + item
	})
}

func fnImProduct(_ Context, args []Arg) value.Value {
	return reduceComplexArgs(args, 1, func(acc, item complex128) complex128 {
		return acc * item
	})
}

func parseTwoComplexArgs(args []Arg) (complex128, complex128, string, value.ErrorCode) {
	if len(args) != 2 {
		return 0, 0, "", value.ErrValue
	}
	c1, s1, err := parseComplexValue(args[0].AsScalar())
	if err != value.ErrNone {
		return 0, 0, "", err
	}
	c2, s2, err := parseComplexValue(args[1].AsScalar())
	if err != value.ErrNone {
		return 0, 0, "", err
	}
	suffix, err := mergeSuffix(s1, s2)
	if err != value.ErrNone {
		return 0, 0, "", err
	}
	return c1, c2, suffix, value.ErrNone
}

func fnImSub(_ Context, args []Arg) value.Value {
	c1, c2, suffix, err := parseTwoComplexArgs(args)
	if err != value.ErrNone {
		return value.Error(err)
	}
	return formatComplex(c1-c2, suffix)
}

func fnImDiv(_ Context, args []Arg) value.Value {
	c1, c2, suffix, err := parseTwoComplexArgs(args)
	if err != value.ErrNone {
		return value.Error(err)
	}
	if c2 == 0 {
		return value.Error(value.ErrNum)
	}
	return formatComplex(c1/c2, suffix)
}

func complexPowInt(base complex128, exp int64) complex128 {
	if exp < 0 {
		return 1 / complexPowInt(base, -exp)
	}
	res := complex(1, 0)
	for exp > 0 {
		if exp&1 == 1 {
			res *= base
		}
		base *= base
		exp >>= 1
	}
	return res
}

func fnImPower(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	c, suffix, err := parseComplexValue(args[0].AsScalar())
	if err != value.ErrNone {
		return value.Error(err)
	}
	p, err := ToNumber(args[1].AsScalar())
	if err != value.ErrNone {
		return value.Error(err)
	}
	if c == 0 {
		if p <= 0 {
			return value.Error(value.ErrNum)
		}
		return formatComplex(0, suffix)
	}
	if p == math.Trunc(p) && math.Abs(p) <= 1e6 {
		return formatComplex(complexPowInt(c, int64(p)), suffix)
	}
	return formatComplex(cmplx.Pow(c, complex(p, 0)), suffix)
}

// --- Width (ASC / JIS / DBCS) & PHONETIC Functions ---

// halfToFullBase maps halfwidth Katakana U+FF61..U+FF9F (63 entries) to fullwidth equivalents.
var halfToFullBase = [63]rune{
	'。', '「', '」', '、', '・', 'ヲ', 'ァ', 'ィ', 'ゥ', 'ェ', 'ォ', 'ャ', 'ュ', 'ョ', 'ッ', 'ー',
	'ア', 'イ', 'ウ', 'エ', 'オ', 'カ', 'キ', 'ク', 'ケ', 'コ', 'サ', 'シ', 'ス', 'セ', 'ソ', 'タ',
	'チ', 'ツ', 'テ', 'ト', 'ナ', 'ニ', 'ヌ', 'ネ', 'ノ', 'ハ', 'ヒ', 'フ', 'ヘ', 'ホ', 'マ', 'ミ',
	'ム', 'メ', 'モ', 'ヤ', 'ユ', 'ヨ', 'ラ', 'リ', 'ル', 'レ', 'ロ', 'ワ', 'ン', '゛', '゜',
}

var halfToFullDakuten = map[rune]rune{
	0xFF73: 'ヴ',
	0xFF76: 'ガ', 0xFF77: 'ギ', 0xFF78: 'グ', 0xFF79: 'ゲ', 0xFF7A: 'ゴ',
	0xFF7B: 'ザ', 0xFF7C: 'ジ', 0xFF7D: 'ズ', 0xFF7E: 'ゼ', 0xFF7F: 'ゾ',
	0xFF80: 'ダ', 0xFF81: 'ヂ', 0xFF82: 'ヅ', 0xFF83: 'デ', 0xFF84: 'ド',
	0xFF8A: 'バ', 0xFF8B: 'ビ', 0xFF8C: 'ブ', 0xFF8D: 'ベ', 0xFF8E: 'ボ',
	0xFF9C: 'ヷ', 0xFF66: 'ヺ',
}

var halfToFullHandakuten = map[rune]rune{
	0xFF8A: 'パ', 0xFF8B: 'ピ', 0xFF8C: 'プ', 0xFF8D: 'ペ', 0xFF8E: 'ポ',
}

var fullToHalfKatakana = buildFullToHalfKatakana()

func buildFullToHalfKatakana() map[rune]string {
	m := make(map[rune]string, 100)
	for i, full := range halfToFullBase {
		m[full] = string(rune(0xFF61 + i))
	}
	for half, full := range halfToFullDakuten {
		m[full] = string([]rune{half, 0xFF9E})
	}
	for half, full := range halfToFullHandakuten {
		m[full] = string([]rune{half, 0xFF9F})
	}
	m[0x3099] = string(rune(0xFF9E))
	m[0x309A] = string(rune(0xFF9F))
	return m
}

func fnAsc(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		switch {
		case r == 0x3000:
			sb.WriteByte(' ')
		case r >= 0xFF01 && r <= 0xFF5E:
			sb.WriteRune(r - 0xFF01 + 0x21)
		default:
			if hw, ok := fullToHalfKatakana[r]; ok {
				sb.WriteString(hw)
			} else {
				sb.WriteRune(r)
			}
		}
	}
	return value.String(sb.String())
}

func fnJis(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, e := ToString(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	runes := []rune(s)
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == ' ':
			sb.WriteRune(0x3000)
		case r >= 0x21 && r <= 0x7E:
			sb.WriteRune(r - 0x21 + 0xFF01)
		case r >= 0xFF61 && r <= 0xFF9F:
			if i+1 < len(runes) {
				if runes[i+1] == 0xFF9E {
					if voiced, ok := halfToFullDakuten[r]; ok {
						sb.WriteRune(voiced)
						i++
						continue
					}
				} else if runes[i+1] == 0xFF9F {
					if semi, ok := halfToFullHandakuten[r]; ok {
						sb.WriteRune(semi)
						i++
						continue
					}
				}
			}
			sb.WriteRune(halfToFullBase[r-0xFF61])
		default:
			sb.WriteRune(r)
		}
	}
	return value.String(sb.String())
}

func fnPhonetic(_ Context, args []Arg) value.Value {
	if len(args) != 1 || args[0].Omitted {
		return value.Error(value.ErrValue)
	}
	if !args[0].IsRange && args[0].CellRef == nil {
		if args[0].Scalar.Kind == value.KindError {
			return args[0].Scalar
		}
		return value.Error(value.ErrValue)
	}
	var sb strings.Builder
	var errCode value.ErrorCode
	args[0].EachValue(func(v value.Value) bool {
		switch v.Kind {
		case value.KindError:
			errCode = v.Err
			return false
		case value.KindString:
			sb.WriteString(v.Str)
		}
		return true
	})
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	return value.String(sb.String())
}

// --- Statistical Parity Functions ---

func unaryRealMath(fn func(float64) float64) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) != 1 {
			return value.Error(value.ErrValue)
		}
		x, errCode := ToNumber(args[0].AsScalar())
		if errCode != value.ErrNone {
			return value.Error(errCode)
		}
		res := fn(x)
		if math.IsNaN(res) || math.IsInf(res, 0) {
			return value.Error(value.ErrNum)
		}
		if res == 0 {
			res = 0
		}
		return value.Number(res)
	}
}
