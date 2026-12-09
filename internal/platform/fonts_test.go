package platform

import (
	"slices"
	"testing"
)

func TestListSystemFontsIncludesOfficeAndSystemFonts(t *testing.T) {
	fonts := ListSystemFonts()
	if len(fonts) < len(OfficeBaseFonts) {
		t.Fatalf("expected at least %d fonts, got %d", len(OfficeBaseFonts), len(fonts))
	}
	for _, must := range []string{"Calibri", "Times New Roman", "Arial", "Verdana", "Tahoma", "Consolas"} {
		if !slices.Contains(fonts, must) {
			t.Errorf("missing expected Office font %q", must)
		}
	}
	for _, f := range fonts {
		if f == "" || f[0] == '.' {
			t.Errorf("hidden or empty font leaked into list: %q", f)
		}
	}
}
