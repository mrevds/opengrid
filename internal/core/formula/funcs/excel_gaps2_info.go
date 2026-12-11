package funcs

import (
	"math"
	"strings"

	"opengrid/internal/core/value"
)

// registerExcelGaps2Info registers Wave 2.4 extra math/engineering/text functions.
func registerExcelGaps2Info(r *Registry) {
	r.Register("ERF", fnErf)
	r.Register("ERF.PRECISE", fnErfPrecise)
	r.Register("ERFC", fnErfc)
	r.Register("ERFC.PRECISE", fnErfc)
	r.Register("ACOT", fnAcot)
	r.Register("ACOTH", fnAcoth)
	r.Register("SERIESSUM", fnSeriesSum)
	r.Register("BAHTTEXT", fnBahtText)
}

// fnErf implements ERF(lower_limit, [upper_limit]).
func fnErf(_ Context, args []Arg) value.Value {
	if len(args) < 1 || len(args) > 2 {
		return value.Error(value.ErrValue)
	}
	lower, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	if len(args) == 1 || args[1].Omitted {
		return value.Number(math.Erf(lower))
	}
	upper, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	return value.Number(math.Erf(upper) - math.Erf(lower))
}

// fnErfPrecise implements ERF.PRECISE(x).
func fnErfPrecise(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(math.Erf(x))
}

// fnErfc implements ERFC(x) and ERFC.PRECISE(x).
func fnErfc(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(math.Erfc(x))
}

// fnAcot implements ACOT(number), returning the principal arccotangent in (0, pi).
func fnAcot(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	return value.Number(math.Pi/2 - math.Atan(x))
}

// fnAcoth implements ACOTH(number), returning 0.5 * ln((x+1)/(x-1)) for |x| > 1.
func fnAcoth(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	x, e := ToNumber(args[0].AsScalar())
	if e != value.ErrNone {
		return value.Error(e)
	}
	if math.Abs(x) <= 1 {
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Atanh(1.0 / x))
}

// fnSeriesSum implements SERIESSUM(x, n, m, coefficients): sum_{i=0..k-1} coeff[i] * x^(n + i*m).
func fnSeriesSum(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	x, e1 := ToNumber(args[0].AsScalar())
	if e1 != value.ErrNone {
		return value.Error(e1)
	}
	n, e2 := ToNumber(args[1].AsScalar())
	if e2 != value.ErrNone {
		return value.Error(e2)
	}
	m, e3 := ToNumber(args[2].AsScalar())
	if e3 != value.ErrNone {
		return value.Error(e3)
	}

	var coeffs []float64
	if args[3].IsRange {
		coeffs = make([]float64, len(args[3].Matrix.Data))
		for i, v := range args[3].Matrix.Data {
			switch v.Kind {
			case value.KindError:
				return v
			case value.KindEmpty:
				coeffs[i] = 0
			case value.KindNumber:
				coeffs[i] = v.Num
			default:
				return value.Error(value.ErrValue)
			}
		}
	} else {
		c, ec := ToNumber(args[3].AsScalar())
		if ec != value.ErrNone {
			return value.Error(ec)
		}
		coeffs = []float64{c}
	}

	sum := 0.0
	for i, c := range coeffs {
		exp := n + float64(i)*m
		if x == 0 && exp < 0 {
			return value.Error(value.ErrDiv0)
		}
		term := c * math.Pow(x, exp)
		if math.IsNaN(term) || math.IsInf(term, 0) {
			return value.Error(value.ErrNum)
		}
		sum += term
	}
	if math.IsNaN(sum) || math.IsInf(sum, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(sum)
}

var (
	thaiDigits = [10]string{"", "หนึ่ง", "สอง", "สาม", "สี่", "ห้า", "หก", "เจ็ด", "แปด", "เก้า"}
	thaiPlaces = [6]string{"", "สิบ", "ร้อย", "พัน", "หมื่น", "แสน"}
)

// fnBahtText implements Excel BAHTTEXT(number), converting a number to Thai Baht text.
func fnBahtText(_ Context, args []Arg) value.Value {
	if len(args) != 1 {
		return value.Error(value.ErrValue)
	}
	num, errCode := ToNumber(args[0].AsScalar())
	if errCode != value.ErrNone {
		return value.Error(errCode)
	}
	if math.IsNaN(num) || math.IsInf(num, 0) || math.Abs(num) >= 1e15 {
		return value.Error(value.ErrNum)
	}

	totalSatang := int64(math.Round(math.Abs(num) * 100))
	if totalSatang == 0 {
		return value.String("ศูนย์บาทถ้วน")
	}

	baht := totalSatang / 100
	satang := totalSatang % 100

	var b strings.Builder
	if num < 0 {
		b.WriteString("ลบ")
	}
	if baht > 0 {
		b.WriteString(thaiInteger(baht))
		b.WriteString("บาท")
	}
	if satang == 0 {
		b.WriteString("ถ้วน")
	} else {
		b.WriteString(thaiInteger(satang))
		b.WriteString("สตางค์")
	}
	return value.String(b.String())
}

// thaiInteger converts a positive integer n > 0 into standard Thai words using 6-digit million groups.
func thaiInteger(n int64) string {
	groups := make([]int64, 0, 3)
	for n > 0 {
		groups = append(groups, n%1_000_000)
		n /= 1_000_000
	}
	var b strings.Builder
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		if g > 0 {
			b.WriteString(thaiSixDigitGroup(g, i < len(groups)-1))
		}
		if i > 0 {
			b.WriteString("ล้าน")
		}
	}
	return b.String()
}

func thaiSixDigitGroup(g int64, hasHigherGroup bool) string {
	var digits [6]int
	tmp := g
	highest := 0
	for p := 0; p < 6 && tmp > 0; p++ {
		digits[p] = int(tmp % 10)
		if digits[p] > 0 {
			highest = p
		}
		tmp /= 10
	}

	var b strings.Builder
	for p := highest; p >= 0; p-- {
		d := digits[p]
		if d == 0 {
			continue
		}
		switch {
		case p == 0 && d == 1 && (highest > 0 || hasHigherGroup):
			b.WriteString("เอ็ด")
		case p == 1 && d == 1:
			b.WriteString("สิบ")
		case p == 1 && d == 2:
			b.WriteString("ยี่สิบ")
		default:
			b.WriteString(thaiDigits[d])
			b.WriteString(thaiPlaces[p])
		}
	}
	return b.String()
}
