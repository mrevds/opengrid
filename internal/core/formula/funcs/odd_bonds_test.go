package funcs

import (
	"math"
	"testing"
	"time"

	"opengrid/internal/core/value"
)

func dateArg(year, month, day int) Arg {
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return Arg{Scalar: value.Number(DateToSerial(t))}
}

func numArg(n float64) Arg {
	return Arg{Scalar: value.Number(n)}
}

func TestOddBondFunctions(t *testing.T) {
	ctx := Context{}

	// Excel doc ODDFPRICE example: ODDFPRICE(2008-11-11, 2021-03-01, 2008-10-15, 2009-03-01, 7.85%, 6.25%, 100, 2, 1) -> 113.597717
	oddfP := fnOddFPrice(ctx, []Arg{
		dateArg(2008, 11, 11),
		dateArg(2021, 3, 1),
		dateArg(2008, 10, 15),
		dateArg(2009, 3, 1),
		numArg(0.0785),
		numArg(0.0625),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if oddfP.Kind != value.KindNumber || math.Abs(oddfP.Num-113.597717) > 1e-4 {
		t.Fatalf("ODDFPRICE = %#v, want ~113.597717", oddfP)
	}

	// ODDFYIELD inverse roundtrip
	oddfY := fnOddFYield(ctx, []Arg{
		dateArg(2008, 11, 11),
		dateArg(2021, 3, 1),
		dateArg(2008, 10, 15),
		dateArg(2009, 3, 1),
		numArg(0.0785),
		numArg(oddfP.Num),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if oddfY.Kind != value.KindNumber || math.Abs(oddfY.Num-0.0625) > 1e-6 {
		t.Fatalf("ODDFYIELD = %#v, want 0.0625", oddfY)
	}

	// Long odd first period (> 1 quasi-coupon period before first_coupon)
	longP := fnOddFPrice(ctx, []Arg{
		dateArg(2008, 6, 15),
		dateArg(2015, 3, 1),
		dateArg(2008, 1, 15),
		dateArg(2009, 3, 1),
		numArg(0.06),
		numArg(0.05),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if longP.Kind != value.KindNumber || longP.Num <= 100 {
		t.Fatalf("ODDFPRICE long first period = %#v, want >100", longP)
	}
	longY := fnOddFYield(ctx, []Arg{
		dateArg(2008, 6, 15),
		dateArg(2015, 3, 1),
		dateArg(2008, 1, 15),
		dateArg(2009, 3, 1),
		numArg(0.06),
		numArg(longP.Num),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if longY.Kind != value.KindNumber || math.Abs(longY.Num-0.05) > 1e-6 {
		t.Fatalf("ODDFYIELD long roundtrip = %#v, want 0.05", longY)
	}

	// Excel doc ODDLPRICE example: ODDLPRICE(2008-02-07, 2008-06-15, 2007-10-15, 3.75%, 4.05%, 100, 2, 0) -> 99.878286
	oddlP := fnOddLPrice(ctx, []Arg{
		dateArg(2008, 2, 7),
		dateArg(2008, 6, 15),
		dateArg(2007, 10, 15),
		numArg(0.0375),
		numArg(0.0405),
		numArg(100),
		numArg(2),
		numArg(0),
	})
	if oddlP.Kind != value.KindNumber || math.Abs(oddlP.Num-99.878286) > 1e-5 {
		t.Fatalf("ODDLPRICE = %#v, want ~99.878286", oddlP)
	}

	// ODDLYIELD exact closed-form inverse
	oddlY := fnOddLYield(ctx, []Arg{
		dateArg(2008, 2, 7),
		dateArg(2008, 6, 15),
		dateArg(2007, 10, 15),
		numArg(0.0375),
		numArg(oddlP.Num),
		numArg(100),
		numArg(2),
		numArg(0),
	})
	if oddlY.Kind != value.KindNumber || math.Abs(oddlY.Num-0.0405) > 1e-7 {
		t.Fatalf("ODDLYIELD = %#v, want 0.0405", oddlY)
	}

	// Date order validation -> #NUM!
	bad := fnOddFPrice(ctx, []Arg{
		dateArg(2008, 10, 1),
		dateArg(2021, 3, 1),
		dateArg(2008, 10, 15), // issue after settlement
		dateArg(2009, 3, 1),
		numArg(0.05),
		numArg(0.05),
		numArg(100),
		numArg(2),
	})
	if !bad.IsError() || bad.Err != value.ErrNum {
		t.Fatalf("invalid ODDFPRICE = %#v, want #NUM!", bad)
	}
}

func TestOddBondsRegressions(t *testing.T) {
	ctx := Context{}

	// 1. Mid-month last_interest (2023-03-15) + EOM maturity (2024-02-29), basis=1 (Act/Act).
	// Regular quasi-coupons must follow last_interest (15th): [2023-03-15..2023-09-15] (184 days)
	// and [2023-09-15..2024-03-15] (182 days). Settlement 2023-10-15 (30 days into 2nd period),
	// maturity 2024-02-29 (167 days into 2nd period).
	// sumDC = 1 + 167/182, sumA = 1 + 30/182, sumDSC = 137/182.
	midP := fnOddLPrice(ctx, []Arg{
		dateArg(2023, 10, 15),
		dateArg(2024, 2, 29),
		dateArg(2023, 3, 15),
		numArg(0.06),
		numArg(0.05),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	sumDC := 1.0 + 167.0/182.0
	sumA := 1.0 + 30.0/182.0
	sumDSC := 137.0 / 182.0
	wantMidP := (100.0+3.0*sumDC)/(1.0+(0.05/2.0)*sumDSC) - 3.0*sumA
	if midP.Kind != value.KindNumber || math.Abs(midP.Num-wantMidP) > 1e-10 {
		t.Fatalf("ODDLPRICE mid-month last_interest + EOM maturity = %#v, want %.12f", midP, wantMidP)
	}

	// 2. Day-30 across February must not permanently drift to 28/29.
	// ODDLPRICE: last_interest=2023-08-30, settle=2024-09-15, maturity=2024-11-30, freq=2, basis=1.
	// Period 0: [2023-08-30..2024-02-29] (183d), Period 1: [2024-02-29..2024-08-30] (183d, NOT 2024-08-29!),
	// Period 2: [2024-08-30..2025-02-28] (182d).
	// In Period 2: settle 2024-09-15 is 16d after 2024-08-30; maturity 2024-11-30 is 92d after 2024-08-30; dsc=76d.
	day30OddL := fnOddLPrice(ctx, []Arg{
		dateArg(2024, 9, 15),
		dateArg(2024, 11, 30),
		dateArg(2023, 8, 30),
		numArg(0.06),
		numArg(0.05),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	lSumDC := 2.0 + 92.0/182.0
	lSumA := 2.0 + 16.0/182.0
	lSumDSC := 76.0 / 182.0
	wantDay30OddL := (100.0+3.0*lSumDC)/(1.0+(0.05/2.0)*lSumDSC) - 3.0*lSumA
	if day30OddL.Kind != value.KindNumber || math.Abs(day30OddL.Num-wantDay30OddL) > 1e-10 {
		t.Fatalf("ODDLPRICE day-30 across Feb = %#v, want %.12f", day30OddL, wantDay30OddL)
	}

	// ODDFPRICE day-30 across February: maturity=2025-08-30, first_coupon=2023-08-30,
	// issue=2022-07-30, settle=2022-09-30, freq=2, basis=1.
	// Stepping backward from 2025-08-30 goes 2025-02-28 -> 2024-08-30 -> 2024-02-29 -> 2023-08-30 (aligned!).
	day30OddF := fnOddFPrice(ctx, []Arg{
		dateArg(2022, 9, 30),
		dateArg(2025, 8, 30),
		dateArg(2022, 7, 30),
		dateArg(2023, 8, 30),
		numArg(0.06),
		numArg(0.05),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if day30OddF.Kind != value.KindNumber {
		t.Fatalf("ODDFPRICE day-30 across Feb = %#v, want valid number", day30OddF)
	}

	// 3. first_coupon == maturity must return #NUM!.
	eqP := fnOddFPrice(ctx, []Arg{
		dateArg(2023, 1, 15),
		dateArg(2024, 3, 1),
		dateArg(2022, 10, 15),
		dateArg(2024, 3, 1),
		numArg(0.05),
		numArg(0.05),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if !eqP.IsError() || eqP.Err != value.ErrNum {
		t.Fatalf("ODDFPRICE with first_coupon == maturity = %#v, want #NUM!", eqP)
	}
	eqY := fnOddFYield(ctx, []Arg{
		dateArg(2023, 1, 15),
		dateArg(2024, 3, 1),
		dateArg(2022, 10, 15),
		dateArg(2024, 3, 1),
		numArg(0.05),
		numArg(100),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if !eqY.IsError() || eqY.Err != value.ErrNum {
		t.Fatalf("ODDFYIELD with first_coupon == maturity = %#v, want #NUM!", eqY)
	}

	// 4. Unaligned first_coupon and maturity must return #NUM!.
	unalignedP := fnOddFPrice(ctx, []Arg{
		dateArg(2023, 1, 15),
		dateArg(2025, 3, 1),
		dateArg(2022, 10, 15),
		dateArg(2023, 8, 15), // not on Mar 1 / Sep 1 schedule
		numArg(0.05),
		numArg(0.05),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if !unalignedP.IsError() || unalignedP.Err != value.ErrNum {
		t.Fatalf("ODDFPRICE with unaligned first_coupon = %#v, want #NUM!", unalignedP)
	}
	unalignedY := fnOddFYield(ctx, []Arg{
		dateArg(2023, 1, 15),
		dateArg(2025, 3, 1),
		dateArg(2022, 10, 15),
		dateArg(2023, 8, 15),
		numArg(0.05),
		numArg(100),
		numArg(100),
		numArg(2),
		numArg(1),
	})
	if !unalignedY.IsError() || unalignedY.Err != value.ErrNum {
		t.Fatalf("ODDFYIELD with unaligned first_coupon = %#v, want #NUM!", unalignedY)
	}
}
