package funcs

import (
	"testing"
	"time"

	"opengrid/internal/core/value"
)

func rangeArg(rows, cols int, vals ...value.Value) Arg {
	return Arg{
		IsRange: true,
		Matrix:  Matrix{Rows: rows, Cols: cols, Data: vals},
	}
}

func TestWave17_ModeEarliestTieBreak(t *testing.T) {
	ctx := Context{}
	r := NewDefaultRegistry()

	hRange := rangeArg(10, 1,
		value.Number(3), value.Number(1), value.Number(4), value.Number(1), value.Number(5),
		value.Number(9), value.Number(2), value.Number(6), value.Number(5), value.Number(3),
	)

	for _, name := range []string{"MODE", "MODE.SNGL"} {
		fn, ok := r.Lookup(name)
		if !ok {
			t.Fatalf("missing function %s", name)
		}
		got := fn(ctx, []Arg{hRange})
		if got.Kind != value.KindNumber || got.Num != 3 {
			t.Fatalf("%s(H1:H10) = %#v, want 3", name, got)
		}
	}

	// Tie between 20 (second occurrence first) and 10 (earlier first occurrence).
	tieRange := rangeArg(4, 1, value.Number(10), value.Number(20), value.Number(20), value.Number(10))
	got := fnMode(ctx, []Arg{tieRange})
	if got.Kind != value.KindNumber || got.Num != 10 {
		t.Fatalf("MODE([10,20,20,10]) = %#v, want 10", got)
	}

	// No duplicates -> #N/A.
	uniqueRange := rangeArg(3, 1, value.Number(1), value.Number(2), value.Number(3))
	got = fnMode(ctx, []Arg{uniqueRange})
	if got.Kind != value.KindError || got.Err != value.ErrNA {
		t.Fatalf("MODE([1,2,3]) = %#v, want #N/A", got)
	}
}

func TestWave17_ExcelBinarySearchLookups(t *testing.T) {
	ctx := Context{}

	hVals := []value.Value{
		value.Number(3), value.Number(1), value.Number(4), value.Number(1), value.Number(5),
		value.Number(9), value.Number(2), value.Number(6), value.Number(5), value.Number(3),
	}
	iVals := []value.Value{
		value.String("apple"), value.String("Banana"), value.String("cherry"), value.String("date"), value.String("Elder"),
		value.String("fig"), value.String("grape"), value.String("apple"), value.String("kiwi"), value.String("lemon"),
	}
	kVals := []value.Value{
		value.Number(2.5), value.Number(3.1), value.Number(4.9), value.Number(5.2), value.Number(6.8),
		value.Number(7.1), value.Number(8.4), value.Number(9.9), value.Number(10.2), value.Number(11.6),
	}

	hRange := rangeArg(10, 1, hVals...)
	kRange := rangeArg(10, 1, kVals...)

	// Build 10x4 table H1:K10 (col 0 = H, col 1 = I, col 2 = empty, col 3 = K).
	hkData := make([]value.Value, 10*4)
	for r := 0; r < 10; r++ {
		hkData[r*4+0] = hVals[r]
		hkData[r*4+1] = iVals[r]
		hkData[r*4+2] = value.Empty()
		hkData[r*4+3] = kVals[r]
	}
	hkTable := rangeArg(10, 4, hkData...)

	// =MATCH(4.5, H1:H10, 1) -> 4
	gotMatch := fnMatch(ctx, []Arg{numArg(4.5), hRange, numArg(1)})
	if gotMatch.Kind != value.KindNumber || gotMatch.Num != 4 {
		t.Fatalf("MATCH(4.5, H1:H10, 1) = %#v, want 4", gotMatch)
	}

	// =VLOOKUP(2.5, H1:K10, 2, TRUE) -> "Banana"
	gotVLookup := fnVLookup(ctx, []Arg{numArg(2.5), hkTable, numArg(2), {Scalar: value.Bool(true)}})
	if gotVLookup.Kind != value.KindString || gotVLookup.Str != "Banana" {
		t.Fatalf("VLOOKUP(2.5, H1:K10, 2, TRUE) = %#v, want \"Banana\"", gotVLookup)
	}

	// =HLOOKUP(2.5, H_row:I_row, 2, TRUE) -> "Banana"
	hiRowData := append(append([]value.Value{}, hVals...), iVals...)
	hiRowTable := rangeArg(2, 10, hiRowData...)
	gotHLookup := fnHLookup(ctx, []Arg{numArg(2.5), hiRowTable, numArg(2), {Scalar: value.Bool(true)}})
	if gotHLookup.Kind != value.KindString || gotHLookup.Str != "Banana" {
		t.Fatalf("HLOOKUP(2.5, H:I, 2, TRUE) = %#v, want \"Banana\"", gotHLookup)
	}

	// =LOOKUP(4, H1:H10, K1:K10) -> 4.9
	gotLookupVec := fnLookup(ctx, []Arg{numArg(4), hRange, kRange})
	if gotLookupVec.Kind != value.KindNumber || gotLookupVec.Num != 4.9 {
		t.Fatalf("LOOKUP(4, H1:H10, K1:K10) = %#v, want 4.9", gotLookupVec)
	}

	// Array form LOOKUP (Rows >= Cols): searches first col (H), returns last col (K).
	gotLookupArrTall := fnLookup(ctx, []Arg{numArg(4), hkTable})
	if gotLookupArrTall.Kind != value.KindNumber || gotLookupArrTall.Num != 4.9 {
		t.Fatalf("LOOKUP(4, H1:K10) = %#v, want 4.9", gotLookupArrTall)
	}

	// Array form LOOKUP (Cols > Rows): searches first row (H), returns last row (K).
	hkWideData := make([]value.Value, 2*10)
	copy(hkWideData[:10], hVals)
	copy(hkWideData[10:], kVals)
	hkWide := rangeArg(2, 10, hkWideData...)
	gotLookupArrWide := fnLookup(ctx, []Arg{numArg(4), hkWide})
	if gotLookupArrWide.Kind != value.KindNumber || gotLookupArrWide.Num != 4.9 {
		t.Fatalf("LOOKUP(4, H_row:K_row) = %#v, want 4.9", gotLookupArrWide)
	}

	// Duplicate exact match returns last consecutive duplicate.
	dups := rangeArg(5, 1, value.Number(1), value.Number(2), value.Number(2), value.Number(2), value.Number(5))
	gotDup := fnMatch(ctx, []Arg{numArg(2), dups, numArg(1)})
	if gotDup.Kind != value.KindNumber || gotDup.Num != 4 {
		t.Fatalf("MATCH(2, [1,2,2,2,5], 1) = %#v, want 4", gotDup)
	}

	// Descending MATCH(..., -1) with duplicate exact match and approximate match.
	desc := rangeArg(4, 1, value.Number(10), value.Number(8), value.Number(8), value.Number(5))
	gotDescDup := fnMatch(ctx, []Arg{numArg(8), desc, numArg(-1)})
	if gotDescDup.Kind != value.KindNumber || gotDescDup.Num != 3 {
		t.Fatalf("MATCH(8, [10,8,8,5], -1) = %#v, want 3", gotDescDup)
	}
	gotDescApprox := fnMatch(ctx, []Arg{numArg(6), desc, numArg(-1)})
	if gotDescApprox.Kind != value.KindNumber || gotDescApprox.Num != 3 {
		t.Fatalf("MATCH(6, [10,8,8,5], -1) = %#v, want 3", gotDescApprox)
	}

	// Non-comparable elements (empty, string) skipped cleanly when probing outward.
	mixed := rangeArg(5, 1, value.Number(1), value.Empty(), value.String("skip"), value.Number(4), value.Number(5))
	gotMixed := fnMatch(ctx, []Arg{numArg(3), mixed, numArg(1)})
	if gotMixed.Kind != value.KindNumber || gotMixed.Num != 1 {
		t.Fatalf("MATCH(3, [1,empty,\"skip\",4,5], 1) = %#v, want 1", gotMixed)
	}
}

func TestWave17_AddressR1C1AndValidation(t *testing.T) {
	ctx := Context{}

	cases := []struct {
		name string
		args []Arg
		want string
	}{
		{"R1C1 abs 1", []Arg{numArg(3), numArg(4), numArg(1), {Scalar: value.Bool(false)}}, "R3C4"},
		{"R1C1 abs omitted", []Arg{numArg(3), numArg(4), {Omitted: true}, {Scalar: value.Bool(false)}}, "R3C4"},
		{"R1C1 abs 2", []Arg{numArg(3), numArg(4), numArg(2), {Scalar: value.Bool(false)}}, "R3C[4]"},
		{"R1C1 abs 3", []Arg{numArg(3), numArg(4), numArg(3), {Scalar: value.Bool(false)}}, "R[3]C4"},
		{"R1C1 abs 4", []Arg{numArg(3), numArg(4), numArg(4), {Scalar: value.Bool(false)}}, "R[3]C[4]"},
		{"R1C1 quoted sheet", []Arg{numArg(3), numArg(4), numArg(2), {Scalar: value.Bool(false)}, {Scalar: value.String("Sheet 2")}}, "'Sheet 2'!R3C[4]"},
		{"R1C1 unquoted sheet", []Arg{numArg(3), numArg(4), numArg(2), {Scalar: value.Bool(false)}, {Scalar: value.String("Sheet2")}}, "Sheet2!R3C[4]"},
		{"A1 quoted sheet", []Arg{numArg(3), numArg(4), numArg(2), {Scalar: value.Bool(true)}, {Scalar: value.String("Sheet 2")}}, "'Sheet 2'!D$3"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := fnAddress(ctx, tc.args)
			if got.Kind != value.KindString || got.Str != tc.want {
				t.Fatalf("ADDRESS = %#v, want %q", got, tc.want)
			}
		})
	}

	errCases := []struct {
		name string
		args []Arg
	}{
		{"row < 1", []Arg{numArg(0), numArg(1)}},
		{"col < 1", []Arg{numArg(1), numArg(0)}},
		{"abs_num < 1", []Arg{numArg(1), numArg(1), numArg(0)}},
		{"abs_num > 4", []Arg{numArg(1), numArg(1), numArg(5)}},
	}

	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			got := fnAddress(ctx, tc.args)
			if got.Kind != value.KindError || got.Err != value.ErrValue {
				t.Fatalf("ADDRESS = %#v, want #VALUE!", got)
			}
		})
	}
}

func TestWave17_DateDifYDAndSubUnits(t *testing.T) {
	ctx := Context{}

	got := fnDateDif(ctx, []Arg{numArg(45000), numArg(45400), {Scalar: value.String("YD")}})
	if got.Kind != value.KindNumber || got.Num != 34 {
		t.Fatalf("DATEDIF(45000, 45400, \"YD\") = %#v, want 34", got)
	}

	// Case-insensitive unit
	got = fnDateDif(ctx, []Arg{numArg(45000), numArg(45400), {Scalar: value.String("yd")}})
	if got.Kind != value.KindNumber || got.Num != 34 {
		t.Fatalf("DATEDIF(45000, 45400, \"yd\") = %#v, want 34", got)
	}

	// Leap-year Feb 29 clamping in YD
	s2020Feb29 := DateToSerial(time.Date(2020, 2, 29, 0, 0, 0, 0, time.UTC))
	s2021Mar01 := DateToSerial(time.Date(2021, 3, 1, 0, 0, 0, 0, time.UTC))
	if g := fnDateDif(ctx, []Arg{numArg(s2020Feb29), numArg(s2021Mar01), {Scalar: value.String("YD")}}); g.Kind != value.KindNumber || g.Num != 1 {
		t.Fatalf("DATEDIF(2020-02-29, 2021-03-01, YD) = %#v, want 1", g)
	}

	s2021Feb27 := DateToSerial(time.Date(2021, 2, 27, 0, 0, 0, 0, time.UTC))
	if g := fnDateDif(ctx, []Arg{numArg(s2020Feb29), numArg(s2021Feb27), {Scalar: value.String("YD")}}); g.Kind != value.KindNumber || g.Num != 364 {
		t.Fatalf("DATEDIF(2020-02-29, 2021-02-27, YD) = %#v, want 364", g)
	}

	s2024Feb28 := DateToSerial(time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC))
	if g := fnDateDif(ctx, []Arg{numArg(s2020Feb29), numArg(s2024Feb28), {Scalar: value.String("YD")}}); g.Kind != value.KindNumber || g.Num != 365 {
		t.Fatalf("DATEDIF(2020-02-29, 2024-02-28, YD) = %#v, want 365", g)
	}

	// YM and MD checks
	sStart := DateToSerial(time.Date(2020, 5, 20, 0, 0, 0, 0, time.UTC))
	sEnd := DateToSerial(time.Date(2022, 3, 5, 0, 0, 0, 0, time.UTC))
	if g := fnDateDif(ctx, []Arg{numArg(sStart), numArg(sEnd), {Scalar: value.String("YM")}}); g.Kind != value.KindNumber || g.Num != 9 {
		t.Fatalf("DATEDIF(2020-05-20, 2022-03-05, YM) = %#v, want 9", g)
	}
	if g := fnDateDif(ctx, []Arg{numArg(sStart), numArg(sEnd), {Scalar: value.String("MD")}}); g.Kind != value.KindNumber || g.Num != 13 {
		t.Fatalf("DATEDIF(2020-05-20, 2022-03-05, MD) = %#v, want 13", g)
	}

	// start > end -> #NUM!
	if g := fnDateDif(ctx, []Arg{numArg(45400), numArg(45000), {Scalar: value.String("YD")}}); g.Kind != value.KindError || g.Err != value.ErrNum {
		t.Fatalf("DATEDIF(45400, 45000, YD) = %#v, want #NUM!", g)
	}
}

func TestWave17_TimeRoundingHourMinuteSecond(t *testing.T) {
	ctx := Context{}
	r := NewDefaultRegistry()

	hourFn, _ := r.Lookup("HOUR")
	minFn, _ := r.Lookup("MINUTE")
	secFn, _ := r.Lookup("SECOND")

	if g := secFn(ctx, []Arg{numArg(0.7534)}); g.Kind != value.KindNumber || g.Num != 54 {
		t.Fatalf("SECOND(0.7534) = %#v, want 54", g)
	}
	if g := minFn(ctx, []Arg{numArg(0.7534)}); g.Kind != value.KindNumber || g.Num != 4 {
		t.Fatalf("MINUTE(0.7534) = %#v, want 4", g)
	}
	if g := hourFn(ctx, []Arg{numArg(0.7534)}); g.Kind != value.KindNumber || g.Num != 18 {
		t.Fatalf("HOUR(0.7534) = %#v, want 18", g)
	}

	// Rounding near midnight wraps cleanly to 00:00:00.
	if g := hourFn(ctx, []Arg{numArg(0.999999)}); g.Kind != value.KindNumber || g.Num != 0 {
		t.Fatalf("HOUR(0.999999) = %#v, want 0", g)
	}
	if g := minFn(ctx, []Arg{numArg(0.999999)}); g.Kind != value.KindNumber || g.Num != 0 {
		t.Fatalf("MINUTE(0.999999) = %#v, want 0", g)
	}
	if g := secFn(ctx, []Arg{numArg(0.999999)}); g.Kind != value.KindNumber || g.Num != 0 {
		t.Fatalf("SECOND(0.999999) = %#v, want 0", g)
	}

	// With integer date prefix.
	if g := secFn(ctx, []Arg{numArg(45000.7534)}); g.Kind != value.KindNumber || g.Num != 54 {
		t.Fatalf("SECOND(45000.7534) = %#v, want 54", g)
	}
}
