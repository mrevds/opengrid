package xlsxio

import "testing"

func TestExportPrefixesLambdaParams(t *testing.T) {
	cases := map[string]string{
		"=LET(x,5,y,x*2,x+y)":              "_xlfn.LET(_xlpm.x,5,_xlpm.y,_xlpm.x*2,_xlpm.x+_xlpm.y)",
		"=REDUCE(0,A1:A5,LAMBDA(a,b,a+b))": "_xlfn.REDUCE(0,A1:A5,_xlfn.LAMBDA(_xlpm.a,_xlpm.b,_xlpm.a+_xlpm.b))",
		"=SUM(A1:A3)":                      "SUM(A1:A3)",
	}
	for in, want := range cases {
		if got := normalizeExportedFormula(in); got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}

func TestImportStripsXlpm(t *testing.T) {
	got := normalizeFastFormula("_xlfn.LET(_xlpm.x,5,_xlpm.x+1)")
	if got != "=LET(x,5,x+1)" {
		t.Errorf("got %q", got)
	}
}
