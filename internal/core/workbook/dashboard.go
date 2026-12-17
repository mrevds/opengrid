package workbook

// KPICardSpec defines one KPI card widget pinned on a Dashboard sheet.
type KPICardSpec struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	ValueRef       string  `json:"valueRef"`                 // e.g. "Sales!B10" or "B10"
	PrevRef        string  `json:"prevRef,omitempty"`        // optional comparison cell for % change
	SparklineRange string  `json:"sparklineRange,omitempty"` // e.g. "Sales!B2:B10"
	NumFmt         string  `json:"numFmt,omitempty"`
	X              float64 `json:"x"`
	Y              float64 `json:"y"`
	Width          float64 `json:"width"`
	Height         float64 `json:"height"`
	Accent         string  `json:"accent,omitempty"`
}

// CloneKPICards returns a shallow-safe copy of KPICardSpec slice.
func CloneKPICards(src []KPICardSpec) []KPICardSpec {
	if len(src) == 0 {
		return nil
	}
	out := make([]KPICardSpec, len(src))
	copy(out, src)
	return out
}
