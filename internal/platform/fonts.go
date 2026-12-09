package platform

import (
	"slices"
	"strings"
)

// OfficeBaseFonts lists standard Excel, Office, and Cyrillic-friendly fonts
// always shown at the top of the font selector for seamless .xlsx compatibility.
var OfficeBaseFonts = []string{
	"Calibri",
	"Aptos",
	"Arial",
	"Times New Roman",
	"Verdana",
	"Tahoma",
	"Georgia",
	"Cambria",
	"Trebuchet MS",
	"Segoe UI",
	"Consolas",
	"Courier New",
	"Helvetica Neue",
	"Inter",
	"Roboto",
	"PT Sans",
	"PT Serif",
	"Ubuntu",
	"Liberation Sans",
	"Liberation Serif",
	"DejaVu Sans",
	"DejaVu Serif",
	"Noto Sans",
	"JetBrains Mono",
}

// MergeAndSortFonts puts OfficeBaseFonts first, then appends all remaining
// unique OS-installed font families sorted alphabetically (excluding hidden "." fonts).
func MergeAndSortFonts(systemFonts []string) []string {
	seen := make(map[string]struct{}, len(OfficeBaseFonts)+len(systemFonts))
	out := make([]string, 0, len(OfficeBaseFonts)+len(systemFonts))

	for _, f := range OfficeBaseFonts {
		low := strings.ToLower(f)
		if _, dup := seen[low]; !dup {
			seen[low] = struct{}{}
			out = append(out, f)
		}
	}

	extras := make([]string, 0, len(systemFonts))
	for _, raw := range systemFonts {
		name := strings.TrimSpace(raw)
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		low := strings.ToLower(name)
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		extras = append(extras, name)
	}
	slices.SortFunc(extras, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return append(out, extras...)
}
