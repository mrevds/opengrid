package value

import (
	"math"
	"strconv"
	"strings"
)

// EqualNumbers compares two floats using Excel's 15-significant-digit tolerance
// so floating-point artifacts like 0.1+0.2=0.3 evaluate to true.
func EqualNumbers(a, b float64) bool {
	if a == b {
		return true
	}
	diff := math.Abs(a - b)
	scale := math.Max(math.Abs(a), math.Abs(b))
	if scale == 0 {
		return diff <= 1e-15
	}
	return diff <= scale*1e-14
}

// ExcelRound rounds x to digits decimal places using Excel's 15-significant-digit
// decimal representation and half-away-from-zero semantics:
//   - ExcelRound(1.005, 2) == 1.01
//   - ExcelRound(2.5, 0) == 3
//   - ExcelRound(-2.5, 0) == -3
//   - ExcelRound(1250, -2) == 1300
func ExcelRound(x float64, digits int) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 {
		return x
	}
	neg := x < 0
	absX := math.Abs(x)

	// Normalize to 15 significant decimal digits (Excel's internal display/rounding precision)
	// so binary float artifacts like 1.00499999999999989 become exact "1.00500000000000e+00".
	sci := strconv.FormatFloat(absX, 'e', 14, 64)
	mantStr, expStr, ok := strings.Cut(sci, "e")
	if !ok {
		return x
	}
	exp, err := strconv.Atoi(expStr)
	if err != nil {
		return x
	}
	// Strip the decimal point from mantissa: "d.dddddddddddddd" -> 15 digits with value = d * 10^(exp-14)
	decDigits := make([]byte, 0, len(mantStr))
	for i := 0; i < len(mantStr); i++ {
		if mantStr[i] >= '0' && mantStr[i] <= '9' {
			decDigits = append(decDigits, mantStr[i]-'0')
		}
	}
	// Position of the digit to keep: keepCount = exp + 1 + digits.
	// Example: 1.005 -> decDigits="100500000000000", exp=0.
	// With digits=2: keepCount = 0 + 1 + 2 = 3 ("100"), next digit is decDigits[3] = 5 -> round up to "101" * 10^-2 = 1.01!
	keepCount := exp + 1 + digits
	if keepCount < 0 {
		return 0
	}
	if keepCount >= len(decDigits) {
		return x
	}

	carry := 0
	if decDigits[keepCount] >= 5 {
		carry = 1
	}
	if keepCount == 0 {
		if carry == 0 {
			return 0
		}
		res := math.Pow10(-digits)
		if neg {
			return -res
		}
		return res
	}

	kept := make([]byte, keepCount)
	copy(kept, decDigits[:keepCount])
	for i := keepCount - 1; i >= 0 && carry > 0; i-- {
		sum := int(kept[i]) + carry
		if sum >= 10 {
			kept[i] = byte(sum - 10)
			carry = 1
		} else {
			kept[i] = byte(sum)
			carry = 0
		}
	}

	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	if carry > 0 {
		b.WriteByte('1')
	}
	for _, d := range kept {
		b.WriteByte('0' + d)
	}
	if digits != 0 {
		b.WriteByte('e')
		b.WriteString(strconv.Itoa(-digits))
	}
	res, err := strconv.ParseFloat(b.String(), 64)
	if err != nil {
		return x
	}
	if res == 0 {
		return 0
	}
	return res
}
