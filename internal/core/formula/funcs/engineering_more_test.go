package funcs_test

import (
	"math"
	"testing"

	"opengrid/internal/core/value"
)

func TestEngineeringMoreMicrosoftExamples(t *testing.T) {
	str := map[string]string{
		`=DEC2BIN(9,4)`: "1001", `=DEC2BIN(-100)`: "1110011100", `=DEC2HEX(-54)`: "FFFFFFFFCA", `=DEC2HEX(28,5)`: "0001C",
		`=DEC2OCT(58,3)`: "072", `=BIN2HEX("11111011",4)`: "00FB", `=BIN2HEX("1111111111")`: "FFFFFFFFFF", `=BIN2OCT(1001,3)`: "011",
		`=HEX2BIN("F",8)`: "00001111", `=HEX2OCT("F",3)`: "017", `=OCT2BIN(3,3)`: "011", `=OCT2HEX(100)`: "40",
		`=HEX2BIN("FFFFFFFE00")`: "1000000000", `=DEC2BIN(-512)`: "1000000000",
	}
	for f, want := range str {
		if got := evalWave17Formula(t, f); got.Kind != value.KindString || got.Str != want {
			t.Errorf("%s = %v, want %q", f, got.DisplayString(), want)
		}
	}
	for _, f := range []string{`=DEC2BIN(512)`, `=DEC2BIN(9,2)`, `=BIN2DEC("2")`, `=HEX2DEC("G")`, `=DEC2BIN(1,0)`} {
		if got := evalWave17Formula(t, f); got.Kind != value.KindError {
			t.Errorf("%s must be an error, got %v", f, got.DisplayString())
		}
	}
	num := map[string]float64{
		`=HEX2DEC("FFFFFFFF5B")`: -165, `=HEX2DEC("3DA408B9")`: 1034160313, `=BIN2DEC(1111111111)`: -1, `=OCT2DEC(7777777533)`: -165,
		`=BESSELJ(1.9,2)`: 0.329925829, `=BESSELI(1.5,1)`: 0.981666428, `=BESSELK(1.5,1)`: 0.277387804, `=BESSELY(2.5,1)`: 0.145918138,
		`=BINOM.DIST.RANGE(60,0.75,48)`: 0.083975, `=BINOM.DIST.RANGE(60,0.75,45,50)`: 0.523629,
		`=SECH(1)`: 0.648054274, `=COTH(2)`: 1.037314721, `=CSCH(1.5)`: 0.4696424,
	}
	for f, want := range num {
		got := evalWave17Formula(t, f)
		tol := 1e-6
		if want == 0.083975 {
			tol = 1e-6
		}
		if got.Kind != value.KindNumber || math.Abs(got.Num-want) > tol {
			t.Errorf("%s = %v, want %v", f, got.DisplayString(), want)
		}
	}
}
