package funcs

import (
	"math"
	"math/cmplx"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func strArg(s string) Arg {
	return Arg{Scalar: value.String(s)}
}

func callFunc(t *testing.T, reg *Registry, name string, args ...Arg) value.Value {
	t.Helper()
	fn, ok := reg.Lookup(name)
	if !ok {
		t.Fatalf("function %q not registered", name)
	}
	return fn(Context{}, args)
}

func assertStrVal(t *testing.T, got value.Value, want, label string) {
	t.Helper()
	if got.Kind != value.KindString || got.Str != want {
		t.Fatalf("%s = %#v, want string %q", label, got, want)
	}
}

func assertNumVal(t *testing.T, got value.Value, want, tol float64, label string) {
	t.Helper()
	if got.Kind != value.KindNumber || math.Abs(got.Num-want) > tol {
		t.Fatalf("%s = %#v, want number %v (tol %v)", label, got, want, tol)
	}
}

func assertErrVal(t *testing.T, got value.Value, want value.ErrorCode, label string) {
	t.Helper()
	if got.Kind != value.KindError || got.Err != want {
		t.Fatalf("%s = %#v, want error %v", label, got, want)
	}
}

func assertComplexNear(t *testing.T, reg *Registry, got value.Value, wantRe, wantIm float64, wantSuffix string, tol float64, label string) {
	t.Helper()
	if got.Kind != value.KindString {
		t.Fatalf("%s = %#v, want complex string", label, got)
	}
	re, im, suf, err := parseComplex(got.Str)
	if err != value.ErrNone {
		t.Fatalf("%s = %q failed parseComplex: %v", label, got.Str, err)
	}
	if suf != wantSuffix {
		t.Fatalf("%s = %q suffix %q, want %q", label, got.Str, suf, wantSuffix)
	}
	if math.Abs(re-wantRe) > tol || math.Abs(im-wantIm) > tol {
		t.Fatalf("%s = %q (%v + %vi), want (%v + %vi) within %v", label, got.Str, re, im, wantRe, wantIm, tol)
	}
	_ = reg
}

func TestParityMissingByteText(t *testing.T) {
	reg := NewDefaultRegistry()
	registerParityMissing(reg)

	// LENB
	assertNumVal(t, callFunc(t, reg, "LENB", strArg("hello")), 5, 0, "LENB ascii")
	assertNumVal(t, callFunc(t, reg, "LENB", strArg("あいう")), 6, 0, "LENB hiragana")
	assertNumVal(t, callFunc(t, reg, "LENB", strArg("Aあ1ｶ漢　Ａ")), 11, 0, "LENB mixed DBCS")
	assertNumVal(t, callFunc(t, reg, "LENB", strArg("")), 0, 0, "LENB empty")
	assertErrVal(t, callFunc(t, reg, "LENB"), value.ErrValue, "LENB 0 args")

	// LEFTB
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("abcdef"), numArg(3)), "abc", "LEFTB ascii")
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("あいう")), "", "LEFTB default 1 byte splits 2-byte char")
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("あいう"), numArg(2)), "あ", "LEFTB 2 bytes")
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("あいう"), numArg(3)), "あ", "LEFTB 3 bytes fits 1 char")
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("AあB"), numArg(3)), "Aあ", "LEFTB mixed")
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("AあB"), numArg(2)), "A", "LEFTB mixed partial")
	assertStrVal(t, callFunc(t, reg, "LEFTB", strArg("AあB"), numArg(10)), "AあB", "LEFTB overflow")
	assertErrVal(t, callFunc(t, reg, "LEFTB", strArg("abc"), numArg(-1)), value.ErrValue, "LEFTB negative")

	// RIGHTB
	assertStrVal(t, callFunc(t, reg, "RIGHTB", strArg("abcdef"), numArg(3)), "def", "RIGHTB ascii")
	assertStrVal(t, callFunc(t, reg, "RIGHTB", strArg("あいう")), "", "RIGHTB default 1 byte")
	assertStrVal(t, callFunc(t, reg, "RIGHTB", strArg("あいう"), numArg(2)), "う", "RIGHTB 2 bytes")
	assertStrVal(t, callFunc(t, reg, "RIGHTB", strArg("あいう"), numArg(3)), "う", "RIGHTB 3 bytes")
	assertStrVal(t, callFunc(t, reg, "RIGHTB", strArg("AあB"), numArg(3)), "あB", "RIGHTB mixed")
	assertStrVal(t, callFunc(t, reg, "RIGHTB", strArg("AあB"), numArg(2)), "B", "RIGHTB mixed partial")
	assertErrVal(t, callFunc(t, reg, "RIGHTB", strArg("abc"), numArg(-1)), value.ErrValue, "RIGHTB negative")

	// MIDB
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("あいう"), numArg(1), numArg(2)), "あ", "MIDB first")
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("あいう"), numArg(3), numArg(2)), "い", "MIDB middle")
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("あいう"), numArg(3), numArg(4)), "いう", "MIDB middle+end")
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("AあB"), numArg(2), numArg(2)), "あ", "MIDB mixed")
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("AあB"), numArg(2), numArg(3)), "あB", "MIDB mixed 3 bytes")
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("あいう"), numArg(2), numArg(2)), "", "MIDB unaligned 2..3")
	assertStrVal(t, callFunc(t, reg, "MIDB", strArg("abc"), numArg(1), numArg(0)), "", "MIDB 0 bytes")
	assertErrVal(t, callFunc(t, reg, "MIDB", strArg("abc"), numArg(0), numArg(1)), value.ErrValue, "MIDB start 0")
	assertErrVal(t, callFunc(t, reg, "MIDB", strArg("abc"), numArg(1), numArg(-1)), value.ErrValue, "MIDB neg len")

	// FINDB
	assertNumVal(t, callFunc(t, reg, "FINDB", strArg("い"), strArg("あいう")), 3, 0, "FINDB middle")
	assertNumVal(t, callFunc(t, reg, "FINDB", strArg("B"), strArg("AあB")), 4, 0, "FINDB after DBCS")
	assertNumVal(t, callFunc(t, reg, "FINDB", strArg("い"), strArg("あいうい"), numArg(4)), 7, 0, "FINDB with start_num")
	assertNumVal(t, callFunc(t, reg, "FINDB", strArg(""), strArg("あい"), numArg(2)), 2, 0, "FINDB empty needle")
	assertErrVal(t, callFunc(t, reg, "FINDB", strArg("い"), strArg("あいう"), numArg(4)), value.ErrValue, "FINDB past target")
	assertErrVal(t, callFunc(t, reg, "FINDB", strArg("a"), strArg("A")), value.ErrValue, "FINDB case sensitive")
	assertErrVal(t, callFunc(t, reg, "FINDB", strArg("a"), strArg("abc"), numArg(10)), value.ErrValue, "FINDB start out of range")

	// SEARCHB
	assertNumVal(t, callFunc(t, reg, "SEARCHB", strArg("b"), strArg("AあB")), 4, 0, "SEARCHB case insensitive")
	assertNumVal(t, callFunc(t, reg, "SEARCHB", strArg("?b"), strArg("AあB")), 2, 0, "SEARCHB wildcard ?")
	assertNumVal(t, callFunc(t, reg, "SEARCHB", strArg("い*"), strArg("あいう")), 3, 0, "SEARCHB wildcard *")
	assertNumVal(t, callFunc(t, reg, "SEARCHB", strArg("~?"), strArg("あ?い")), 3, 0, "SEARCHB escaped ~?")
	assertErrVal(t, callFunc(t, reg, "SEARCHB", strArg("z"), strArg("あいう")), value.ErrValue, "SEARCHB not found")

	// REPLACEB
	assertStrVal(t, callFunc(t, reg, "REPLACEB", strArg("あいう"), numArg(3), numArg(2), strArg("X")), "あXう", "REPLACEB DBCS")
	assertStrVal(t, callFunc(t, reg, "REPLACEB", strArg("AあB"), numArg(2), numArg(2), strArg("XY")), "AXYB", "REPLACEB mixed")
	assertStrVal(t, callFunc(t, reg, "REPLACEB", strArg("abcdef"), numArg(3), numArg(2), strArg("XY")), "abXYef", "REPLACEB ascii")
	assertStrVal(t, callFunc(t, reg, "REPLACEB", strArg("abc"), numArg(2), numArg(0), strArg("X")), "aXbc", "REPLACEB 0 bytes insert")
	assertStrVal(t, callFunc(t, reg, "REPLACEB", strArg("あい"), numArg(2), numArg(0), strArg("X")), "あXい", "REPLACEB 0 bytes mid-rune")
	assertErrVal(t, callFunc(t, reg, "REPLACEB", strArg("abc"), numArg(0), numArg(1), strArg("X")), value.ErrValue, "REPLACEB start 0")
	assertErrVal(t, callFunc(t, reg, "REPLACEB", strArg("abc"), numArg(1), numArg(-1), strArg("X")), value.ErrValue, "REPLACEB neg bytes")
}

func TestParityMissingComplex(t *testing.T) {
	reg := NewDefaultRegistry()
	registerParityMissing(reg)

	// COMPLEX
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(3), numArg(4)), "3+4i", "COMPLEX 3+4i")
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(3), numArg(4), strArg("j")), "3+4j", "COMPLEX 3+4j")
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(0), numArg(1)), "i", "COMPLEX i")
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(0), numArg(-1), strArg("j")), "-j", "COMPLEX -j")
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(3), numArg(-1)), "3-i", "COMPLEX 3-i")
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(3), numArg(0)), "3", "COMPLEX real only")
	assertStrVal(t, callFunc(t, reg, "COMPLEX", numArg(0), numArg(0)), "0", "COMPLEX zero")
	assertErrVal(t, callFunc(t, reg, "COMPLEX", numArg(3), numArg(4), strArg("k")), value.ErrValue, "COMPLEX bad suffix k")
	assertErrVal(t, callFunc(t, reg, "COMPLEX", numArg(3), numArg(4), strArg("I")), value.ErrValue, "COMPLEX bad suffix I")

	// IMREAL & IMAGINARY
	assertNumVal(t, callFunc(t, reg, "IMREAL", strArg("6-9i")), 6, 0, "IMREAL 6-9i")
	assertNumVal(t, callFunc(t, reg, "IMAGINARY", strArg("6-9i")), -9, 0, "IMAGINARY 6-9i")
	assertNumVal(t, callFunc(t, reg, "IMREAL", strArg("i")), 0, 0, "IMREAL i")
	assertNumVal(t, callFunc(t, reg, "IMAGINARY", strArg("-j")), -1, 0, "IMAGINARY -j")
	assertNumVal(t, callFunc(t, reg, "IMAGINARY", strArg("+i")), 1, 0, "IMAGINARY +i")
	assertNumVal(t, callFunc(t, reg, "IMREAL", strArg("1e-3+2e2i")), 0.001, 1e-12, "IMREAL sci")
	assertNumVal(t, callFunc(t, reg, "IMAGINARY", strArg("1e-3+2e2i")), 200, 1e-12, "IMAGINARY sci")
	assertNumVal(t, callFunc(t, reg, "IMREAL", numArg(-2.5)), -2.5, 0, "IMREAL numeric cell")
	assertNumVal(t, callFunc(t, reg, "IMAGINARY", numArg(-2.5)), 0, 0, "IMAGINARY numeric cell")
	assertErrVal(t, callFunc(t, reg, "IMREAL", strArg("invalid")), value.ErrNum, "IMREAL invalid string")
	assertErrVal(t, callFunc(t, reg, "IMREAL", strArg("3+4k")), value.ErrNum, "IMREAL bad unit")
	assertErrVal(t, callFunc(t, reg, "IMREAL", strArg("1+2+3i")), value.ErrNum, "IMREAL double sign")
	assertErrVal(t, callFunc(t, reg, "IMREAL", Arg{Scalar: value.Bool(true)}), value.ErrValue, "IMREAL bool")

	// IMABS, IMARGUMENT, IMCONJUGATE
	assertNumVal(t, callFunc(t, reg, "IMABS", strArg("5+12i")), 13, 1e-12, "IMABS 5+12i")
	assertNumVal(t, callFunc(t, reg, "IMABS", strArg("0")), 0, 0, "IMABS 0")
	assertNumVal(t, callFunc(t, reg, "IMARGUMENT", strArg("3+4i")), math.Atan2(4, 3), 1e-12, "IMARGUMENT 3+4i")
	assertNumVal(t, callFunc(t, reg, "IMARGUMENT", strArg("-1")), math.Pi, 1e-12, "IMARGUMENT -1")
	assertErrVal(t, callFunc(t, reg, "IMARGUMENT", strArg("0")), value.ErrNum, "IMARGUMENT 0")
	assertStrVal(t, callFunc(t, reg, "IMCONJUGATE", strArg("3+4i")), "3-4i", "IMCONJUGATE 3+4i")
	assertStrVal(t, callFunc(t, reg, "IMCONJUGATE", strArg("3-j")), "3+j", "IMCONJUGATE 3-j")

	// IMSUM, IMSUB, IMPRODUCT, IMDIV, IMPOWER, IMSQRT
	assertStrVal(t, callFunc(t, reg, "IMSUM", strArg("3+4i"), strArg("5-3i")), "8+i", "IMSUM")
	assertStrVal(t, callFunc(t, reg, "IMSUM", numArg(5), strArg("2+3j")), "7+3j", "IMSUM real + j")
	assertStrVal(t, callFunc(t, reg, "IMSUM", strArg("3+4i"), strArg("-3-4i")), "0", "IMSUM cancel to 0")
	assertErrVal(t, callFunc(t, reg, "IMSUM", strArg("3+4i"), strArg("5-3j")), value.ErrValue, "IMSUM mixed i/j")

	rng := Arg{
		IsRange: true,
		Matrix: Matrix{
			Rows: 3,
			Cols: 1,
			Data: []value.Value{value.String("1+2i"), value.Empty(), value.String("3-i")},
		},
	}
	assertStrVal(t, callFunc(t, reg, "IMSUM", rng), "4+i", "IMSUM range skips empty")
	assertStrVal(t, callFunc(t, reg, "IMPRODUCT", rng), "5+5i", "IMPRODUCT range skips empty")

	assertStrVal(t, callFunc(t, reg, "IMSUB", strArg("13+4i"), strArg("5+3i")), "8+i", "IMSUB")
	assertErrVal(t, callFunc(t, reg, "IMSUB", strArg("1+i"), strArg("1+j")), value.ErrValue, "IMSUB mixed i/j")

	assertStrVal(t, callFunc(t, reg, "IMPRODUCT", strArg("3+4i"), strArg("5-3i")), "27+11i", "IMPRODUCT")
	assertStrVal(t, callFunc(t, reg, "IMPRODUCT", strArg("1+i"), strArg("1-i")), "2", "IMPRODUCT real result")
	assertStrVal(t, callFunc(t, reg, "IMPRODUCT", strArg("1+2j"), numArg(3)), "3+6j", "IMPRODUCT j * real")
	assertErrVal(t, callFunc(t, reg, "IMPRODUCT", strArg("1+i"), strArg("1+j")), value.ErrValue, "IMPRODUCT mixed i/j")

	assertStrVal(t, callFunc(t, reg, "IMDIV", strArg("-238+240i"), strArg("10+24i")), "5+12i", "IMDIV")
	assertErrVal(t, callFunc(t, reg, "IMDIV", strArg("1+i"), strArg("0")), value.ErrNum, "IMDIV zero")
	assertErrVal(t, callFunc(t, reg, "IMDIV", strArg("1+i"), strArg("1+j")), value.ErrValue, "IMDIV mixed i/j")

	assertComplexNear(t, reg, callFunc(t, reg, "IMPOWER", strArg("2+3i"), numArg(3)), -46, 9, "i", 1e-11, "IMPOWER (2+3i)^3")
	assertComplexNear(t, reg, callFunc(t, reg, "IMPOWER", strArg("j"), numArg(2)), -1, 0, "", 1e-12, "IMPOWER j^2")
	assertComplexNear(t, reg, callFunc(t, reg, "IMPOWER", strArg("4"), numArg(0.5)), 2, 0, "", 1e-12, "IMPOWER 4^0.5")
	assertStrVal(t, callFunc(t, reg, "IMPOWER", strArg("0"), numArg(2)), "0", "IMPOWER 0^2")
	assertErrVal(t, callFunc(t, reg, "IMPOWER", strArg("0"), numArg(0)), value.ErrNum, "IMPOWER 0^0")
	assertErrVal(t, callFunc(t, reg, "IMPOWER", strArg("0"), numArg(-1)), value.ErrNum, "IMPOWER 0^-1")

	assertComplexNear(t, reg, callFunc(t, reg, "IMSQRT", strArg("1+i")), math.Sqrt((math.Sqrt2+1)/2), math.Sqrt((math.Sqrt2-1)/2), "i", 1e-12, "IMSQRT 1+i")
	assertStrVal(t, callFunc(t, reg, "IMSQRT", strArg("-1")), "i", "IMSQRT -1")
	assertComplexNear(t, reg, callFunc(t, reg, "IMSQRT", strArg("3+4j")), 2, 1, "j", 1e-12, "IMSQRT 3+4j")

	// IMEXP, IMLN, IMLOG10, IMLOG2
	z := complex(3, 4)
	expZ := cmplx.Exp(z)
	assertComplexNear(t, reg, callFunc(t, reg, "IMEXP", strArg("3+4i")), real(expZ), imag(expZ), "i", 1e-11, "IMEXP 3+4i")
	assertStrVal(t, callFunc(t, reg, "IMEXP", strArg("0")), "1", "IMEXP 0")

	lnZ := cmplx.Log(z)
	assertComplexNear(t, reg, callFunc(t, reg, "IMLN", strArg("3+4i")), real(lnZ), imag(lnZ), "i", 1e-12, "IMLN 3+4i")
	assertStrVal(t, callFunc(t, reg, "IMLN", strArg("1")), "0", "IMLN 1")
	assertErrVal(t, callFunc(t, reg, "IMLN", strArg("0")), value.ErrNum, "IMLN 0")

	log10Z := cmplx.Log10(z)
	assertComplexNear(t, reg, callFunc(t, reg, "IMLOG10", strArg("3+4i")), real(log10Z), imag(log10Z), "i", 1e-12, "IMLOG10 3+4i")
	assertStrVal(t, callFunc(t, reg, "IMLOG10", strArg("10")), "1", "IMLOG10 10")
	assertErrVal(t, callFunc(t, reg, "IMLOG10", strArg("0")), value.ErrNum, "IMLOG10 0")

	log2Z := cmplx.Log(z) / complex(math.Ln2, 0)
	assertComplexNear(t, reg, callFunc(t, reg, "IMLOG2", strArg("3+4i")), real(log2Z), imag(log2Z), "i", 1e-12, "IMLOG2 3+4i")
	assertStrVal(t, callFunc(t, reg, "IMLOG2", strArg("8")), "3", "IMLOG2 8")
	assertErrVal(t, callFunc(t, reg, "IMLOG2", strArg("0")), value.ErrNum, "IMLOG2 0")

	// Trig & Hyperbolic IM*
	trigTests := []struct {
		name string
		want complex128
	}{
		{"IMSIN", cmplx.Sin(z)},
		{"IMCOS", cmplx.Cos(z)},
		{"IMTAN", cmplx.Sin(z) / cmplx.Cos(z)},
		{"IMCSC", 1 / cmplx.Sin(z)},
		{"IMSEC", 1 / cmplx.Cos(z)},
		{"IMCOT", cmplx.Cos(z) / cmplx.Sin(z)},
		{"IMSINH", cmplx.Sinh(z)},
		{"IMCOSH", cmplx.Cosh(z)},
		{"IMCSCH", 1 / cmplx.Sinh(z)},
		{"IMSECH", 1 / cmplx.Cosh(z)},
	}
	for _, tc := range trigTests {
		assertComplexNear(t, reg, callFunc(t, reg, tc.name, strArg("3+4i")), real(tc.want), imag(tc.want), "i", 1e-11, tc.name)
	}
	assertStrVal(t, callFunc(t, reg, "IMCOSH", strArg("0")), "1", "IMCOSH 0")
	assertStrVal(t, callFunc(t, reg, "IMSECH", strArg("0")), "1", "IMSECH 0")
	assertStrVal(t, callFunc(t, reg, "IMSEC", strArg("0")), "1", "IMSEC 0")
	assertErrVal(t, callFunc(t, reg, "IMCSC", strArg("0")), value.ErrNum, "IMCSC 0")
	assertErrVal(t, callFunc(t, reg, "IMCOT", strArg("0")), value.ErrNum, "IMCOT 0")
	assertErrVal(t, callFunc(t, reg, "IMCSCH", strArg("0")), value.ErrNum, "IMCSCH 0")
}

func TestParityMissingWidthAndPhonetic(t *testing.T) {
	reg := NewDefaultRegistry()
	registerParityMissing(reg)

	// ASC
	assertStrVal(t, callFunc(t, reg, "ASC", strArg("ＡＢＣ　１２３！～")), "ABC 123!~", "ASC fullwidth ASCII")
	assertStrVal(t, callFunc(t, reg, "ASC", strArg("アイウガギグパピプ。「」、・ー゛゜")), "ｱｲｳｶﾞｷﾞｸﾞﾊﾟﾋﾟﾌﾟ｡｢｣､･ｰﾞﾟ", "ASC Katakana")
	assertStrVal(t, callFunc(t, reg, "ASC", strArg("あいう漢字")), "あいう漢字", "ASC preserves hiragana/kanji")

	// JIS & DBCS
	assertStrVal(t, callFunc(t, reg, "JIS", strArg("ABC 123!~")), "ＡＢＣ　１２３！～", "JIS ASCII")
	assertStrVal(t, callFunc(t, reg, "DBCS", strArg("ABC 123!~")), "ＡＢＣ　１２３！～", "DBCS ASCII")
	assertStrVal(t, callFunc(t, reg, "JIS", strArg("ｱｲｳｶﾞｷﾞｸﾞﾊﾟﾋﾟﾌﾟ｡｢｣､･ｰﾞﾟ")), "アイウガギグパピプ。「」、・ー゛゜", "JIS Katakana")
	assertStrVal(t, callFunc(t, reg, "DBCS", strArg("ｳﾞｧｲｵﾚｯﾄ")), "ヴァイオレット", "DBCS voiced vu")

	// Round-trip ASC <-> JIS
	origHW := "Hello, ｶﾞｷﾞｸﾞ ﾊﾟﾋﾟﾌﾟ! 123"
	jisVal := callFunc(t, reg, "JIS", strArg(origHW))
	assertStrVal(t, callFunc(t, reg, "ASC", Arg{Scalar: jisVal}), origHW, "ASC(JIS(x)) roundtrip")

	// Verify all 39 functions are registered (and _xlfn. resolution works)
	expected39 := []string{
		"LENB", "LEFTB", "RIGHTB", "MIDB", "FINDB", "SEARCHB", "REPLACEB",
		"COMPLEX", "IMREAL", "IMAGINARY", "IMABS", "IMARGUMENT", "IMCONJUGATE",
		"IMSUM", "IMSUB", "IMPRODUCT", "IMDIV", "IMPOWER", "IMSQRT",
		"IMEXP", "IMLN", "IMLOG10", "IMLOG2",
		"IMSIN", "IMCOS", "IMTAN", "IMCSC", "IMSEC", "IMCOT",
		"IMSINH", "IMCOSH", "IMCSCH", "IMSECH",
		"ASC", "JIS", "DBCS", "PHONETIC",
		"GAUSS", "PHI",
	}
	for _, name := range expected39 {
		if _, ok := reg.Lookup(name); !ok {
			t.Fatalf("expected %s to be registered", name)
		}
		if _, ok := reg.Lookup("_xlfn." + name); !ok {
			t.Fatalf("expected _xlfn.%s to resolve", name)
		}
	}

	// PHONETIC
	phonRange := Arg{
		IsRange: true,
		Matrix: Matrix{
			Rows: 2,
			Cols: 2,
			Data: []value.Value{
				value.String("トウ"),
				value.Number(42),
				value.Empty(),
				value.String("キョウ"),
			},
		},
	}
	assertStrVal(t, callFunc(t, reg, "PHONETIC", phonRange), "トウキョウ", "PHONETIC range")

	cellStr := Arg{CellRef: &coord.CellRef{Col: 0, Row: 0}, Scalar: value.String("ア")}
	assertStrVal(t, callFunc(t, reg, "PHONETIC", cellStr), "ア", "PHONETIC cell string")

	cellNum := Arg{CellRef: &coord.CellRef{Col: 0, Row: 0}, Scalar: value.Number(100)}
	assertStrVal(t, callFunc(t, reg, "PHONETIC", cellNum), "", "PHONETIC cell number")

	assertErrVal(t, callFunc(t, reg, "PHONETIC", strArg("literal")), value.ErrValue, "PHONETIC literal rejected")

	phonErrRange := Arg{
		IsRange: true,
		Matrix: Matrix{
			Rows: 1,
			Cols: 2,
			Data: []value.Value{value.String("ア"), value.Error(value.ErrRef)},
		},
	}
	assertErrVal(t, callFunc(t, reg, "PHONETIC", phonErrRange), value.ErrRef, "PHONETIC error propagation")
}

func TestParityMissingGaussAndPhi(t *testing.T) {
	reg := NewDefaultRegistry()

	// GAUSS
	assertNumVal(t, callFunc(t, reg, "GAUSS", numArg(2)), 0.477249868, 1e-8, "GAUSS(2)")
	assertNumVal(t, callFunc(t, reg, "GAUSS", numArg(0)), 0, 1e-12, "GAUSS(0)")
	assertNumVal(t, callFunc(t, reg, "GAUSS", numArg(1)), 0.341344746, 1e-8, "GAUSS(1)")
	assertNumVal(t, callFunc(t, reg, "GAUSS", numArg(-1)), -0.341344746, 1e-8, "GAUSS(-1)")
	assertErrVal(t, callFunc(t, reg, "GAUSS", strArg("bad")), value.ErrValue, "GAUSS non-numeric")
	assertErrVal(t, callFunc(t, reg, "GAUSS", Arg{Scalar: value.Error(value.ErrDiv0)}), value.ErrDiv0, "GAUSS error propagation")
	assertErrVal(t, callFunc(t, reg, "GAUSS"), value.ErrValue, "GAUSS 0 args")

	// PHI
	assertNumVal(t, callFunc(t, reg, "PHI", numArg(0.75)), 0.301137432, 1e-8, "PHI(0.75)")
	assertNumVal(t, callFunc(t, reg, "PHI", numArg(0)), 0.398942280, 1e-8, "PHI(0)")
	assertNumVal(t, callFunc(t, reg, "PHI", numArg(1)), 0.241970725, 1e-8, "PHI(1)")
	assertErrVal(t, callFunc(t, reg, "PHI", strArg("bad")), value.ErrValue, "PHI non-numeric")
	assertErrVal(t, callFunc(t, reg, "PHI", Arg{Scalar: value.Error(value.ErrNA)}), value.ErrNA, "PHI error propagation")
	assertErrVal(t, callFunc(t, reg, "PHI", numArg(1), numArg(2)), value.ErrValue, "PHI 2 args")
}
