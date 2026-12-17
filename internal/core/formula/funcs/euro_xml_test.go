package funcs_test

import (
	"math"
	"testing"

	"opengrid/internal/core/value"
)

func TestEuroConvertAndFilterXML(t *testing.T) {
	num := map[string]float64{
		`=EUROCONVERT(1,"DEM","EUR")`:      0.51,
		`=EUROCONVERT(1,"EUR","DEM")`:      1.96,
		`=EUROCONVERT(1,"DEM","FRF")`:      3.35,
		`=EUROCONVERT(100,"EUR","ITL")`:    193627,
		`=EUROCONVERT(1,"EUR","DEM",TRUE)`: 1.95583,
		`=EUROCONVERT(5,"eur","eur")`:      5,
	}
	for f, want := range num {
		if got := evalWave17Formula(t, f); got.Kind != value.KindNumber || math.Abs(got.Num-want) > 1e-9 {
			t.Errorf("%s = %v, want %v", f, got.DisplayString(), want)
		}
	}
	if got := evalWave17Formula(t, `=EUROCONVERT(1,"USD","EUR")`); got.Kind != value.KindError {
		t.Errorf("unknown currency must error, got %v", got.DisplayString())
	}
	x := `"<a><b id='1'>x</b><b id='2'>7</b></a>"`
	if got := evalWave17Formula(t, `=FILTERXML(`+x+`,"//b[@id='2']")`); got.Kind != value.KindNumber || got.Num != 7 {
		t.Errorf("predicate: %v", got.DisplayString())
	}
	if got := evalWave17Formula(t, `=FILTERXML(`+x+`,"/a/b[1]")`); got.DisplayString() != "x" {
		t.Errorf("index: %v", got.DisplayString())
	}
	if got := evalWave17Formula(t, `=FILTERXML(`+x+`,"//b[2]/@id")`); got.Kind != value.KindNumber || got.Num != 2 {
		t.Errorf("attr: %v", got.DisplayString())
	}
	if got := evalWave17Formula(t, `=FILTERXML("<a>",  "//b")`); got.Kind != value.KindError {
		t.Errorf("bad xml must error")
	}
}
