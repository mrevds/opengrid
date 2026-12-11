package funcs

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"opengrid/internal/core/value"
)

// registerExcelGaps2RU registers Wave 2.5 Russian business and accounting functions
// along with their canonical Russian names and English/variant aliases.
func registerExcelGaps2RU(r *Registry) {
	// Amount & number in Russian words.
	r.Register("СУММАПРОПИСЬЮ", fnAmountInWords)
	r.Register("AMOUNTINWORDS", fnAmountInWords)
	r.Register("ЧИСЛОПРОПИСЬЮ", fnNumberInWords)
	r.Register("NUMBERINWORDS", fnNumberInWords)

	// Russian VAT helpers.
	r.Register("НДС", fnVAT)
	r.Register("VAT", fnVAT)
	r.Register("БЕЗНДС", fnNetOfVAT)
	r.Register("NETOFVAT", fnNetOfVAT)
	r.Register("EXCLVAT", fnNetOfVAT)
	r.Register("ВЫДЕЛИТЬНДС", fnExtractVAT)
	r.Register("EXTRACTVAT", fnExtractVAT)

	// Proportional allocation (largest-remainder / Hamilton method).
	r.RegisterArray("РАСПРЕДЕЛИТЬ", fnAllocate)
	r.RegisterArray("ALLOCATE", fnAllocate)

	// Russian business requisition checksum validators.
	r.Register("ИНН.ПРОВЕРКА", fnCheckINN)
	r.Register("ПРОВЕРИТЬИНН", fnCheckINN)
	r.Register("CHECKINN", fnCheckINN)

	r.Register("КПП.ПРОВЕРКА", fnCheckKPP)
	r.Register("ПРОВЕРИТЬКПП", fnCheckKPP)
	r.Register("CHECKKPP", fnCheckKPP)

	r.Register("ОГРН.ПРОВЕРКА", fnCheckOGRN)
	r.Register("ПРОВЕРИТЬОГРН", fnCheckOGRN)
	r.Register("CHECKOGRN", fnCheckOGRN)

	r.Register("СНИЛС.ПРОВЕРКА", fnCheckSNILS)
	r.Register("ПРОВЕРИТЬСНИЛС", fnCheckSNILS)
	r.Register("CHECKSNILS", fnCheckSNILS)

	r.Register("БИК.ПРОВЕРКА", fnCheckBIK)
	r.Register("ПРОВЕРИТЬБИК", fnCheckBIK)
	r.Register("CHECKBIK", fnCheckBIK)
	r.Register("CHECKBIC", fnCheckBIK)

	r.Register("СЧЁТ.ПРОВЕРКА", fnCheckAccount)
	r.Register("СЧЕТ.ПРОВЕРКА", fnCheckAccount)
	r.Register("ПРОВЕРИТЬСЧЁТ", fnCheckAccount)
	r.Register("ПРОВЕРИТЬСЧЕТ", fnCheckAccount)
	r.Register("CHECKACCOUNT", fnCheckAccount)
}

// --- Russian grammar & spelling helpers ---

type ruGender uint8

const (
	ruGenderMasc ruGender = iota
	ruGenderFem
	ruGenderNeut
)

type ruCurrencySpec struct {
	majorGender ruGender
	majorForms  [3]string // 1, 2-4, 5+
	minorForms  [3]string // 1, 2-4, 5+
}

var ruCurrencies = map[string]ruCurrencySpec{
	"RUB": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"рубль", "рубля", "рублей"},
		minorForms:  [3]string{"копейка", "копейки", "копеек"},
	},
	"RUR": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"рубль", "рубля", "рублей"},
		minorForms:  [3]string{"копейка", "копейки", "копеек"},
	},
	"₽": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"рубль", "рубля", "рублей"},
		minorForms:  [3]string{"копейка", "копейки", "копеек"},
	},
	"USD": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"доллар США", "доллара США", "долларов США"},
		minorForms:  [3]string{"цент", "цента", "центов"},
	},
	"$": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"доллар США", "доллара США", "долларов США"},
		minorForms:  [3]string{"цент", "цента", "центов"},
	},
	"EUR": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"евро", "евро", "евро"},
		minorForms:  [3]string{"евроцент", "евроцента", "евроцентов"},
	},
	"€": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"евро", "евро", "евро"},
		minorForms:  [3]string{"евроцент", "евроцента", "евроцентов"},
	},
	"KZT": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"тенге", "тенге", "тенге"},
		minorForms:  [3]string{"тиын", "тиына", "тиынов"},
	},
	"₸": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"тенге", "тенге", "тенге"},
		minorForms:  [3]string{"тиын", "тиына", "тиынов"},
	},
	"UZS": {
		majorGender: ruGenderMasc,
		majorForms:  [3]string{"сум", "сума", "сумов"},
		minorForms:  [3]string{"тийин", "тийина", "тийинов"},
	},
}

var (
	ruHundreds = [10]string{
		"", "сто", "двести", "триста", "четыреста",
		"пятьсот", "шестьсот", "семьсот", "восемьсот", "девятьсот",
	}
	ruTens = [10]string{
		"", "", "двадцать", "тридцать", "сорок",
		"пятьдесят", "шестьдесят", "семьдесят", "восемьдесят", "девяносто",
	}
	ruTeens = [10]string{
		"десять", "одиннадцать", "двенадцать", "тринадцать", "четырнадцать",
		"пятнадцать", "шестнадцать", "семнадцать", "восемнадцать", "девятнадцать",
	}
	ruUnitsMasc = [10]string{
		"", "один", "два", "три", "четыре",
		"пять", "шесть", "семь", "восемь", "девять",
	}
	ruUnitsFem = [10]string{
		"", "одна", "две", "три", "четыре",
		"пять", "шесть", "семь", "восемь", "девять",
	}
	ruUnitsNeut = [10]string{
		"", "одно", "два", "три", "четыре",
		"пять", "шесть", "семь", "восемь", "девять",
	}
)

type ruScaleGroup struct {
	divisor int64
	gender  ruGender
	forms   [3]string
}

var ruScales = []ruScaleGroup{
	{divisor: 1_000_000_000_000, gender: ruGenderMasc, forms: [3]string{"триллион", "триллиона", "триллионов"}},
	{divisor: 1_000_000_000, gender: ruGenderMasc, forms: [3]string{"миллиард", "миллиарда", "миллиардов"}},
	{divisor: 1_000_000, gender: ruGenderMasc, forms: [3]string{"миллион", "миллиона", "миллионов"}},
	{divisor: 1_000, gender: ruGenderFem, forms: [3]string{"тысяча", "тысячи", "тысяч"}},
}

// ruPlural selects the grammatically correct Russian declension form for n.
func ruPlural(n int64, forms [3]string) string {
	if n < 0 {
		n = -n
	}
	mod100 := n % 100
	if mod100 >= 11 && mod100 <= 19 {
		return forms[2]
	}
	switch n % 10 {
	case 1:
		return forms[0]
	case 2, 3, 4:
		return forms[1]
	default:
		return forms[2]
	}
}

// spellTriadRU converts an integer in [1, 999] into Russian words for the given gender.
func spellTriadRU(n int64, gender ruGender) []string {
	var parts []string
	if h := n / 100; h > 0 {
		parts = append(parts, ruHundreds[h])
	}
	rem := n % 100
	if rem >= 10 && rem <= 19 {
		parts = append(parts, ruTeens[rem-10])
		return parts
	}
	if t := rem / 10; t >= 2 {
		parts = append(parts, ruTens[t])
	}
	if u := rem % 10; u > 0 {
		switch gender {
		case ruGenderFem:
			parts = append(parts, ruUnitsFem[u])
		case ruGenderNeut:
			parts = append(parts, ruUnitsNeut[u])
		default:
			parts = append(parts, ruUnitsMasc[u])
		}
	}
	return parts
}

// spellIntRU converts a non-negative integer (< 1e15) into lowercase Russian words.
func spellIntRU(n int64, unitGender ruGender) string {
	if n == 0 {
		return "ноль"
	}
	var parts []string
	rem := n
	for _, sc := range ruScales {
		triad := rem / sc.divisor
		rem %= sc.divisor
		if triad == 0 {
			continue
		}
		parts = append(parts, spellTriadRU(triad, sc.gender)...)
		parts = append(parts, ruPlural(triad, sc.forms))
	}
	if rem > 0 {
		parts = append(parts, spellTriadRU(rem, unitGender)...)
	}
	return strings.Join(parts, " ")
}

// capitalizeFirstRune uppercases the first UTF-8 rune in s.
func capitalizeFirstRune(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// ruToBool extends ToBool to also accept Russian boolean text literals ("ИСТИНА" / "ЛОЖЬ").
func ruToBool(v value.Value) (bool, value.ErrorCode) {
	if v.Kind == value.KindString {
		switch strings.ToUpper(strings.TrimSpace(v.Str)) {
		case "ИСТИНА":
			return true, value.ErrNone
		case "ЛОЖЬ":
			return false, value.ErrNone
		}
	}
	return ToBool(v)
}

// --- 1. СУММАПРОПИСЬЮ / AMOUNTINWORDS ---

// fnAmountInWords implements СУММАПРОПИСЬЮ(число; [валюта]; [копейки]).
func fnAmountInWords(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	num, errCode := ToNumber(args[0].AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if math.IsNaN(num) || math.IsInf(num, 0) {
		return value.Error(value.ErrNum)
	}

	currCode := "RUB"
	if len(args) >= 2 && !args[1].Omitted {
		sv := args[1].AsScalar()
		if sv.IsError() {
			return sv
		}
		if !sv.IsEmpty() {
			s, ec := ToString(sv)
			if ec != value.ErrNone {
				return value.Error(ec)
			}
			trimmed := strings.ToUpper(strings.TrimSpace(s))
			if trimmed != "" {
				currCode = trimmed
			}
		}
	}
	spec, ok := ruCurrencies[currCode]
	if !ok {
		return value.Error(value.ErrValue)
	}

	showMinor := true
	if len(args) >= 3 && !args[2].Omitted {
		bv := args[2].AsScalar()
		if bv.IsError() {
			return bv
		}
		if !bv.IsEmpty() {
			b, ec := ruToBool(bv)
			if ec != value.ErrNone {
				return value.Error(ec)
			}
			showMinor = b
		}
	}

	absVal := math.Abs(num)
	if absVal >= 1e15 {
		return value.Error(value.ErrNum)
	}

	// Safely round to 2 decimal places while preserving carry (e.g. 1.999 -> 2.00)
	// and full integer precision up to 999 trillion.
	wholeFloat := math.Floor(absVal)
	frac := int64(math.Round((absVal - wholeFloat) * 100))
	whole := int64(wholeFloat)
	if frac >= 100 {
		whole += frac / 100
		frac %= 100
	}
	if whole >= 1_000_000_000_000_000 {
		return value.Error(value.ErrNum)
	}

	negative := num < 0 && (whole > 0 || (showMinor && frac > 0))
	words := spellIntRU(whole, spec.majorGender)
	majorUnit := ruPlural(whole, spec.majorForms)

	var b strings.Builder
	if negative {
		b.WriteString("минус ")
	}
	b.WriteString(words)
	b.WriteByte(' ')
	b.WriteString(majorUnit)
	if showMinor {
		fmt.Fprintf(&b, " %02d %s", frac, ruPlural(frac, spec.minorForms))
	}
	return value.String(capitalizeFirstRune(b.String()))
}

// --- 2. ЧИСЛОПРОПИСЬЮ / NUMBERINWORDS ---

// fnNumberInWords implements ЧИСЛОПРОПИСЬЮ(число; [род]).
func fnNumberInWords(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	num, errCode := ToNumber(args[0].AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if math.IsNaN(num) || math.IsInf(num, 0) {
		return value.Error(value.ErrNum)
	}

	gender := ruGenderMasc
	if len(args) >= 2 && !args[1].Omitted {
		gv := args[1].AsScalar()
		if gv.IsError() {
			return gv
		}
		if !gv.IsEmpty() {
			s, ec := ToString(gv)
			if ec != value.ErrNone {
				return value.Error(ec)
			}
			switch strings.ToLower(strings.TrimSpace(s)) {
			case "", "m", "м", "male", "masc", "masculine", "муж", "мужской":
				gender = ruGenderMasc
			case "f", "ж", "female", "fem", "feminine", "жен", "женский":
				gender = ruGenderFem
			case "n", "с", "ср", "neut", "neuter", "сред", "средний":
				gender = ruGenderNeut
			default:
				return value.Error(value.ErrValue)
			}
		}
	}

	trunc := math.Trunc(num)
	if math.Abs(trunc) >= 1e15 {
		return value.Error(value.ErrNum)
	}
	intVal := int64(trunc)
	if intVal == 0 {
		return value.String("Ноль")
	}
	if intVal < 0 {
		return value.String(capitalizeFirstRune("минус " + spellIntRU(-intVal, gender)))
	}
	return value.String(capitalizeFirstRune(spellIntRU(intVal, gender)))
}

// --- 3. Russian VAT functions: НДС, БЕЗНДС, ВЫДЕЛИТЬНДС ---

const defaultRussianVATRate = 0.20

func parseOptionalVATRate(args []Arg, idx int) (float64, value.ErrorCode) {
	if len(args) <= idx || args[idx].Omitted {
		return defaultRussianVATRate, value.ErrNone
	}
	sv := args[idx].AsScalar()
	if sv.IsError() {
		return 0, sv.Err
	}
	if sv.IsEmpty() {
		return defaultRussianVATRate, value.ErrNone
	}
	rate, ec := ToNumber(sv)
	if ec != value.ErrNone {
		return 0, ec
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
		return 0, value.ErrNum
	}
	return rate, value.ErrNone
}

// fnVAT implements НДС(сумма; [ставка]; [включён]).
// When включён is FALSE (default), computes VAT on top: сумма * ставка.
// When включён is TRUE, extracts VAT from a VAT-inclusive amount: сумма * ставка / (1 + ставка).
func fnVAT(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 3 {
		return value.Error(value.ErrValue)
	}
	amount, ec := ToNumber(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	rate, ec := parseOptionalVATRate(args, 1)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	included := false
	if len(args) >= 3 && !args[2].Omitted {
		bv := args[2].AsScalar()
		if bv.IsError() {
			return bv
		}
		if !bv.IsEmpty() {
			b, bErr := ruToBool(bv)
			if bErr != value.ErrNone {
				return value.Error(bErr)
			}
			included = b
		}
	}
	if included {
		return value.Number(amount * rate / (1 + rate))
	}
	return value.Number(amount * rate)
}

// fnExtractVAT implements ВЫДЕЛИТЬНДС(сумма; [ставка]) = сумма * ставка / (1 + ставка).
func fnExtractVAT(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	amount, ec := ToNumber(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	rate, ec := parseOptionalVATRate(args, 1)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return value.Number(amount * rate / (1 + rate))
}

// fnNetOfVAT implements БЕЗНДС(сумма; [ставка]) = сумма / (1 + ставка).
func fnNetOfVAT(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	amount, ec := ToNumber(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	rate, ec := parseOptionalVATRate(args, 1)
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	return value.Number(amount / (1 + rate))
}

// --- 4. РАСПРЕДЕЛИТЬ / ALLOCATE (Largest-Remainder / Hamilton method) ---

// fnAllocate implements РАСПРЕДЕЛИТЬ(сумма; веса; [точность]).
// Allocates сумму proportionally to веса so the rounded cells sum to round(сумма, точность) exactly.
func fnAllocate(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 3 {
		return Matrix{}, value.ErrValue
	}
	amount, ec := ToNumber(args[0].AsScalar())
	if ec != value.ErrNone {
		return Matrix{}, ec
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return Matrix{}, value.ErrNum
	}

	wm := argToMatrix(args[1])
	n := len(wm.Data)
	if wm.Rows <= 0 || wm.Cols <= 0 || n == 0 {
		return Matrix{}, value.ErrValue
	}

	weights := make([]float64, n)
	totalWeight := 0.0
	for i, v := range wm.Data {
		if v.IsError() {
			return Matrix{}, v.Err
		}
		w, wErr := ToNumber(v)
		if wErr != value.ErrNone {
			return Matrix{}, wErr
		}
		if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
			return Matrix{}, value.ErrNum
		}
		weights[i] = w
		totalWeight += w
	}
	if totalWeight <= 0 || math.IsNaN(totalWeight) || math.IsInf(totalWeight, 0) {
		return Matrix{}, value.ErrNum
	}

	prec := 2
	if len(args) >= 3 && !args[2].Omitted {
		pv := args[2].AsScalar()
		if pv.IsError() {
			return Matrix{}, pv.Err
		}
		if !pv.IsEmpty() {
			p, pErr := ToNumber(pv)
			if pErr != value.ErrNone {
				return Matrix{}, pErr
			}
			if math.IsNaN(p) || math.IsInf(p, 0) {
				return Matrix{}, value.ErrNum
			}
			prec = int(math.Trunc(p))
		}
	}
	if prec < -12 || prec > 12 {
		return Matrix{}, value.ErrNum
	}

	scale := math.Pow10(prec)
	absAmount := math.Abs(amount)
	scaledTotal := absAmount * scale
	if math.IsNaN(scaledTotal) || math.IsInf(scaledTotal, 0) || scaledTotal >= 1e15 {
		return Matrix{}, value.ErrNum
	}
	totalUnits := int64(math.Round(scaledTotal))

	out := make([]value.Value, n)
	if totalUnits == 0 {
		for i := range out {
			out[i] = value.Number(0)
		}
		return Matrix{Rows: wm.Rows, Cols: wm.Cols, Data: out}, value.ErrNone
	}

	sign := 1.0
	if amount < 0 {
		sign = -1.0
	}

	floorUnits := make([]int64, n)
	rems := make([]float64, n)
	positiveIdx := make([]int, 0, n)
	var sumFloors int64
	for i, w := range weights {
		if w == 0 {
			continue
		}
		exact := float64(totalUnits) * (w / totalWeight)
		fl := math.Floor(exact)
		u := int64(fl)
		floorUnits[i] = u
		rems[i] = exact - fl
		sumFloors += u
		positiveIdx = append(positiveIdx, i)
	}

	// Distribute any remaining minor units to the entries with the largest remainders.
	if sumFloors < totalUnits {
		deficit := totalUnits - sumFloors
		sort.Slice(positiveIdx, func(a, b int) bool {
			ia, ib := positiveIdx[a], positiveIdx[b]
			if rems[ia] != rems[ib] {
				return rems[ia] > rems[ib]
			}
			return ia < ib
		})
		for k := int64(0); k < deficit; k++ {
			floorUnits[positiveIdx[int(k)%len(positiveIdx)]]++
		}
	} else if sumFloors > totalUnits {
		// Guard against rare floating-point overshoot across an integer boundary.
		excess := sumFloors - totalUnits
		nonZero := make([]int, 0, len(positiveIdx))
		for _, idx := range positiveIdx {
			if floorUnits[idx] > 0 {
				nonZero = append(nonZero, idx)
			}
		}
		sort.Slice(nonZero, func(a, b int) bool {
			ia, ib := nonZero[a], nonZero[b]
			if rems[ia] != rems[ib] {
				return rems[ia] < rems[ib]
			}
			return ia > ib
		})
		for k := int64(0); k < excess && len(nonZero) > 0; k++ {
			idx := nonZero[int(k)%len(nonZero)]
			if floorUnits[idx] > 0 {
				floorUnits[idx]--
			}
		}
	}

	invStep := math.Pow10(-prec)
	for i, u := range floorUnits {
		if u == 0 {
			out[i] = value.Number(0)
			continue
		}
		if prec >= 0 {
			out[i] = value.Number(sign * float64(u) / scale)
		} else {
			out[i] = value.Number(sign * float64(u) * invStep)
		}
	}
	return Matrix{Rows: wm.Rows, Cols: wm.Cols, Data: out}, value.ErrNone
}

// --- 5. Russian requisition checksum validators ---

// reqToString normalizes a string or non-negative integer cell value for requisition validation.
// Returns ok=false for empty, boolean, negative, or non-integer numeric inputs.
func reqToString(v value.Value) (string, bool, value.ErrorCode) {
	switch v.Kind {
	case value.KindError:
		return "", false, v.Err
	case value.KindString:
		return strings.TrimSpace(v.Str), true, value.ErrNone
	case value.KindNumber:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) || v.Num < 0 || math.Trunc(v.Num) != v.Num {
			return "", false, value.ErrNone
		}
		return strconv.FormatFloat(v.Num, 'f', 0, 64), true, value.ErrNone
	default:
		return "", false, value.ErrNone
	}
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// fnCheckINN implements ИНН.ПРОВЕРКА(инн) / ПРОВЕРИТЬИНН(инн).
func fnCheckINN(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, ok, ec := reqToString(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if !ok || !isAllDigits(s) {
		return value.Bool(false)
	}
	switch len(s) {
	case 10:
		w := [9]int{2, 4, 10, 3, 5, 9, 4, 6, 8}
		sum := 0
		for i := 0; i < 9; i++ {
			sum += int(s[i]-'0') * w[i]
		}
		return value.Bool((sum%11)%10 == int(s[9]-'0'))
	case 12:
		w11 := [10]int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
		sum11 := 0
		for i := 0; i < 10; i++ {
			sum11 += int(s[i]-'0') * w11[i]
		}
		if (sum11%11)%10 != int(s[10]-'0') {
			return value.Bool(false)
		}
		w12 := [11]int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}
		sum12 := 0
		for i := 0; i < 11; i++ {
			sum12 += int(s[i]-'0') * w12[i]
		}
		return value.Bool((sum12%11)%10 == int(s[11]-'0'))
	default:
		return value.Bool(false)
	}
}

// fnCheckKPP implements КПП.ПРОВЕРКА(кпп) / ПРОВЕРИТЬКПП(кпп).
// Validates exact 9-char FNS format: region (01..99), tax office (00..99), reason ([0-9A-Z]{2}), seq (000..999).
func fnCheckKPP(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, ok, ec := reqToString(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if !ok || len(s) != 9 {
		return value.Bool(false)
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return value.Bool(false)
		}
	}
	if s[0] == '0' && s[1] == '0' {
		return value.Bool(false)
	}
	for i := 4; i < 6; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') {
			return value.Bool(false)
		}
	}
	for i := 6; i < 9; i++ {
		if s[i] < '0' || s[i] > '9' {
			return value.Bool(false)
		}
	}
	return value.Bool(true)
}

// fnCheckOGRN implements ОГРН.ПРОВЕРКА(огрн) / ПРОВЕРИТЬОГРН(огрн) for 13-digit OGRN and 15-digit OGRNIP.
func fnCheckOGRN(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, ok, ec := reqToString(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if !ok || !isAllDigits(s) {
		return value.Bool(false)
	}
	switch len(s) {
	case 13:
		prefix, err := strconv.ParseUint(s[:12], 10, 64)
		if err != nil {
			return value.Bool(false)
		}
		return value.Bool((prefix%11)%10 == uint64(s[12]-'0'))
	case 15:
		prefix, err := strconv.ParseUint(s[:14], 10, 64)
		if err != nil {
			return value.Bool(false)
		}
		return value.Bool((prefix%13)%10 == uint64(s[14]-'0'))
	default:
		return value.Bool(false)
	}
}

// fnCheckSNILS implements СНИЛС.ПРОВЕРКА(снилс) / ПРОВЕРИТЬСНИЛС(снилс).
func fnCheckSNILS(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, ok, ec := reqToString(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if !ok {
		return value.Bool(false)
	}

	var clean strings.Builder
	clean.Grow(11)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '-' {
			continue
		}
		if c < '0' || c > '9' {
			return value.Bool(false)
		}
		clean.WriteByte(c)
	}
	digits := clean.String()
	if len(digits) != 11 {
		return value.Bool(false)
	}

	base, err := strconv.Atoi(digits[:9])
	if err != nil {
		return value.Bool(false)
	}
	if base <= 1001998 {
		return value.Bool(true)
	}

	sum := 0
	for i := 0; i < 9; i++ {
		sum += int(digits[i]-'0') * (9 - i)
	}
	var expected int
	switch {
	case sum < 100:
		expected = sum
	case sum == 100 || sum == 101:
		expected = 0
	default:
		rem := sum % 101
		if rem == 100 {
			expected = 0
		} else {
			expected = rem
		}
	}
	actual := int(digits[9]-'0')*10 + int(digits[10]-'0')
	return value.Bool(actual == expected)
}

func isValidRussianBIK(s string) bool {
	if len(s) != 9 || !isAllDigits(s) {
		return false
	}
	if s[0] != '0' || s[1] != '4' {
		return false
	}
	last3 := int(s[6]-'0')*100 + int(s[7]-'0')*10 + int(s[8]-'0')
	return (last3 >= 0 && last3 <= 2) || (last3 >= 50 && last3 <= 999)
}

// fnCheckBIK implements БИК.ПРОВЕРКА(бик) / ПРОВЕРИТЬБИК(бик).
func fnCheckBIK(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	s, ok, ec := reqToString(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if !ok {
		return value.Bool(false)
	}
	return value.Bool(isValidRussianBIK(s))
}

// fnCheckAccount implements СЧЁТ.ПРОВЕРКА(счёт; БИК) / СЧЕТ.ПРОВЕРКА / ПРОВЕРИТЬСЧЁТ.
func fnCheckAccount(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	acc, accOK, ec := reqToString(args[0].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	bic, bicOK, ec := reqToString(args[1].AsScalar())
	if ec != value.ErrNone {
		return value.Error(ec)
	}
	if !accOK || !bicOK || len(acc) != 20 || !isAllDigits(acc) || !isValidRussianBIK(bic) {
		return value.Bool(false)
	}

	var prefix string
	bicTail := bic[6:9]
	if strings.HasPrefix(acc, "30101") || bicTail == "000" || bicTail == "001" || bicTail == "002" {
		prefix = "0" + bic[4:6]
	} else {
		prefix = bicTail
	}

	combined := prefix + acc
	weights := [3]int{7, 1, 3}
	sum := 0
	for i := 0; i < len(combined); i++ {
		sum += (int(combined[i]-'0') * weights[i%3]) % 10
	}
	return value.Bool(sum%10 == 0)
}
