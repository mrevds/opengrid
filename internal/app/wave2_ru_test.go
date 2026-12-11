package app

import (
	"math"
	"testing"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
)

func ruAssertStrEq(t *testing.T, a *App, sid, formula, want string) {
	t.Helper()
	got := evalFormula(t, a, sid, formula)
	if got.Kind != value.KindString || got.Str != want {
		t.Fatalf("%s: got %+v, want string %q", formula, got, want)
	}
}

func ruAssertBoolEq(t *testing.T, a *App, sid, formula string, want bool) {
	t.Helper()
	got := evalFormula(t, a, sid, formula)
	if got.Kind != value.KindBool || got.Bool != want {
		t.Fatalf("%s: got %+v, want bool %v", formula, got, want)
	}
}

func ruSetCell(t *testing.T, a *App, sid string, row, col int32, input string) {
	t.Helper()
	if _, err := a.SetCellInput(sid, row, col, input); err != nil {
		t.Fatalf("SetCellInput(%d,%d,%q): %v", row, col, input, err)
	}
}

func ruCellVal(t *testing.T, a *App, sid string, row, col int32) value.Value {
	t.Helper()
	sh, err := a.wb.SheetByID(sid)
	if err != nil {
		t.Fatalf("SheetByID: %v", err)
	}
	return sh.ValueAt(coord.CellRef{Row: row, Col: col})
}

// TestWave2_5_AmountInWords verifies СУММАПРОПИСЬЮ / AMOUNTINWORDS across Russian grammatical
// gender, plural declension, scale words, carry rounding, negative values, optional minor units,
// and all supported currencies.
func TestWave2_5_AmountInWords(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		formula string
		want    string
	}{
		// Basic declensions & teens (11-19).
		{`=СУММАПРОПИСЬЮ(0)`, "Ноль рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(1)`, "Один рубль 00 копеек"},
		{`=СУММАПРОПИСЬЮ(2)`, "Два рубля 00 копеек"},
		{`=СУММАПРОПИСЬЮ(5)`, "Пять рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(11)`, "Одиннадцать рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(12)`, "Двенадцать рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(14)`, "Четырнадцать рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(21)`, "Двадцать один рубль 00 копеек"},
		{`=СУММАПРОПИСЬЮ(22)`, "Двадцать два рубля 00 копеек"},
		{`=СУММАПРОПИСЬЮ(25)`, "Двадцать пять рублей 00 копеек"},

		// Thousands (feminine gender: одна/две тысячи).
		{`=СУММАПРОПИСЬЮ(1000)`, "Одна тысяча рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(2000)`, "Две тысячи рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(5000)`, "Пять тысяч рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(11000)`, "Одиннадцать тысяч рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(21000)`, "Двадцать одна тысяча рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(22000)`, "Двадцать две тысячи рублей 00 копеек"},

		// Millions, billions, trillions (masculine gender).
		{`=СУММАПРОПИСЬЮ(1000000)`, "Один миллион рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(2000000)`, "Два миллиона рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(5000000)`, "Пять миллионов рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(1000000000)`, "Один миллиард рублей 00 копеек"},
		{`=СУММАПРОПИСЬЮ(2000000000000)`, "Два триллиона рублей 00 копеек"},

		// Fractional amounts, kopek declensions & carry rounding.
		{`=СУММАПРОПИСЬЮ(1200.50)`, "Одна тысяча двести рублей 50 копеек"},
		{`=СУММАПРОПИСЬЮ(1200.01)`, "Одна тысяча двести рублей 01 копейка"},
		{`=СУММАПРОПИСЬЮ(1200.02)`, "Одна тысяча двести рублей 02 копейки"},
		{`=СУММАПРОПИСЬЮ(1200.11)`, "Одна тысяча двести рублей 11 копеек"},
		{`=СУММАПРОПИСЬЮ(1200.21)`, "Одна тысяча двести рублей 21 копейка"},
		{`=СУММАПРОПИСЬЮ(1.999)`, "Два рубля 00 копеек"},
		{`=СУММАПРОПИСЬЮ(999.999)`, "Одна тысяча рублей 00 копеек"},

		// Negative amounts (and near-zero negative rounding cleanly to positive zero).
		{`=СУММАПРОПИСЬЮ(-125.40)`, "Минус сто двадцать пять рублей 40 копеек"},
		{`=СУММАПРОПИСЬЮ(-0.50)`, "Минус ноль рублей 50 копеек"},
		{`=СУММАПРОПИСЬЮ(-0.001)`, "Ноль рублей 00 копеек"},

		// Optional 3rd arg (копейки).
		{`=СУММАПРОПИСЬЮ(1200,50; "RUB"; ЛОЖЬ)`, "Одна тысяча двести рублей"},
		{`=СУММАПРОПИСЬЮ(1200.50, "RUB", FALSE)`, "Одна тысяча двести рублей"},
		{`=СУММАПРОПИСЬЮ(0; "RUB"; ЛОЖЬ)`, "Ноль рублей"},
		{`=СУММАПРОПИСЬЮ(1200,50; "RUB"; ИСТИНА)`, "Одна тысяча двести рублей 50 копеек"},

		// All supported currencies (including symbols & case insensitivity).
		{`=СУММАПРОПИСЬЮ(1,01; "RUR")`, "Один рубль 01 копейка"},
		{`=СУММАПРОПИСЬЮ(2,02; "₽")`, "Два рубля 02 копейки"},
		{`=СУММАПРОПИСЬЮ(1,01; "usd")`, "Один доллар США 01 цент"},
		{`=СУММАПРОПИСЬЮ(2,02; "USD")`, "Два доллара США 02 цента"},
		{`=СУММАПРОПИСЬЮ(5,50; "$")`, "Пять долларов США 50 центов"},
		{`=СУММАПРОПИСЬЮ(1,01; "eur")`, "Один евро 01 евроцент"},
		{`=СУММАПРОПИСЬЮ(2,02; "€")`, "Два евро 02 евроцента"},
		{`=СУММАПРОПИСЬЮ(5,05; "EUR")`, "Пять евро 05 евроцентов"},
		{`=СУММАПРОПИСЬЮ(1,01; "KZT")`, "Один тенге 01 тиын"},
		{`=СУММАПРОПИСЬЮ(2,02; "₸")`, "Два тенге 02 тиына"},
		{`=СУММАПРОПИСЬЮ(100,25; "kzt")`, "Сто тенге 25 тиынов"},
		{`=СУММАПРОПИСЬЮ(1,01; "UZS")`, "Один сум 01 тийин"},
		{`=СУММАПРОПИСЬЮ(2,02; "uzs")`, "Два сума 02 тийина"},
		{`=СУММАПРОПИСЬЮ(5,05; "UZS")`, "Пять сумов 05 тийинов"},

		// English alias.
		{`=AMOUNTINWORDS(1234.56, "RUB", TRUE)`, "Одна тысяча двести тридцать четыре рубля 56 копеек"},
	}

	for _, tc := range cases {
		ruAssertStrEq(t, a, sid, tc.formula, tc.want)
	}

	// Error handling.
	assertErrCode(t, a, sid, `=СУММАПРОПИСЬЮ(100; "GBP")`, value.ErrValue)
	assertErrCode(t, a, sid, `=СУММАПРОПИСЬЮ(1e16)`, value.ErrNum)
	assertErrCode(t, a, sid, `=СУММАПРОПИСЬЮ()`, value.ErrValue)
}

// TestWave2_5_NumberInWords verifies ЧИСЛОПРОПИСЬЮ / NUMBERINWORDS with masculine, feminine, and neuter genders.
func TestWave2_5_NumberInWords(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	cases := []struct {
		formula string
		want    string
	}{
		{`=ЧИСЛОПРОПИСЬЮ(0)`, "Ноль"},
		{`=ЧИСЛОПРОПИСЬЮ(1)`, "Один"},
		{`=ЧИСЛОПРОПИСЬЮ(1; "m")`, "Один"},
		{`=ЧИСЛОПРОПИСЬЮ(1; "f")`, "Одна"},
		{`=ЧИСЛОПРОПИСЬЮ(1; "n")`, "Одно"},
		{`=ЧИСЛОПРОПИСЬЮ(2; "m")`, "Два"},
		{`=ЧИСЛОПРОПИСЬЮ(2; "f")`, "Две"},
		{`=ЧИСЛОПРОПИСЬЮ(2; "n")`, "Два"},
		{`=ЧИСЛОПРОПИСЬЮ(21; "ж")`, "Двадцать одна"},
		{`=ЧИСЛОПРОПИСЬЮ(1001; "f")`, "Одна тысяча одна"},
		{`=ЧИСЛОПРОПИСЬЮ(1002; "f")`, "Одна тысяча две"},
		{`=ЧИСЛОПРОПИСЬЮ(-42)`, "Минус сорок два"},
		{`=NUMBERINWORDS(305, "n")`, "Триста пять"},
	}

	for _, tc := range cases {
		ruAssertStrEq(t, a, sid, tc.formula, tc.want)
	}

	assertErrCode(t, a, sid, `=ЧИСЛОПРОПИСЬЮ(10; "x")`, value.ErrValue)
	assertErrCode(t, a, sid, `=ЧИСЛОПРОПИСЬЮ(1e16)`, value.ErrNum)
}

// TestWave2_5_VATFunctions verifies НДС, БЕЗНДС, and ВЫДЕЛИТЬНДС across standard Russian VAT rates.
func TestWave2_5_VATFunctions(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Default 20% VAT.
	assertNumNear(t, a, sid, `=НДС(1000)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=НДС(1000; 20%)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=НДС(1000; 0,20; ЛОЖЬ)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=НДС(1200; 20%; ИСТИНА)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=НДС(1200; ; ИСТИНА)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=VAT(1200, 0.2, TRUE)`, 200, 1e-9)

	// Extract VAT & Net of VAT across Russian VAT rates (20%, 10%, 5%, 7%, 22%, 0%).
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1200)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1200; 20%)`, 200, 1e-9)
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1100; 10%)`, 100, 1e-9)
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1050; 5%)`, 50, 1e-9)
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1070; 7%)`, 70, 1e-9)
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1220; 22%)`, 220, 1e-9)
	assertNumNear(t, a, sid, `=ВЫДЕЛИТЬНДС(1000; 0%)`, 0, 1e-9)
	assertNumNear(t, a, sid, `=EXTRACTVAT(1200, 0.20)`, 200, 1e-9)

	assertNumNear(t, a, sid, `=БЕЗНДС(1200)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=БЕЗНДС(1200; 20%)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=БЕЗНДС(1100; 10%)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=БЕЗНДС(1050; 5%)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=БЕЗНДС(1070; 7%)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=БЕЗНДС(1220; 22%)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=БЕЗНДС(1000; 0%)`, 1000, 1e-9)
	assertNumNear(t, a, sid, `=NETOFVAT(1200, 0.20)`, 1000, 1e-9)

	// Exact identity: БЕЗНДС + ВЫДЕЛИТЬНДС == gross amount.
	assertNumNear(t, a, sid, `=БЕЗНДС(12345,67; 20%) + ВЫДЕЛИТЬНДС(12345,67; 20%)`, 12345.67, 1e-9)

	// Negative VAT rate -> #NUM!.
	assertErrCode(t, a, sid, `=НДС(1000; -0,2)`, value.ErrNum)
	assertErrCode(t, a, sid, `=БЕЗНДС(1000; -0,1)`, value.ErrNum)
	assertErrCode(t, a, sid, `=ВЫДЕЛИТЬНДС(1000; -0,1)`, value.ErrNum)
}

// TestWave2_5_AllocateHamilton verifies РАСПРЕДЕЛИТЬ / ALLOCATE dynamic array spills,
// exact sum preservation without lost kopeks, Hamilton largest-remainder ordering,
// 2D shape preservation, negative amounts, and error handling.
func TestWave2_5_AllocateHamilton(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// 1. Equal weights {1, 1, 1} for 100 with default precision (2): 33.34, 33.33, 33.33 -> sum = 100.00.
	ruSetCell(t, a, sid, 0, 0, "1")
	ruSetCell(t, a, sid, 1, 0, "1")
	ruSetCell(t, a, sid, 2, 0, "1")
	ruSetCell(t, a, sid, 0, 1, `=РАСПРЕДЕЛИТЬ(100; A1:A3)`)
	ruSetCell(t, a, sid, 3, 1, `=SUM(B1:B3)`)

	wantEq := []float64{33.34, 33.33, 33.33}
	for r, w := range wantEq {
		got := ruCellVal(t, a, sid, int32(r), 1)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("B%d: got %+v, want %.2f", r+1, got, w)
		}
	}
	if sumVal := ruCellVal(t, a, sid, 3, 1); sumVal.Kind != value.KindNumber || math.Abs(sumVal.Num-100.0) > 1e-9 {
		t.Fatalf("SUM(B1:B3): got %+v, want 100.00", sumVal)
	}

	// 2. Integer precision (точность = 0) with unequal remainders: 10 across {1, 4, 4}.
	// Exact: 1.111..., 4.444..., 4.444... -> largest remainder is index 1 -> [1, 5, 4].
	ruSetCell(t, a, sid, 0, 2, "1")
	ruSetCell(t, a, sid, 1, 2, "4")
	ruSetCell(t, a, sid, 2, 2, "4")
	ruSetCell(t, a, sid, 0, 3, `=ALLOCATE(10, C1:C3, 0)`)
	wantHam := []float64{1, 5, 4}
	for r, w := range wantHam {
		got := ruCellVal(t, a, sid, int32(r), 3)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("D%d: got %+v, want %.0f", r+1, got, w)
		}
	}

	// 3. Negative amount symmetric allocation: -100 across {1, 1, 1} -> -33.34, -33.33, -33.33.
	ruSetCell(t, a, sid, 0, 4, `=РАСПРЕДЕЛИТЬ(-100; A1:A3; 2)`)
	wantNeg := []float64{-33.34, -33.33, -33.33}
	for r, w := range wantNeg {
		got := ruCellVal(t, a, sid, int32(r), 4)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("E%d: got %+v, want %.2f", r+1, got, w)
		}
	}

	// 4. 2D matrix shape preservation (2x2) with a zero-weight cell.
	// Weights: [[0, 1], [1, 1]] -> 100 splits into [[0, 33.34], [33.33, 33.33]].
	ruSetCell(t, a, sid, 5, 0, "0")
	ruSetCell(t, a, sid, 5, 1, "1")
	ruSetCell(t, a, sid, 6, 0, "1")
	ruSetCell(t, a, sid, 6, 1, "1")
	ruSetCell(t, a, sid, 5, 3, `=РАСПРЕДЕЛИТЬ(100; A6:B7; 2)`)

	want2D := [2][2]float64{{0, 33.34}, {33.33, 33.33}}
	for dr := int32(0); dr < 2; dr++ {
		for dc := int32(0); dc < 2; dc++ {
			got := ruCellVal(t, a, sid, 5+dr, 3+dc)
			if got.Kind != value.KindNumber || math.Abs(got.Num-want2D[dr][dc]) > 1e-9 {
				t.Fatalf("2D cell (%d,%d): got %+v, want %.2f", 5+dr, 3+dc, got, want2D[dr][dc])
			}
		}
	}

	// 5. Negative precision (-1 rounds to tens): 100 across {1, 1, 1} -> 40, 30, 30.
	ruSetCell(t, a, sid, 10, 0, `=РАСПРЕДЕЛИТЬ(100; A1:A3; -1)`)
	wantTens := []float64{40, 30, 30}
	for r, w := range wantTens {
		got := ruCellVal(t, a, sid, int32(10+r), 0)
		if got.Kind != value.KindNumber || math.Abs(got.Num-w) > 1e-9 {
			t.Fatalf("A%d: got %+v, want %.0f", 11+r, got, w)
		}
	}

	// 6. Error cases: zero total weight and negative weight -> #NUM!.
	ruSetCell(t, a, sid, 15, 0, "0")
	ruSetCell(t, a, sid, 16, 0, "0")
	ruSetCell(t, a, sid, 15, 1, `=РАСПРЕДЕЛИТЬ(100; A16:A17)`)
	if got := ruCellVal(t, a, sid, 15, 1); got.Kind != value.KindError || got.Err != value.ErrNum {
		t.Fatalf("zero total weight: got %+v, want #NUM!", got)
	}

	ruSetCell(t, a, sid, 15, 2, "-1")
	ruSetCell(t, a, sid, 16, 2, "5")
	ruSetCell(t, a, sid, 15, 3, `=РАСПРЕДЕЛИТЬ(100; C16:C17)`)
	if got := ruCellVal(t, a, sid, 15, 3); got.Kind != value.KindError || got.Err != value.ErrNum {
		t.Fatalf("negative weight: got %+v, want #NUM!", got)
	}
}

// TestWave2_5_RequisitionValidators verifies INN, KPP, OGRN/OGRNIP, SNILS, BIK, and bank account
// checksum validators using strictly synthetic mathematically constructed test numbers.
func TestWave2_5_RequisitionValidators(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// --- INN (synthetic 10-digit and 12-digit numbers) ---
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("0000000000")`, true)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("0000000001")`, false)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("1234567894")`, true)
	ruAssertBoolEq(t, a, sid, `=ПРОВЕРИТЬИНН(1234567894)`, true)
	ruAssertBoolEq(t, a, sid, `=CHECKINN("0123456788")`, true)     // preserves leading zero
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("0010000000")`, true) // sum%11 == 10 -> 0
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("1234567895")`, false)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("000000000000")`, true)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("123456789047")`, true)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА(123456789047)`, true)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("123456789048")`, false) // bad 12th digit
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("123456789057")`, false) // bad 11th digit
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("12345")`, false)
	ruAssertBoolEq(t, a, sid, `=ИНН.ПРОВЕРКА("123456789A")`, false)

	// --- KPP (synthetic 9-char codes) ---
	ruAssertBoolEq(t, a, sid, `=КПП.ПРОВЕРКА("010001001")`, true)
	ruAssertBoolEq(t, a, sid, `=ПРОВЕРИТЬКПП("9999AZ999")`, true)
	ruAssertBoolEq(t, a, sid, `=CHECKKPP(123401001)`, true)
	ruAssertBoolEq(t, a, sid, `=КПП.ПРОВЕРКА("000101001")`, false) // region 00 invalid
	ruAssertBoolEq(t, a, sid, `=КПП.ПРОВЕРКА("7701ab001")`, false) // lowercase invalid
	ruAssertBoolEq(t, a, sid, `=КПП.ПРОВЕРКА("77010100")`, false)  // 8 chars

	// --- OGRN (13-digit) & OGRNIP (15-digit) synthetic numbers ---
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА("1000000000000")`, true) // 10^11 % 11 == 10 -> 0
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА("1234567890127")`, true)
	ruAssertBoolEq(t, a, sid, `=ПРОВЕРИТЬОГРН(1234567890127)`, true)
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА("1234567890128")`, false)
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА("300000000000004")`, true)
	ruAssertBoolEq(t, a, sid, `=CHECKOGRN("300000000000082")`, true) // rem 12 % 10 == 2
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА(300000000000082)`, true)
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА("300000000000083")`, false)
	ruAssertBoolEq(t, a, sid, `=ОГРН.ПРОВЕРКА("123456789012")`, false)

	// --- SNILS (synthetic 11-digit numbers covering all PFR branches) ---
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("001-001-998 00")`, true)  // <= 001001998 always valid
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("001-001-999 65")`, true)  // sum = 65 < 100
	ruAssertBoolEq(t, a, sid, `=ПРОВЕРИТЬСНИЛС("00100199965")`, true)     // no separators
	ruAssertBoolEq(t, a, sid, `=CHECKSNILS("001 001 999 65")`, true)      // spaces only
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("001-001-999 64")`, false) // wrong checksum
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("322-222-320 00")`, true)  // sum == 100 -> 00
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("322-222-320 01")`, false)
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("322-222-321 00")`, true) // sum == 101 -> 00
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("644-444-544 00")`, true) // sum == 201 -> rem 100 -> 00
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("644-444-546 01")`, true) // sum == 203 -> rem 1 -> 01
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("644-444-546 02")`, false)
	ruAssertBoolEq(t, a, sid, `=СНИЛС.ПРОВЕРКА("123-456-789 AB")`, false)

	// --- BIK (synthetic CBR BICs) ---
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("040000000")`, true)
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("041234001")`, true)
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("041234002")`, true)
	ruAssertBoolEq(t, a, sid, `=ПРОВЕРИТЬБИК("041234050")`, true)
	ruAssertBoolEq(t, a, sid, `=CHECKBIK("049999999")`, true)
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("041234003")`, false) // 003..049 reserved
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("041234049")`, false)
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("051234050")`, false) // must start with 04
	ruAssertBoolEq(t, a, sid, `=БИК.ПРОВЕРКА("04123405")`, false)

	// --- Bank account + BIK (synthetic settlement, correspondent 30101, and RKC 001 accounts) ---
	ruAssertBoolEq(t, a, sid, `=СЧЁТ.ПРОВЕРКА("40702810100000000000"; "041234050")`, true)
	ruAssertBoolEq(t, a, sid, `=СЧЕТ.ПРОВЕРКА("40702810100000000000"; "041234050")`, true)
	ruAssertBoolEq(t, a, sid, `=ПРОВЕРИТЬСЧЁТ("40702810100000000000"; "041234050")`, true)
	ruAssertBoolEq(t, a, sid, `=CHECKACCOUNT("40702810200000000000", "041234050")`, false)
	ruAssertBoolEq(t, a, sid, `=СЧЁТ.ПРОВЕРКА("30101810300000000000"; "041234050")`, true)  // correspondent account
	ruAssertBoolEq(t, a, sid, `=СЧЁТ.ПРОВЕРКА("30101810400000000000"; "041234050")`, false) // bad correspondent key
	ruAssertBoolEq(t, a, sid, `=СЧЁТ.ПРОВЕРКА("40101810800000000000"; "041256001")`, true)  // BIC ending 001
	ruAssertBoolEq(t, a, sid, `=СЧЁТ.ПРОВЕРКА("40702810100000000000"; "041234049")`, false) // invalid BIC
	ruAssertBoolEq(t, a, sid, `=СЧЁТ.ПРОВЕРКА("4070281010000000000"; "041234050")`, false)  // 19 digits
}

// TestWave2_5_RussianAccountingWorkflow exercises a realistic synthetic Russian accounting
// invoice sheet combining requisition checks, VAT split, Hamilton overhead allocation, and
// total amount in words.
func TestWave2_5_RussianAccountingWorkflow(t *testing.T) {
	a := New(testEnv{dir: t.TempDir()}, nil, "")
	sid := a.GetWorkbookMeta().ActiveSheetID

	// Synthetic counterparty requisites stored as text cells.
	ruSetCell(t, a, sid, 0, 0, "'1234567894")           // A1: synthetic INN
	ruSetCell(t, a, sid, 0, 1, "'010001001")            // B1: synthetic KPP
	ruSetCell(t, a, sid, 0, 2, "'041234050")            // C1: synthetic BIK
	ruSetCell(t, a, sid, 0, 3, "'40702810100000000000") // D1: synthetic settlement account

	// Validation summary cell: all requisites must pass.
	ruSetCell(t, a, sid, 0, 4, `=И(ИНН.ПРОВЕРКА(A1); КПП.ПРОВЕРКА(B1); БИК.ПРОВЕРКА(C1); СЧЁТ.ПРОВЕРКА(D1; C1))`)
	if v := ruCellVal(t, a, sid, 0, 4); v.Kind != value.KindBool || !v.Bool {
		t.Fatalf("E1 requisites check: got %+v, want TRUE", v)
	}

	// Invoice gross total = 12000 RUB (incl. 20% VAT), split across 3 cost centers with weights 1, 1, 1.
	ruSetCell(t, a, sid, 2, 0, "12000")
	ruSetCell(t, a, sid, 2, 1, `=БЕЗНДС(A3; 20%)`)
	ruSetCell(t, a, sid, 2, 2, `=ВЫДЕЛИТЬНДС(A3; 20%)`)
	ruSetCell(t, a, sid, 2, 3, `=СУММАПРОПИСЬЮ(A3; "RUB"; ИСТИНА)`)

	if v := ruCellVal(t, a, sid, 2, 1); v.Kind != value.KindNumber || math.Abs(v.Num-10000) > 1e-9 {
		t.Fatalf("B3 net of VAT: got %+v, want 10000", v)
	}
	if v := ruCellVal(t, a, sid, 2, 2); v.Kind != value.KindNumber || math.Abs(v.Num-2000) > 1e-9 {
		t.Fatalf("C3 VAT: got %+v, want 2000", v)
	}
	if v := ruCellVal(t, a, sid, 2, 3); v.Kind != value.KindString || v.Str != "Двенадцать тысяч рублей 00 копеек" {
		t.Fatalf("D3 amount in words: got %+v", v)
	}

	// Allocate net amount (10000) across 3 equal departments without losing a single kopek.
	ruSetCell(t, a, sid, 4, 0, "1")
	ruSetCell(t, a, sid, 5, 0, "1")
	ruSetCell(t, a, sid, 6, 0, "1")
	ruSetCell(t, a, sid, 4, 1, `=РАСПРЕДЕЛИТЬ(B3; A5:A7; 2)`)
	ruSetCell(t, a, sid, 7, 1, `=СУММ(B5:B7)`)

	if v := ruCellVal(t, a, sid, 7, 1); v.Kind != value.KindNumber || math.Abs(v.Num-10000) > 1e-9 {
		t.Fatalf("B8 allocated total: got %+v, want 10000", v)
	}
}
