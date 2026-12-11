package funcs

import (
	"strings"
	"testing"
)

// Excel writes functions added in 2010 or later with an _xlfn. prefix; without it Excel shows #NAME?.
// Every dotted English name must be in xlfnFuncs, except ERROR.TYPE (pre-2010) and the three functions
// that ISO/IEC 29500 itself defines, which are written without a prefix.
func TestXLFNPrefixCoverage(t *testing.T) {
	unprefixed := map[string]bool{"ERROR.TYPE": true, "ISO.CEILING": true, "NETWORKDAYS.INTL": true, "WORKDAY.INTL": true}
	for _, n := range NewDefaultRegistry().Names() {
		if !strings.Contains(n, ".") || unprefixed[n] || strings.ContainsAny(n, "АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ") {
			continue
		}
		if ToXLSXFuncName(n) != "_xlfn."+n {
			t.Errorf("%s is written to .xlsx as %q, want _xlfn.%s", n, ToXLSXFuncName(n), n)
		}
	}
	for _, n := range []string{"SUM", "VLOOKUP", "NORMSDIST", "ERROR.TYPE", "WORKDAY.INTL"} {
		if got := ToXLSXFuncName(n); got != n {
			t.Errorf("%s must stay unprefixed, got %q", n, got)
		}
	}
}
