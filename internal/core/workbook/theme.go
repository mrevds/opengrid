package workbook

import "strings"

// Theme holds a workbook's Office-compatible theme (colors + heading/body fonts),
// persisted in xl/theme/theme1.xml.
type Theme struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Accents   []string `json:"accents"`   // 6 hex colors (#RRGGBB) matching OOXML accent1..accent6
	MajorFont string   `json:"majorFont"` // Heading font family
	MinorFont string   `json:"minorFont"` // Body / default cell font family
}

// DefaultTheme returns the standard Office theme.
func DefaultTheme() Theme {
	return PresetThemes[0].Clone()
}

// Clone returns a deep copy of the theme.
func (t Theme) Clone() Theme {
	out := t
	out.Accents = append([]string(nil), t.Accents...)
	return out
}

// Effective returns t if populated, otherwise DefaultTheme.
func (t Theme) Effective() Theme {
	if t.ID == "" && len(t.Accents) == 0 && t.MinorFont == "" {
		return DefaultTheme()
	}
	return t.Clone()
}

// PresetThemes lists the built-in workbook themes offered in Page Layout → Themes.
var PresetThemes = []Theme{
	{
		ID:        "office",
		Name:      "Стандартная (Office)",
		Accents:   []string{"#4472C4", "#ED7D31", "#A5A5A5", "#FFC000", "#5B9BD5", "#70AD47"},
		MajorFont: "Calibri Light",
		MinorFont: "Calibri",
	},
	{
		ID:        "facet",
		Name:      "Грань",
		Accents:   []string{"#90C226", "#54A021", "#E6B91E", "#E76618", "#C42F1A", "#918655"},
		MajorFont: "Trebuchet MS",
		MinorFont: "Trebuchet MS",
	},
	{
		ID:        "integral",
		Name:      "Интеграл",
		Accents:   []string{"#1CADE4", "#2683C6", "#27CED7", "#42BA97", "#3E8853", "#62A39F"},
		MajorFont: "Segoe UI",
		MinorFont: "Segoe UI",
	},
	{
		ID:        "ion",
		Name:      "Ион",
		Accents:   []string{"#B01513", "#EA6312", "#E6B729", "#6AAC90", "#54849A", "#9E5E9B"},
		MajorFont: "Century Gothic",
		MinorFont: "Century Gothic",
	},
	{
		ID:        "organic",
		Name:      "Органика",
		Accents:   []string{"#83992A", "#3C9770", "#44709D", "#A23C33", "#D97828", "#DEB340"},
		MajorFont: "Georgia",
		MinorFont: "Georgia",
	},
	{
		ID:        "retrospect",
		Name:      "Ретроспектива",
		Accents:   []string{"#E48312", "#BD582C", "#865640", "#9B8357", "#C2BC80", "#94A088"},
		MajorFont: "Calibri Light",
		MinorFont: "Calibri",
	},
	{
		ID:        "slate",
		Name:      "Грифель",
		Accents:   []string{"#4E5B6F", "#2787B5", "#60A7B3", "#A48D63", "#D6904B", "#C0504D"},
		MajorFont: "Georgia",
		MinorFont: "Calibri",
	},
}

// FindTheme looks up a preset theme by ID or name (case-insensitive).
func FindTheme(idOrName string) (Theme, bool) {
	key := strings.TrimSpace(idOrName)
	for _, t := range PresetThemes {
		if strings.EqualFold(t.ID, key) || strings.EqualFold(t.Name, key) {
			return t.Clone(), true
		}
	}
	return Theme{}, false
}
