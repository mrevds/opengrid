package funcs

import (
	"math"

	"opengrid/internal/core/value"
)

func oddBondDaysBetween(d1, d2 float64, basis int) float64 {
	if d2 <= d1 {
		return 0
	}
	days, _, _ := dayCount(d1, d2, basis)
	return days
}

func oddBondPeriodLength(pStart, pEnd float64, freq, basis int) float64 {
	switch basis {
	case 1:
		return pEnd - pStart
	case 3:
		return 365.0 / float64(freq)
	default: // 0, 2, 4
		return 360.0 / float64(freq)
	}
}

type oddFParams struct {
	settle   float64
	maturity float64
	issue    float64
	firstCpn float64
	rate     float64
	redemp   float64
	freq     int
	basis    int
}

func calcOddFPrice(p oddFParams, yld float64) (float64, bool) {
	fcDate := SerialToDate(p.firstCpn)
	matDate := SerialToDate(p.maturity)
	eom := isEndOfMonth(matDate)
	step := 12 / p.freq
	f := float64(p.freq)
	base := 1.0 + yld/f
	if base <= 0 {
		return 0, false
	}
	cpn := 100.0 * p.rate / f

	// Count regular coupons from firstCpn through maturity (inclusive), stepping backward from maturity.
	numCpns := 1
	cur := matDate
	for cur.After(fcDate) {
		cur = addMonthsCoupon(matDate, -numCpns*step, eom)
		numCpns++
		if numCpns > 20000 {
			return 0, false
		}
	}
	if !cur.Equal(fcDate) {
		return 0, false
	}

	// Build quasi-coupon periods backwards from firstCpn until <= issue, anchored at maturity
	// so February clamping (day 29/30 -> 28) never permanently shifts subsequent dates.
	type qPeriod struct {
		start float64
		end   float64
	}
	var periods []qPeriod
	qEnd := fcDate
	for i := 0; i < 2000; i++ {
		qStart := addMonthsCoupon(matDate, -(numCpns+i)*step, eom)
		qStartSer := math.Floor(DateToSerial(qStart))
		qEndSer := math.Floor(DateToSerial(qEnd))
		periods = append(periods, qPeriod{start: qStartSer, end: qEndSer})
		if qStartSer <= p.issue {
			break
		}
		qEnd = qStart
	}
	if len(periods) == 0 || periods[len(periods)-1].start > p.issue {
		return 0, false
	}

	prevZeroEnd := periods[0].start
	eZero := oddBondPeriodLength(prevZeroEnd, p.firstCpn, p.freq, p.basis)
	if eZero <= 0 {
		return 0, false
	}

	// Short odd first period: issue lies inside the single quasi-coupon ending at firstCpn.
	if len(periods) == 1 {
		a := oddBondDaysBetween(p.issue, p.settle, p.basis)
		dfc := oddBondDaysBetween(p.issue, p.firstCpn, p.basis)
		dsc := oddBondDaysBetween(p.settle, p.firstCpn, p.basis)
		if p.basis == 0 || p.basis == 4 {
			dsc = dfc - a
		}
		dscE := dsc / eZero
		pvRed := p.redemp / math.Pow(base, float64(numCpns-1)+dscE)
		pvFirst := cpn * (dfc / eZero) / math.Pow(base, dscE)
		pvRest := 0.0
		for k := 2; k <= numCpns; k++ {
			pvRest += cpn / math.Pow(base, float64(k-1)+dscE)
		}
		return pvRed + pvFirst + pvRest - cpn*(a/eZero), true
	}

	// Long odd first period: issue precedes more than one quasi-coupon before firstCpn.
	sumDC := 0.0
	sumA := 0.0
	nq := 0
	var dscFrac float64
	for _, qp := range periods {
		nl := oddBondPeriodLength(qp.start, qp.end, p.freq, p.basis)
		if nl <= 0 {
			return 0, false
		}
		dcStart := math.Max(p.issue, qp.start)
		sumDC += oddBondDaysBetween(dcStart, qp.end, p.basis) / nl

		switch {
		case p.settle >= qp.end:
			sumA += oddBondDaysBetween(dcStart, qp.end, p.basis) / nl
		case p.settle > qp.start:
			sumA += oddBondDaysBetween(dcStart, p.settle, p.basis) / nl
			dsc := oddBondDaysBetween(p.settle, qp.end, p.basis)
			if p.basis == 0 || p.basis == 4 {
				dsc = nl - oddBondDaysBetween(qp.start, p.settle, p.basis)
			}
			dscFrac = dsc / nl
		default:
			nq++
		}
	}

	tailExp := float64(nq) + dscFrac
	pvRed := p.redemp / math.Pow(base, float64(numCpns-1)+tailExp)
	pvFirst := cpn * sumDC / math.Pow(base, tailExp)
	pvRest := 0.0
	for k := 2; k <= numCpns; k++ {
		pvRest += cpn / math.Pow(base, float64(k-1)+tailExp)
	}
	return pvRed + pvFirst + pvRest - cpn*sumA, true
}

func parseOddFArgs(args []Arg) (oddFParams, float64, value.ErrorCode) {
	if len(args) < 8 || len(args) > 9 {
		return oddFParams{}, 0, value.ErrValue
	}
	v, e := nums(args, 0, 1, 2, 3, 4, 5, 6, 7)
	if e != value.ErrNone {
		return oddFParams{}, 0, e
	}
	basisVal, e := optNum(args, 8, 0)
	if e != value.ErrNone {
		return oddFParams{}, 0, e
	}
	settle := math.Trunc(v[0])
	maturity := math.Trunc(v[1])
	issue := math.Trunc(v[2])
	firstCpn := math.Trunc(v[3])
	rate, val5, redemp := v[4], v[5], v[6]
	freq := int(math.Trunc(v[7]))
	basis := int(math.Trunc(basisVal))

	if rate < 0 || val5 <= 0 && args[5].AsScalar().Num < 0 || redemp <= 0 ||
		!validCouponFreq(freq) || basis < 0 || basis > 4 ||
		issue >= settle || settle >= firstCpn || firstCpn >= maturity {
		return oddFParams{}, 0, value.ErrNum
	}
	return oddFParams{
		settle:   settle,
		maturity: maturity,
		issue:    issue,
		firstCpn: firstCpn,
		rate:     rate,
		redemp:   redemp,
		freq:     freq,
		basis:    basis,
	}, val5, value.ErrNone
}

// fnOddFPrice implements ODDFPRICE(settlement, maturity, issue, first_coupon, rate, yld, redemption, frequency, [basis]).
func fnOddFPrice(_ Context, args []Arg) value.Value {
	p, yld, e := parseOddFArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if yld < 0 {
		return value.Error(value.ErrNum)
	}
	price, ok := calcOddFPrice(p, yld)
	if !ok || math.IsNaN(price) || math.IsInf(price, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(price)
}

// fnOddFYield implements ODDFYIELD(settlement, maturity, issue, first_coupon, rate, pr, redemption, frequency, [basis]).
func fnOddFYield(_ Context, args []Arg) value.Value {
	p, pr, e := parseOddFArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if pr <= 0 {
		return value.Error(value.ErrNum)
	}

	y := p.rate
	if y <= 0 {
		y = 0.05
	}
	lo := -float64(p.freq) + 1e-6
	hi := 100.0
	eps := 1e-7

	for i := 0; i < 120; i++ {
		val, ok := calcOddFPrice(p, y)
		if !ok {
			return value.Error(value.ErrNum)
		}
		diff := val - pr
		if math.Abs(diff) < 1e-10 {
			return value.Number(y)
		}
		if diff > 0 {
			lo = math.Max(lo, y)
		} else {
			hi = math.Min(hi, y)
		}

		vPlus, okP := calcOddFPrice(p, y+eps)
		vMinus, okM := calcOddFPrice(p, y-eps)
		next := y
		if okP && okM {
			dp := (vPlus - vMinus) / (2 * eps)
			if dp != 0 && !math.IsNaN(dp) && !math.IsInf(dp, 0) {
				next = y - diff/dp
			}
		}
		if next <= lo || next >= hi || math.IsNaN(next) {
			next = 0.5 * (lo + hi)
		}
		if math.Abs(next-y) < 1e-12 {
			return value.Number(next)
		}
		y = next
	}
	return value.Error(value.ErrNum)
}

type oddLSums struct {
	sumDC  float64
	sumA   float64
	sumDSC float64
}

func calcOddLSums(settle, maturity, lastInt float64, freq, basis int) (oddLSums, bool) {
	liDate := SerialToDate(lastInt)
	eom := isEndOfMonth(liDate)
	step := 12 / freq

	var sums oddLSums
	cur := liDate
	for k := 0; k < 2000; k++ {
		curSer := math.Floor(DateToSerial(cur))
		if curSer >= maturity {
			break
		}
		next := addMonthsCoupon(liDate, (k+1)*step, eom)
		nextSer := math.Floor(DateToSerial(next))
		nl := oddBondPeriodLength(curSer, nextSer, freq, basis)
		if nl <= 0 {
			return oddLSums{}, false
		}
		endCap := math.Min(maturity, nextSer)
		sums.sumDC += oddBondDaysBetween(curSer, endCap, basis) / nl

		if settle > curSer {
			aEnd := math.Min(settle, endCap)
			sums.sumA += oddBondDaysBetween(curSer, aEnd, basis) / nl
		}
		dscStart := math.Max(settle, curSer)
		if endCap > dscStart {
			if (basis == 0 || basis == 4) && settle > curSer && nextSer > settle && endCap == nextSer {
				sums.sumDSC += (nl - oddBondDaysBetween(curSer, settle, basis)) / nl
			} else {
				sums.sumDSC += oddBondDaysBetween(dscStart, endCap, basis) / nl
			}
		}
		cur = next
	}
	return sums, sums.sumDSC > 0
}

func parseOddLArgs(args []Arg) (settle, maturity, lastInt, rate, val4, redemp float64, freq, basis int, errCode value.ErrorCode) {
	if len(args) < 7 || len(args) > 8 {
		return 0, 0, 0, 0, 0, 0, 0, 0, value.ErrValue
	}
	v, e := nums(args, 0, 1, 2, 3, 4, 5, 6)
	if e != value.ErrNone {
		return 0, 0, 0, 0, 0, 0, 0, 0, e
	}
	basisVal, e := optNum(args, 7, 0)
	if e != value.ErrNone {
		return 0, 0, 0, 0, 0, 0, 0, 0, e
	}
	settle = math.Trunc(v[0])
	maturity = math.Trunc(v[1])
	lastInt = math.Trunc(v[2])
	rate, val4, redemp = v[3], v[4], v[5]
	freq = int(math.Trunc(v[6]))
	basis = int(math.Trunc(basisVal))
	if rate < 0 || val4 < 0 || redemp <= 0 || !validCouponFreq(freq) || basis < 0 || basis > 4 ||
		lastInt >= settle || settle >= maturity {
		return 0, 0, 0, 0, 0, 0, 0, 0, value.ErrNum
	}
	return settle, maturity, lastInt, rate, val4, redemp, freq, basis, value.ErrNone
}

// fnOddLPrice implements ODDLPRICE(settlement, maturity, last_interest, rate, yld, redemption, frequency, [basis]).
func fnOddLPrice(_ Context, args []Arg) value.Value {
	settle, maturity, lastInt, rate, yld, redemp, freq, basis, e := parseOddLArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sums, ok := calcOddLSums(settle, maturity, lastInt, freq, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	f := float64(freq)
	cpn := 100.0 * rate / f
	denom := 1.0 + (yld/f)*sums.sumDSC
	if denom <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number((redemp+cpn*sums.sumDC)/denom - cpn*sums.sumA)
}

// fnOddLYield implements ODDLYIELD(settlement, maturity, last_interest, rate, pr, redemption, frequency, [basis]).
func fnOddLYield(_ Context, args []Arg) value.Value {
	settle, maturity, lastInt, rate, pr, redemp, freq, basis, e := parseOddLArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	if pr <= 0 {
		return value.Error(value.ErrNum)
	}
	sums, ok := calcOddLSums(settle, maturity, lastInt, freq, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	f := float64(freq)
	cpn := 100.0 * rate / f
	termDen := pr + cpn*sums.sumA
	if termDen <= 0 {
		return value.Error(value.ErrNum)
	}
	yld := ((redemp+cpn*sums.sumDC)/termDen - 1.0) * (f / sums.sumDSC)
	if math.IsNaN(yld) || math.IsInf(yld, 0) {
		return value.Error(value.ErrNum)
	}
	return value.Number(yld)
}
