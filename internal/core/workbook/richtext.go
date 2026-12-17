package workbook

import (
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
)

// RichTextRun is one formatted span inside a single cell's text. A nil Font means
// "inherit the cell style font", which is how plain segments inside rich text are stored.
type RichTextRun struct {
	Text string      `json:"text"`
	Font *style.Font `json:"font,omitempty"`
}

// RichText is the ordered run list composing one cell's displayed text.
type RichText []RichTextRun

// PlainText concatenates the run texts (what the cell value is stored as in the grid).
func (rt RichText) PlainText() string {
	if len(rt) == 0 {
		return ""
	}
	if len(rt) == 1 {
		return rt[0].Text
	}
	var b strings.Builder
	for _, run := range rt {
		b.WriteString(run.Text)
	}
	return b.String()
}

// Matches reports whether rt still renders exactly s. Runs are discarded when the cell
// text was edited, so stale formatting can never decorate a different value.
func (rt RichText) Matches(s string) bool {
	return len(rt) > 0 && rt.PlainText() == s
}

// Clone deep-copies runs and their fonts.
func (rt RichText) Clone() RichText {
	if len(rt) == 0 {
		return nil
	}
	out := make(RichText, len(rt))
	for i, run := range rt {
		out[i] = run
		if run.Font != nil {
			f := *run.Font
			out[i].Font = &f
		}
	}
	return out
}

// SetRichText stores rich runs for ref, lazily allocating the map on older sheets.
func (s *Sheet) SetRichText(ref coord.CellRef, runs RichText) {
	if len(runs) == 0 {
		delete(s.RichTexts, ref)
		return
	}
	if s.RichTexts == nil {
		s.RichTexts = make(map[coord.CellRef]RichText)
	}
	s.RichTexts[ref] = runs
}

// RichTextAt returns rich runs that still match the cell's current text, or nil.
func (s *Sheet) RichTextAt(ref coord.CellRef, text string) RichText {
	runs, ok := s.RichTexts[ref]
	if !ok || !runs.Matches(text) {
		return nil
	}
	return runs
}

func cloneRichTexts(src map[coord.CellRef]RichText) map[coord.CellRef]RichText {
	if src == nil {
		return make(map[coord.CellRef]RichText)
	}
	out := make(map[coord.CellRef]RichText, len(src))
	for ref, runs := range src {
		out[ref] = runs.Clone()
	}
	return out
}
