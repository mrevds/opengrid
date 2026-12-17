package funcs

import (
	"math"
	"time"

	"opengrid/internal/core/value"
)

// registerExcelGaps2 registers Wave 2 Excel-parity functions (starting with Wave 2.1 Finance).
func registerExcelGaps2(r *Registry) {
	// Wave 2.1: Financial functions (loans, investments, coupons, bonds, T-bills, French depreciation).
	r.Register("ISPMT", fnISPMT)
	r.Register("PDURATION", fnPDuration)
	r.Register("RRI", fnRRI)
	r.Register("ACCRINT", fnAccrInt)
	r.Register("ACCRINTM", fnAccrIntM)
	r.Register("COUPDAYBS", fnCoupDayBS)
	r.Register("COUPDAYS", fnCoupDays)
	r.Register("COUPDAYSNC", fnCoupDaysNC)
	r.Register("COUPNCD", fnCoupNCD)
	r.Register("COUPNUM", fnCoupNum)
	r.Register("COUPPCD", fnCoupPCD)
	r.Register("PRICE", fnPrice)
	r.Register("YIELD", fnYield)
	r.Register("ODDFPRICE", fnOddFPrice)
	r.Register("ODDFYIELD", fnOddFYield)
	r.Register("ODDLPRICE", fnOddLPrice)
	r.Register("ODDLYIELD", fnOddLYield)
	r.Register("DURATION", fnDuration(false))
	r.Register("MDURATION", fnDuration(true))
	r.Register("PRICEDISC", fnPriceDisc)
	r.Register("PRICEMAT", fnPriceMat)
	r.Register("YIELDDISC", fnYieldDisc)
	r.Register("YIELDMAT", fnYieldMat)
	r.Register("RECEIVED", fnReceived)
	r.Register("TBILLPRICE", fnTBillPrice)
	r.Register("TBILLYIELD", fnTBillYield)
	r.Register("TBILLEQ", fnTBillEq)
	r.Register("DOLLARDE", fnDollarDe)
	r.Register("DOLLARFR", fnDollarFr)
	r.Register("AMORLINC", fnAmorLinc)
	r.Register("AMORDEGRC", fnAmorDegrc)
}

// --- Loans & investment growth ---

// fnISPMT implements ISPMT(rate, per, nper, pv): interest paid during a specific period of an even-principal loan.
func fnISPMT(_ Context, args []Arg) value.Value {
	if len(args) != 4 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	rate, per, nper, pv := v[0], v[1], v[2], v[3]
	if nper == 0 {
		return value.Error(value.ErrDiv0)
	}
	return value.Number(pv * rate * (per/nper - 1))
}

// fnPDuration implements PDURATION(rate, pv, fv): number of periods for an investment to reach fv.
func fnPDuration(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	rate, pv, fv := v[0], v[1], v[2]
	if rate <= 0 || pv <= 0 || fv <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number((math.Log(fv) - math.Log(pv)) / math.Log(1+rate))
}

// fnRRI implements RRI(nper, pv, fv): equivalent interest rate for the growth of an investment.
func fnRRI(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	nper, pv, fv := v[0], v[1], v[2]
	if nper <= 0 || pv < 0 || fv < 0 {
		return value.Error(value.ErrNum)
	}
	if pv == 0 {
		if fv == 0 {
			return value.Number(0)
		}
		return value.Error(value.ErrNum)
	}
	return value.Number(math.Pow(fv/pv, 1/nper) - 1)
}

// --- Coupon date schedule helpers ---

func validCouponFreq(freq int) bool {
	return freq == 1 || freq == 2 || freq == 4
}

func isEndOfMonth(t time.Time) bool {
	return t.AddDate(0, 0, 1).Day() == 1
}

func lastDayOfMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// addMonthsCoupon shifts date d by deltaMonths, preserving Excel's end-of-month coupon rule.
func addMonthsCoupon(d time.Time, deltaMonths int, eom bool) time.Time {
	total := d.Year()*12 + int(d.Month()-1) + deltaMonths
	year := total / 12
	rem := total % 12
	if rem < 0 {
		rem += 12
		year--
	}
	month := time.Month(rem + 1)
	last := lastDayOfMonth(year, month)
	day := d.Day()
	if eom || day > last {
		day = last
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

type couponSchedule struct {
	pcd   float64 // previous coupon date serial (<= settlement)
	ncd   float64 // next coupon date serial (> settlement)
	count int     // COUPNUM: coupons payable between settlement and maturity
}

func buildCouponSchedule(settlement, maturity float64, freq int) (couponSchedule, bool) {
	s := math.Trunc(settlement)
	m := math.Trunc(maturity)
	if s < 0 || m < 0 || s >= m || !validCouponFreq(freq) {
		return couponSchedule{}, false
	}
	matDate := SerialToDate(m)
	eom := isEndOfMonth(matDate)
	step := 12 / freq

	// Step backward from maturity in fixed coupon increments until <= settlement.
	k := 0
	var pcdDate, ncdDate time.Time
	for {
		k++
		cand := addMonthsCoupon(matDate, -k*step, eom)
		if math.Floor(DateToSerial(cand)) <= s {
			pcdDate = cand
			ncdDate = addMonthsCoupon(matDate, -(k-1)*step, eom)
			break
		}
		if k > 20000 {
			return couponSchedule{}, false
		}
	}
	return couponSchedule{
		pcd:   math.Floor(DateToSerial(pcdDate)),
		ncd:   math.Floor(DateToSerial(ncdDate)),
		count: k,
	}, true
}

func parseCouponArgs(args []Arg) (s, m float64, freq, basis int, errCode value.ErrorCode) {
	if len(args) < 3 || len(args) > 4 {
		return 0, 0, 0, 0, value.ErrValue
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return 0, 0, 0, 0, e
	}
	bVal, e := optNum(args, 3, 0)
	if e != value.ErrNone {
		return 0, 0, 0, 0, e
	}
	s, m = math.Trunc(v[0]), math.Trunc(v[1])
	freq = int(math.Trunc(v[2]))
	basis = int(math.Trunc(bVal))
	if s < 0 || m < 0 || s >= m || !validCouponFreq(freq) || basis < 0 || basis > 4 {
		return 0, 0, 0, 0, value.ErrNum
	}
	return s, m, freq, basis, value.ErrNone
}

func coupDaysCalc(sc couponSchedule, freq, basis int) float64 {
	switch basis {
	case 1:
		return sc.ncd - sc.pcd
	case 3:
		return 365.0 / float64(freq)
	default: // 0, 2, 4
		return 360.0 / float64(freq)
	}
}

func coupDayBSCalc(sc couponSchedule, settlement float64, basis int) float64 {
	days, _, _ := dayCount(sc.pcd, settlement, basis)
	return days
}

func coupDaysNCCalc(sc couponSchedule, settlement float64, freq, basis int) float64 {
	if basis == 0 || basis == 4 {
		return coupDaysCalc(sc, freq, basis) - coupDayBSCalc(sc, settlement, basis)
	}
	return sc.ncd - settlement
}

func fnCoupPCD(_ Context, args []Arg) value.Value {
	s, m, freq, _, e := parseCouponArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(sc.pcd)
}

func fnCoupNCD(_ Context, args []Arg) value.Value {
	s, m, freq, _, e := parseCouponArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(sc.ncd)
}

func fnCoupNum(_ Context, args []Arg) value.Value {
	s, m, freq, _, e := parseCouponArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(float64(sc.count))
}

func fnCoupDayBS(_ Context, args []Arg) value.Value {
	s, m, freq, basis, e := parseCouponArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(coupDayBSCalc(sc, s, basis))
}

func fnCoupDays(_ Context, args []Arg) value.Value {
	s, m, freq, basis, e := parseCouponArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(coupDaysCalc(sc, freq, basis))
}

func fnCoupDaysNC(_ Context, args []Arg) value.Value {
	s, m, freq, basis, e := parseCouponArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(coupDaysNCCalc(sc, s, freq, basis))
}

// --- Accrued interest ---

// fnAccrInt implements ACCRINT(issue, first_interest, settlement, rate, par, frequency, [basis], [calc_method]).
func fnAccrInt(_ Context, args []Arg) value.Value {
	if len(args) < 6 || len(args) > 8 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3, 4, 5)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 6, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	calcFromIssue := optBool(args, 7, true)

	issue, firstInt, settle := math.Trunc(v[0]), math.Trunc(v[1]), math.Trunc(v[2])
	rate, par := v[3], v[4]
	freq := int(math.Trunc(v[5]))
	basis := int(math.Trunc(basisVal))

	if rate <= 0 || par <= 0 || !validCouponFreq(freq) || basis < 0 || basis > 4 || issue >= settle {
		return value.Error(value.ErrNum)
	}

	start := issue
	if !calcFromIssue && settle > firstInt && firstInt > issue {
		start = firstInt
	}

	// For non-Act/Act bases (0, 2, 3, 4), the quasi-coupon period length is constant (year/freq),
	// so sum(Ai/NLi) / freq equals dayCount(start, settle, basis) / year.
	if basis != 1 {
		days, year, ok := dayCount(start, settle, basis)
		if !ok {
			return value.Error(value.ErrNum)
		}
		return value.Number(par * rate * days / year)
	}

	// Basis 1 (Actual/Actual): partition [start, settle] across quasi-coupon periods anchored at firstInt.
	fiDate := SerialToDate(firstInt)
	eom := isEndOfMonth(fiDate)
	step := 12 / freq

	// Find first quasi-coupon end strictly after start.
	k := 0
	for math.Floor(DateToSerial(addMonthsCoupon(fiDate, k*step, eom))) > start && k > -20000 {
		k--
	}
	for math.Floor(DateToSerial(addMonthsCoupon(fiDate, k*step, eom))) <= start && k < 20000 {
		k++
	}

	sumFrac := 0.0
	for iter := 0; iter < 20000; iter++ {
		pStart := math.Floor(DateToSerial(addMonthsCoupon(fiDate, (k-1)*step, eom)))
		pEnd := math.Floor(DateToSerial(addMonthsCoupon(fiDate, k*step, eom)))
		nl := pEnd - pStart
		lo := math.Max(start, pStart)
		hi := math.Min(settle, pEnd)
		if hi > lo && nl > 0 {
			sumFrac += (hi - lo) / nl
		}
		if pEnd >= settle {
			break
		}
		k++
	}
	return value.Number(par * (rate / float64(freq)) * sumFrac)
}

// fnAccrIntM implements ACCRINTM(issue, settlement, rate, [par], [basis]).
func fnAccrIntM(_ Context, args []Arg) value.Value {
	if len(args) < 3 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	par, e := optNum(args, 3, 1000)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 4, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	issue, settle, rate := math.Trunc(v[0]), math.Trunc(v[1]), v[2]
	basis := int(math.Trunc(basisVal))
	if rate <= 0 || par <= 0 || issue >= settle || basis < 0 || basis > 4 {
		return value.Error(value.ErrNum)
	}
	days, year, ok := dayCount(issue, settle, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(par * rate * days / year)
}

// --- Bond pricing, yield & duration ---

func bondPrice(sc couponSchedule, settlement, rate, yld, redemption float64, freq, basis int) float64 {
	n := sc.count
	e := coupDaysCalc(sc, freq, basis)
	a := coupDayBSCalc(sc, settlement, basis)
	dsc := coupDaysNCCalc(sc, settlement, freq, basis)
	f := float64(freq)
	cpn := 100.0 * rate / f

	if n == 1 {
		t1 := cpn + redemption
		t2 := (yld/f)*(dsc/e) + 1.0
		t3 := cpn * (a / e)
		return t1/t2 - t3
	}

	dscE := dsc / e
	base := 1.0 + yld/f
	sum := redemption / math.Pow(base, float64(n-1)+dscE)
	for k := 1; k <= n; k++ {
		sum += cpn / math.Pow(base, float64(k-1)+dscE)
	}
	return sum - cpn*(a/e)
}

func bondPriceDeriv(sc couponSchedule, settlement, rate, yld, redemption float64, freq, basis int) float64 {
	n := sc.count
	e := coupDaysCalc(sc, freq, basis)
	dsc := coupDaysNCCalc(sc, settlement, freq, basis)
	f := float64(freq)
	cpn := 100.0 * rate / f
	dscE := dsc / e
	base := 1.0 + yld/f

	expLast := float64(n-1) + dscE
	deriv := -redemption * (expLast / f) / math.Pow(base, expLast+1)
	for k := 1; k <= n; k++ {
		exp := float64(k-1) + dscE
		deriv -= cpn * (exp / f) / math.Pow(base, exp+1)
	}
	return deriv
}

// fnPrice implements PRICE(settlement, maturity, rate, yld, redemption, frequency, [basis]).
func fnPrice(_ Context, args []Arg) value.Value {
	if len(args) < 6 || len(args) > 7 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3, 4, 5)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 6, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	s, m := math.Trunc(v[0]), math.Trunc(v[1])
	rate, yld, redemption := v[2], v[3], v[4]
	freq := int(math.Trunc(v[5]))
	basis := int(math.Trunc(basisVal))
	if s >= m || rate < 0 || yld < 0 || redemption <= 0 || !validCouponFreq(freq) || basis < 0 || basis > 4 {
		return value.Error(value.ErrNum)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}
	return value.Number(bondPrice(sc, s, rate, yld, redemption, freq, basis))
}

// fnYield implements YIELD(settlement, maturity, rate, pr, redemption, frequency, [basis]).
func fnYield(_ Context, args []Arg) value.Value {
	if len(args) < 6 || len(args) > 7 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3, 4, 5)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 6, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	s, m := math.Trunc(v[0]), math.Trunc(v[1])
	rate, pr, redemption := v[2], v[3], v[4]
	freq := int(math.Trunc(v[5]))
	basis := int(math.Trunc(basisVal))
	if s >= m || rate < 0 || pr <= 0 || redemption <= 0 || !validCouponFreq(freq) || basis < 0 || basis > 4 {
		return value.Error(value.ErrNum)
	}
	sc, ok := buildCouponSchedule(s, m, freq)
	if !ok {
		return value.Error(value.ErrNum)
	}

	if sc.count == 1 {
		f := float64(freq)
		eDays := coupDaysCalc(sc, freq, basis)
		aDays := coupDayBSCalc(sc, s, basis)
		dsc := coupDaysNCCalc(sc, s, freq, basis)
		if dsc <= 0 || eDays <= 0 {
			return value.Error(value.ErrNum)
		}
		denom := pr/100.0 + (aDays/eDays)*(rate/f)
		if denom <= 0 {
			return value.Error(value.ErrNum)
		}
		numer := (redemption/100.0 + rate/f) - denom
		return value.Number((numer / denom) * (f * eDays / dsc))
	}

	// Newton-Raphson with monotonic bracket safeguard; bondPrice(y) strictly decreases in y > -freq.
	y := rate
	if y <= 0 {
		y = 0.05
	}
	lo := -float64(freq) + 1e-6
	hi := 100.0
	for i := 0; i < 100; i++ {
		p := bondPrice(sc, s, rate, y, redemption, freq, basis)
		diff := p - pr
		if math.Abs(diff) < 1e-10 {
			return value.Number(y)
		}
		if diff > 0 {
			lo = math.Max(lo, y)
		} else {
			hi = math.Min(hi, y)
		}
		dp := bondPriceDeriv(sc, s, rate, y, redemption, freq, basis)
		next := y
		if dp != 0 && !math.IsNaN(dp) && !math.IsInf(dp, 0) {
			next = y - diff/dp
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

// fnDuration implements DURATION and MDURATION: (settlement, maturity, coupon, yld, frequency, [basis]).
func fnDuration(modified bool) Fn {
	return func(_ Context, args []Arg) value.Value {
		if len(args) < 5 || len(args) > 6 {
			return value.Error(value.ErrValue)
		}
		v, e := nums(args, 0, 1, 2, 3, 4)
		if e != value.ErrNone {
			return value.Error(e)
		}
		basisVal, e := optNum(args, 5, 0)
		if e != value.ErrNone {
			return value.Error(e)
		}
		s, m := math.Trunc(v[0]), math.Trunc(v[1])
		coupon, yld := v[2], v[3]
		freq := int(math.Trunc(v[4]))
		basis := int(math.Trunc(basisVal))
		if s >= m || coupon < 0 || yld < 0 || !validCouponFreq(freq) || basis < 0 || basis > 4 {
			return value.Error(value.ErrNum)
		}
		sc, ok := buildCouponSchedule(s, m, freq)
		if !ok {
			return value.Error(value.ErrNum)
		}
		f := float64(freq)
		eDays := coupDaysCalc(sc, freq, basis)
		dsc := coupDaysNCCalc(sc, s, freq, basis)
		dscE := dsc / eDays
		base := 1.0 + yld/f
		cpn := 100.0 * coupon / f

		weighted := 0.0
		pvSum := 0.0
		for k := 1; k <= sc.count; k++ {
			periods := float64(k-1) + dscE
			cf := cpn
			if k == sc.count {
				cf += 100.0
			}
			pv := cf / math.Pow(base, periods)
			weighted += (periods / f) * pv
			pvSum += pv
		}
		if pvSum == 0 {
			return value.Error(value.ErrNum)
		}
		mac := weighted / pvSum
		if modified {
			return value.Number(mac / base)
		}
		return value.Number(mac)
	}
}

// --- Discounted & at-maturity securities ---

// fnPriceDisc implements PRICEDISC(settlement, maturity, discount, redemption, [basis]).
func fnPriceDisc(_ Context, args []Arg) value.Value {
	return moneyMarket(args, func(discount, redemption, days, year float64) float64 {
		return redemption - discount*redemption*(days/year)
	})
}

// fnYieldDisc implements YIELDDISC(settlement, maturity, pr, redemption, [basis]).
func fnYieldDisc(_ Context, args []Arg) value.Value {
	return moneyMarket(args, func(pr, redemption, days, year float64) float64 {
		return ((redemption - pr) / pr) * (year / days)
	})
}

// fnReceived implements RECEIVED(settlement, maturity, investment, discount, [basis]).
func fnReceived(_ Context, args []Arg) value.Value {
	if len(args) < 4 || len(args) > 5 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 4, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	s, m, inv, disc := math.Trunc(v[0]), math.Trunc(v[1]), v[2], v[3]
	if s >= m || inv <= 0 || disc <= 0 {
		return value.Error(value.ErrNum)
	}
	days, year, ok := dayCount(s, m, int(math.Trunc(basisVal)))
	if !ok || days <= 0 {
		return value.Error(value.ErrNum)
	}
	denom := 1.0 - disc*(days/year)
	if denom <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(inv / denom)
}

// fnPriceMat implements PRICEMAT(settlement, maturity, issue, rate, yld, [basis]).
func fnPriceMat(_ Context, args []Arg) value.Value {
	if len(args) < 5 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3, 4)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 5, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	s, m, issue := math.Trunc(v[0]), math.Trunc(v[1]), math.Trunc(v[2])
	rate, yld := v[3], v[4]
	basis := int(math.Trunc(basisVal))
	if s >= m || issue >= m || issue > s || rate < 0 || yld < 0 || basis < 0 || basis > 4 {
		return value.Error(value.ErrNum)
	}
	dim, bYear, ok := dayCount(issue, m, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	dsm, _, ok := dayCount(s, m, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	aDays, _, ok := dayCount(issue, s, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	denom := 1.0 + (dsm/bYear)*yld
	if denom <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number((100.0+(dim/bYear)*rate*100.0)/denom - (aDays/bYear)*rate*100.0)
}

// fnYieldMat implements YIELDMAT(settlement, maturity, issue, rate, pr, [basis]).
func fnYieldMat(_ Context, args []Arg) value.Value {
	if len(args) < 5 || len(args) > 6 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2, 3, 4)
	if e != value.ErrNone {
		return value.Error(e)
	}
	basisVal, e := optNum(args, 5, 0)
	if e != value.ErrNone {
		return value.Error(e)
	}
	s, m, issue := math.Trunc(v[0]), math.Trunc(v[1]), math.Trunc(v[2])
	rate, pr := v[3], v[4]
	basis := int(math.Trunc(basisVal))
	if s >= m || issue >= m || issue > s || rate < 0 || pr <= 0 || basis < 0 || basis > 4 {
		return value.Error(value.ErrNum)
	}
	dim, bYear, ok := dayCount(issue, m, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	dsm, _, ok := dayCount(s, m, basis)
	if !ok || dsm <= 0 {
		return value.Error(value.ErrNum)
	}
	aDays, _, ok := dayCount(issue, s, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	denom := pr/100.0 + (aDays/bYear)*rate
	if denom <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(((1.0+(dim/bYear)*rate)/denom - 1.0) * (bYear / dsm))
}

// --- US Treasury bills ---

func tbillDSM(settlement, maturity float64) (float64, bool) {
	s, m := math.Trunc(settlement), math.Trunc(maturity)
	if s < 0 || m < 0 || s >= m {
		return 0, false
	}
	// Excel rejects T-bills maturing more than one calendar year after settlement.
	sDate := SerialToDate(s)
	maxMat := math.Floor(DateToSerial(addMonthsCoupon(sDate, 12, false)))
	if m > maxMat {
		return 0, false
	}
	return m - s, true
}

// fnTBillPrice implements TBILLPRICE(settlement, maturity, discount).
func fnTBillPrice(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	dsm, ok := tbillDSM(v[0], v[1])
	if !ok || v[2] <= 0 {
		return value.Error(value.ErrNum)
	}
	pr := 100.0 * (1.0 - v[2]*dsm/360.0)
	if pr <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(pr)
}

// fnTBillYield implements TBILLYIELD(settlement, maturity, pr).
func fnTBillYield(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	dsm, ok := tbillDSM(v[0], v[1])
	if !ok || v[2] <= 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number(((100.0 - v[2]) / v[2]) * (360.0 / dsm))
}

// fnTBillEq implements TBILLEQ(settlement, maturity, discount).
func fnTBillEq(_ Context, args []Arg) value.Value {
	if len(args) != 3 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1, 2)
	if e != value.ErrNone {
		return value.Error(e)
	}
	dsm, ok := tbillDSM(v[0], v[1])
	if !ok || v[2] <= 0 {
		return value.Error(value.ErrNum)
	}
	disc := v[2]
	if dsm <= 182 {
		denom := 360.0 - disc*dsm
		if denom <= 0 {
			return value.Error(value.ErrNum)
		}
		return value.Number((365.0 * disc) / denom)
	}
	// Longer than half a year: semi-annual compounding quadratic formula (ODF 1.2 / Excel).
	price := 1.0 - disc*dsm/360.0
	if price <= 0 {
		return value.Error(value.ErrNum)
	}
	a := dsm / 365.0
	t := a - 0.5
	rad := a*a - 2.0*t*(1.0-1.0/price)
	if rad < 0 || t == 0 {
		return value.Error(value.ErrNum)
	}
	return value.Number((-a + math.Sqrt(rad)) / t)
}

// --- Fractional dollar conversions ---

// fnDollarDe implements DOLLARDE(fractional_dollar, fraction).
func fnDollarDe(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	frac := math.Trunc(v[1])
	if frac < 0 {
		return value.Error(value.ErrNum)
	}
	if frac < 1 {
		return value.Error(value.ErrDiv0)
	}
	sign := 1.0
	x := v[0]
	if x < 0 {
		sign = -1.0
		x = -x
	}
	intPart := math.Floor(x)
	rem := x - intPart
	digits := math.Pow(10, math.Ceil(math.Log10(frac)))
	return value.Number(sign * (intPart + (rem*digits)/frac))
}

// fnDollarFr implements DOLLARFR(decimal_dollar, fraction).
func fnDollarFr(_ Context, args []Arg) value.Value {
	if len(args) != 2 {
		return value.Error(value.ErrValue)
	}
	v, e := nums(args, 0, 1)
	if e != value.ErrNone {
		return value.Error(e)
	}
	frac := math.Trunc(v[1])
	if frac < 0 {
		return value.Error(value.ErrNum)
	}
	if frac < 1 {
		return value.Error(value.ErrDiv0)
	}
	sign := 1.0
	x := v[0]
	if x < 0 {
		sign = -1.0
		x = -x
	}
	intPart := math.Floor(x)
	rem := x - intPart
	digits := math.Pow(10, math.Ceil(math.Log10(frac)))
	return value.Number(sign * (intPart + (rem*frac)/digits))
}

// --- French depreciation (AMORLINC, AMORDEGRC) ---

func parseAmorArgs(args []Arg) (cost, purchased, firstPer, salvage float64, period int, rate float64, basis int, errCode value.ErrorCode) {
	if len(args) < 6 || len(args) > 7 {
		return 0, 0, 0, 0, 0, 0, 0, value.ErrValue
	}
	v, e := nums(args, 0, 1, 2, 3, 4, 5)
	if e != value.ErrNone {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	basisVal, e := optNum(args, 6, 0)
	if e != value.ErrNone {
		return 0, 0, 0, 0, 0, 0, 0, e
	}
	cost = v[0]
	purchased = math.Trunc(v[1])
	firstPer = math.Trunc(v[2])
	salvage = v[3]
	period = int(math.Trunc(v[4]))
	rate = v[5]
	basis = int(math.Trunc(basisVal))
	// Basis 2 (Actual/360) is explicitly disallowed by Excel for AMORLINC / AMORDEGRC.
	if cost <= 0 || salvage < 0 || salvage >= cost || period < 0 || rate <= 0 || purchased > firstPer || basis < 0 || basis > 4 || basis == 2 {
		return 0, 0, 0, 0, 0, 0, 0, value.ErrNum
	}
	return cost, purchased, firstPer, salvage, period, rate, basis, value.ErrNone
}

// fnAmorLinc implements AMORLINC(cost, date_purchased, first_period, salvage, period, rate, [basis]).
func fnAmorLinc(_ Context, args []Arg) value.Value {
	cost, purchased, firstPer, salvage, period, rate, basis, e := parseAmorArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	days, year, ok := dayCount(purchased, firstPer, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	maxDepr := cost - salvage
	dep0 := cost * rate * (days / year)
	if dep0 > maxDepr {
		dep0 = maxDepr
	}
	if period == 0 {
		return value.Number(dep0)
	}
	full := cost * rate
	cum := dep0
	for p := 1; p <= period; p++ {
		rem := maxDepr - cum
		if rem <= 0 {
			return value.Number(0)
		}
		dep := math.Min(full, rem)
		if p == period {
			return value.Number(dep)
		}
		cum += dep
	}
	return value.Number(0)
}

// fnAmorDegrc implements AMORDEGRC(cost, date_purchased, first_period, salvage, period, rate, [basis]).
func fnAmorDegrc(_ Context, args []Arg) value.Value {
	cost, purchased, firstPer, salvage, period, rate, basis, e := parseAmorArgs(args)
	if e != value.ErrNone {
		return value.Error(e)
	}
	life := 1.0 / rate
	var coeff float64
	switch {
	case life < 3:
		coeff = 1.0
	case life < 5:
		coeff = 1.5
	case life <= 6:
		coeff = 2.0
	default:
		coeff = 2.5
	}
	days, year, ok := dayCount(purchased, firstPer, basis)
	if !ok {
		return value.Error(value.ErrNum)
	}
	effRate := rate * coeff
	frac := days / year
	dep0 := math.Round(cost * effRate * frac)
	if dep0 > cost-salvage {
		dep0 = math.Round(cost - salvage)
	}
	if period == 0 {
		return value.Number(dep0)
	}
	nbv := cost - dep0
	usePer := int(math.Trunc(life-frac)) + 1
	if period >= usePer {
		return value.Number(0)
	}
	for p := 1; p <= period; p++ {
		rem := nbv - salvage
		if rem <= 0 {
			return value.Number(0)
		}
		var dep float64
		switch usePer - p {
		case 2:
			dep = math.Round(nbv * 0.5)
		case 1:
			dep = math.Round(nbv)
		default:
			dep = math.Round(nbv * effRate)
		}
		if dep > rem {
			dep = math.Round(rem)
		}
		if p == period {
			return value.Number(dep)
		}
		nbv -= dep
	}
	return value.Number(0)
}
