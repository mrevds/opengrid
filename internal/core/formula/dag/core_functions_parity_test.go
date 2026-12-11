package dag_test

import (
	"math"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// Reference values for functions that had no test. Sources:
//   - "docs": the worked example in Microsoft's help article for that function;
//   - "hand": computed by hand from the definition (shown where not obvious).
func TestCoreFunctionsParity(t *testing.T) {
	setup := func(sh *workbook.Sheet) {
		for i, v := range []float64{10, 20, 30} {
			sh.Grid.SetValue(coord.CellRef{Row: int32(i), Col: 0}, value.Number(v))    // A1:A3
			sh.Grid.SetValue(coord.CellRef{Row: int32(i), Col: 2}, value.Number(v*10)) // C1:C3
		}
		sh.Grid.SetValue(coord.CellRef{Row: 3, Col: 0}, value.String("Альфа")) // A4
	}
	type tc struct {
		formula string
		want    any // float64, string or bool
		eps     float64
	}
	cases := []tc{
		// --- Text (hand) ---
		{`=LEN("Альфа")`, 5.0, 0},
		{`=LEFT("Альфа",2)`, "Ал", 0},
		{`=RIGHT("Альфа",3)`, "ьфа", 0},
		{`=TRIM("  a   b  ")`, "a b", 0},
		{`=LOWER("АБВ")`, "абв", 0},
		{`=UPPER("abc")`, "ABC", 0},
		{`=PROPER("иван петров")`, "Иван Петров", 0},
		{`=SUBSTITUTE("a-b-c","-","+")`, "a+b+c", 0},
		{`=SUBSTITUTE("a-b-c","-","+",2)`, "a-b+c", 0},
		{`=REPLACE("abcdef",2,3,"X")`, "aXef", 0},
		{`=REPT("ab",3)`, "ababab", 0},
		{`=EXACT("a","A")`, false, 0},
		{`=CHAR(65)`, "A", 0},
		{`=CODE("A")`, 65.0, 0},
		{`=T(5)`, "", 0},
		{`=T("x")`, "x", 0},
		{`=CLEAN(CHAR(7)&"a")`, "a", 0},
		{`=NUMBERVALUE("1.234,5",",",".")`, 1234.5, 0},
		{`=UNICHAR(66)`, "B", 0},
		{`=TEXTAFTER("a-b-c","-")`, "b-c", 0},
		{`=VALUETOTEXT(123)`, "123", 0},
		{`=ENCODEURL("a b")`, "a%20b", 0},

		// --- Math ---
		{`=SQRT(16)`, 4.0, 0},
		{`=SIGN(-3)`, -1.0, 0},
		{`=ROUNDUP(3.2,0)`, 4.0, 0},
		{`=ROUNDUP(-3.2,0)`, -4.0, 0},
		{`=ROUNDDOWN(3.9,0)`, 3.0, 0},
		{`=MOD(-3,2)`, 1.0, 0},  // docs
		{`=MOD(3,-2)`, -1.0, 0}, // docs
		{`=POWER(2,10)`, 1024.0, 0},
		{`=LOG10(1000)`, 3.0, 1e-12},
		{`=LOG(8,2)`, 3.0, 1e-12},
		{`=CEILING(2.5,1)`, 3.0, 0},     // docs
		{`=CEILING(-2.5,-2)`, -4.0, 0},  // docs
		{`=FLOOR(3.7,2)`, 2.0, 0},       // docs
		{`=FLOOR(-2.5,-2)`, -2.0, 0},    // docs
		{`=TRUNC(-8.9)`, -8.0, 0},       // docs
		{`=EVEN(1.5)`, 2.0, 0},          // docs
		{`=EVEN(-1)`, -2.0, 0},          // docs
		{`=ODD(1.5)`, 3.0, 0},           // docs
		{`=ODD(2)`, 3.0, 0},             // docs
		{`=COMBIN(8,2)`, 28.0, 0},       // docs
		{`=PERMUT(100,3)`, 970200.0, 0}, // docs
		{`=GCD(24,36)`, 12.0, 0},
		{`=LCM(24,36)`, 72.0, 0},
		{`=ROMAN(499)`, "CDXCIX", 0}, // docs
		{`=ARABIC("LVII")`, 57.0, 0}, // docs
		{`=ASIN(1)`, math.Pi / 2, 1e-12},
		{`=ACOS(-1)`, math.Pi, 1e-12},
		{`=ATAN2(1,1)`, math.Pi / 4, 1e-12},
		{`=SUMSQ(3,4)`, 25.0, 0},            // docs
		{`=MROUND(10,3)`, 9.0, 0},           // docs
		{`=MROUND(-10,-3)`, -9.0, 0},        // docs
		{`=CEILING.PRECISE(-4.3)`, -4.0, 0}, // docs
		{`=FLOOR.PRECISE(-3.2)`, -4.0, 0},   // docs
		{`=FACTDOUBLE(7)`, 105.0, 0},        // docs
		{`=BASE(7,2)`, "111", 0},            // docs
		{`=DECIMAL("FF",16)`, 255.0, 0},     // docs
		{`=ACOSH(1)`, 0.0, 1e-12},
		{`=ATANH(0)`, 0.0, 1e-12},
		{`=SQRTPI(1)`, math.Sqrt(math.Pi), 1e-12},
		{`=MULTINOMIAL(2,3,4)`, 1260.0, 0}, // docs
		{`=DELTA(5,5)`, 1.0, 0},
		{`=GESTEP(-1,0)`, 0.0, 0},
		{`=COMBINA(4,3)`, 20.0, 0},     // docs
		{`=PERMUTATIONA(3,2)`, 9.0, 0}, // docs
		{`=RANDBETWEEN(5,5)`, 5.0, 0},
		{`=INDEX(MINVERSE({4,-1;2,0}),1,2)`, 0.5, 1e-12}, // hand: inverse = [[0,0.5],[-1,2]]
		{`=SUM(MUNIT(3))`, 3.0, 0},

		// --- Statistics ---
		{`=COUNTIF(A1:A3,">15")`, 2.0, 0},
		{`=COUNTIFS(A1:A3,">15",C1:C3,"<300")`, 1.0, 0},
		{`=AVERAGEIF(A1:A3,">15")`, 25.0, 0},
		{`=AVERAGEIFS(C1:C3,A1:A3,">15")`, 250.0, 0},
		{`=COUNTBLANK(A1:A5)`, 1.0, 0},
		{`=MIN(A1:A4)`, 10.0, 0},
		{`=LARGE({3,5,1},2)`, 3.0, 0},
		{`=SMALL({3,5,1},2)`, 3.0, 0},
		{`=RANK(20,A1:A3)`, 2.0, 0},
		{`=PERCENTILE({1,2,3,4},0.3)`, 1.9, 1e-12},                         // hand: 1 + 0.3*3 = 1.9
		{`=PERCENTILE.EXC({1,2,3,4},0.4)`, 2.0, 1e-12},                     // hand: rank 0.4*5 = 2
		{`=QUARTILE({1,2,4,7,8,9,10,12},1)`, 3.5, 1e-12},                   // docs
		{`=QUARTILE.EXC({6,7,15,36,39,40,41,42,43,47,49},1)`, 15.0, 1e-12}, // docs
		{`=MODE({1,2,2,3})`, 2.0, 0},
		{`=DEVSQ(4,5,8,7,11,4,3)`, 48.0, 1e-9},                          // docs
		{`=STANDARDIZE(42,40,1.5)`, 1.333333333, 1e-8},                  // docs
		{`=TRIMMEAN({4,5,6,7,2,3,4,5,1,2,3},0.2)`, 3.777777778, 1e-8},   // docs
		{`=FISHER(0.75)`, 0.972955075, 1e-8},                            // docs
		{`=AVEDEV(4,5,6,7,5,4,3)`, 1.020408163, 1e-8},                   // docs
		{`=GEOMEAN(4,5,8,7,11,4,3)`, 5.476986969, 1e-8},                 // docs
		{`=HARMEAN(4,5,8,7,11,4,3)`, 5.028375962, 1e-8},                 // docs
		{`=NORM.S.DIST(1.333333,TRUE)`, 0.908788726, 1e-8},              // docs
		{`=NORMSDIST(1.333333)`, 0.908788726, 1e-8},                     // docs (legacy name)
		{`=NORM.DIST(42,40,1.5,TRUE)`, 0.90878878, 1e-8},                // docs
		{`=NORM.S.INV(0.908789)`, 1.3333347, 1e-6},                      // docs
		{`=NORM.INV(0.908789,40,1.5)`, 42.000002, 1e-5},                 // docs
		{`=SLOPE({2,3,9,1,8,7,5},{6,5,11,7,5,4,4})`, 0.305555556, 1e-8}, // docs
		{`=INTERCEPT({2,3,9,1,8},{6,5,11,7,5})`, 0.048387097, 1e-8},     // docs
		{`=RSQ({2,3,9,1,8,7,5},{6,5,11,7,5,4,4})`, 0.057950192, 1e-8},   // docs
		{`=RANK.AVG(94,{89,88,92,101,94,97,95})`, 4.0, 0},               // docs
		{`=PROB({0,1,2,3},{0.2,0.3,0.1,0.4},2)`, 0.1, 1e-12},            // docs
		{`=AGGREGATE(9,4,{1,2,3})`, 6.0, 0},
		{`=AGGREGATE(14,6,{1,5,3},2)`, 3.0, 0},
		{`=AGGREGATE(15,6,{1,5,3},1)`, 1.0, 0},
		{`=AGGREGATE(10,0,{2,4,6})`, 4.0, 1e-12}, // hand: sample variance of 2,4,6
		{`=NORMDIST(42,40,1.5,TRUE)`, 0.90878878, 1e-8},
		{`=NORMSINV(0.908789)`, 1.3333347, 1e-6},
		{`=NPER(0.12/12,-100,-1000,10000)`, 60.0821229, 1e-6}, // docs, type 0

		// --- Financial (docs) ---
		{`=FV(0.06/12,10,-200,-500,1)`, 2581.403374, 1e-5},
		{`=PV(0.08/12,12*20,500,,0)`, -59777.14585, 1e-4},
		{`=NPV(0.1,-10000,3000,4200,6800)`, 1188.443412, 1e-5},
		{`=IRR({-70000,12000,15000,18000,21000,26000})`, 0.086630948, 1e-8},
		{`=SLN(30000,7500,10)`, 2250.0, 1e-9},
		{`=SYD(30000,7500,10,1)`, 4090.909091, 1e-5},
		{`=DDB(2400,300,10,1)`, 480.0, 1e-9},
		{`=IPMT(0.1/12,1,3*12,8000)`, -66.66666667, 1e-6},
		{`=PPMT(0.1/12,1,2*12,2000)`, -75.62318601, 1e-6},
		{`=CUMIPMT(0.09/12,30*12,125000,13,24,0)`, -11135.23213, 1e-4},
		{`=CUMPRINC(0.09/12,30*12,125000,13,24,0)`, -934.1071234, 1e-5},
		{`=MIRR({-120000,39000,30000,21000,37000,46000},0.1,0.12)`, 0.126094, 1e-6},
		{`=EFFECT(0.0525,4)`, 0.053542667, 1e-8},
		{`=NOMINAL(0.053543,4)`, 0.052500319, 1e-8},
		{`=RATE(4*12,-200,8000)`, 0.007701472, 1e-8},
		{`=NPER(0.12/12,-100,-1000,10000,1)`, 59.6738657, 1e-6},
		{`=XNPV(0.09,{-10000,2750,4250,3250,2750},{39448,39508,39751,39859,39904})`, 2086.647602, 1e-4},
		{`=XIRR({-10000,2750,4250,3250,2750},{39448,39508,39751,39859,39904})`, 0.373362535, 1e-6},
		{`=DAYS360(DATE(2011,1,30),DATE(2011,12,31))`, 330.0, 0},

		// --- Date and time (docs) ---
		{`=WEEKDAY(DATE(2008,2,14))`, 5.0, 0},
		{`=WEEKDAY(DATE(2008,2,14),2)`, 4.0, 0},
		{`=EOMONTH(DATE(2011,1,1),1)`, 40602.0, 0},
		{`=TIME(12,0,0)`, 0.5, 1e-12},
		{`=WEEKNUM(DATE(2012,3,9))`, 10.0, 0},
		{`=WEEKNUM(DATE(2012,3,9),2)`, 11.0, 0},
		{`=ISOWEEKNUM(DATE(2012,3,9))`, 10.0, 0},
		{`=DAYS(DATE(2021,3,15),DATE(2021,2,1))`, 42.0, 0},
		{`=WORKDAY(DATE(2008,10,1),151)`, 39933.0, 0},
		{`=NETWORKDAYS(DATE(2012,10,1),DATE(2013,3,1))`, 110.0, 0},
		{`=TODAY()>45000`, true, 0},
		{`=NOW()>=TODAY()`, true, 0},

		// --- Logical, lookup, information ---
		{`=OR(FALSE,TRUE)`, true, 0},
		{`=NOT(TRUE)`, false, 0},
		{`=XOR(TRUE,TRUE)`, false, 0},
		{`=XOR(TRUE,FALSE,TRUE,TRUE)`, true, 0},
		{`=HLOOKUP("b",{"a","b";1,2},2,FALSE)`, 2.0, 0},
		{`=CHOOSE(2,"x","y")`, "y", 0},
		{`=ROW(C5)`, 5.0, 0},
		{`=COLUMN(C5)`, 3.0, 0},
		{`=LOOKUP(4.19,{4.14,4.19,5.17},{"red","orange","yellow"})`, "orange", 0}, // docs
		{`=ADDRESS(2,3)`, "$C$2", 0},  // docs
		{`=ADDRESS(2,3,2)`, "C$2", 0}, // docs
		{`=TYPE("a")`, 2.0, 0},
		{`=TYPE(1)`, 1.0, 0},
		{`=ERROR.TYPE(NA())`, 7.0, 0},
		{`=HYPERLINK("https://example.com","Альфа")`, "Альфа", 0},

		// --- Dynamic arrays ---
		{`=ROWS(UNIQUE({1;1;2}))`, 2.0, 0},
		{`=ROWS(VSTACK({1;2},{3}))`, 3.0, 0},
		{`=COLUMNS(HSTACK({1,2},{3}))`, 3.0, 0},
		{`=SUM(TAKE({1;2;3},2))`, 3.0, 0},
		{`=SUM(DROP({1;2;3},1))`, 5.0, 0},
		{`=COLUMNS(TEXTSPLIT("a,b,c",","))`, 3.0, 0},
		{`=INDEX(SORTBY({"a";"b"},{2;1}),1)`, "b", 0},
		{`=SUM(CHOOSEROWS({1;2;3},1,3))`, 4.0, 0},
		{`=SUM(CHOOSECOLS({1,2,3},2))`, 2.0, 0},
		{`=ROWS(TOCOL({1,2;3,4}))`, 4.0, 0},
		{`=COLUMNS(TOROW({1,2;3,4}))`, 4.0, 0},
		{`=ROWS(EXPAND({1},3,1,0))`, 3.0, 0},
		{`=ROWS(RANDARRAY(4))`, 4.0, 0},
	}
	for _, c := range cases {
		t.Run(c.formula, func(t *testing.T) {
			got := evalFormulaOnTestSheet(t, setup, c.formula)
			switch w := c.want.(type) {
			case float64:
				if got.Kind != value.KindNumber || math.Abs(got.Num-w) > c.eps {
					t.Errorf("%s = %+v, want %v", c.formula, got, w)
				}
			case string:
				if got.Kind != value.KindString || got.Str != w {
					t.Errorf("%s = %+v, want %q", c.formula, got, w)
				}
			case bool:
				if got.Kind != value.KindBool || got.Bool != w {
					t.Errorf("%s = %+v, want %v", c.formula, got, w)
				}
			}
		})
	}
}
