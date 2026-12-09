package xlsxio

import (
	"strings"

	"github.com/xuri/excelize/v2"
)

// officeThemePalette holds the standard Microsoft Office 2013-2024 theme color slots (0..9).
var officeThemePalette = [10]string{
	"FFFFFF", // 0: lt1 (Background 1)
	"000000", // 1: dk1 (Text 1)
	"E7E6E6", // 2: lt2 (Background 2)
	"44546A", // 3: dk2 (Text 2)
	"4472C4", // 4: accent1
	"ED7D31", // 5: accent2
	"A5A5A5", // 6: accent3
	"FFC000", // 7: accent4
	"5B9BD5", // 8: accent5
	"70AD47", // 9: accent6
}

// legacyIndexedPalette holds standard BIFF8/OOXML indexed colors (0..63).
var legacyIndexedPalette = [64]string{
	"000000", "FFFFFF", "FF0000", "00FF00", "0000FF", "FFFF00", "FF00FF", "00FFFF",
	"000000", "FFFFFF", "FF0000", "00FF00", "0000FF", "FFFF00", "FF00FF", "00FFFF",
	"800000", "008000", "000080", "808000", "800080", "008080", "C0C0C0", "808080",
	"9999FF", "993366", "FFFFCC", "CCFFFF", "660066", "FF8080", "0066CC", "CCCCFF",
	"000080", "FF00FF", "FFFF00", "00FFFF", "800080", "800000", "008080", "0000FF",
	"00CCFF", "CCFFFF", "CCFFCC", "FFFF99", "99CCFF", "FF99CC", "CC99FF", "FFCC99",
	"3366FF", "33CCCC", "99CC00", "FFCC00", "FF9900", "FF6600", "666699", "969696",
	"003366", "339966", "003300", "333300", "993300", "993366", "333399", "333333",
}

// resolveFontColor resolves explicit RGB, Office Theme (+Tint), or Indexed color from an excelize.Font.
func resolveFontColor(fn *excelize.Font) string {
	if fn == nil {
		return ""
	}
	if hex := normalizeHexColor(fn.Color); hex != "" {
		return hex
	}
	if fn.ColorTheme != nil {
		idx := *fn.ColorTheme
		if idx >= 0 && idx < len(officeThemePalette) {
			base := officeThemePalette[idx]
			tinted := excelize.ThemeColor(base, fn.ColorTint)
			return normalizeHexColor(tinted)
		}
	}
	if fn.ColorIndexed > 0 && fn.ColorIndexed < len(legacyIndexedPalette) {
		return "#" + legacyIndexedPalette[fn.ColorIndexed]
	}
	return ""
}

// resolveFillColor resolves pattern fill color (falling back to indexed or theme-like hex values).
func resolveFillColor(fill excelize.Fill) string {
	if len(fill.Color) == 0 {
		return ""
	}
	for _, raw := range fill.Color {
		if hex := normalizeHexColor(raw); hex != "" {
			return hex
		}
	}
	return ""
}

func mimeForExt(ext string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "svg":
		return "image/svg+xml"
	case "webp":
		return "image/webp"
	default:
		return "image/png"
	}
}
