package analysis

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/ast"
	"opengrid/internal/core/formula/eval"
	"opengrid/internal/core/formula/parser"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// CFRuleKind aliases workbook.CFRuleKind.
type CFRuleKind = workbook.CFRuleKind

// CFRule aliases workbook.CFRule.
type CFRule = workbook.CFRule

// Re-exported conditional formatting rule kinds.
const (
	CFGreater    = workbook.CFGreater
	CFLess       = workbook.CFLess
	CFBetween    = workbook.CFBetween
	CFEqual      = workbook.CFEqual
	CFContains   = workbook.CFContains
	CFDuplicates = workbook.CFDuplicates
	CFColorScale = workbook.CFColorScale
	CFDataBar    = workbook.CFDataBar
	CFFormula    = workbook.CFFormula
	CFIconSet    = workbook.CFIconSet
)

// CFOverlay holds computed visual overrides for one cell in a viewport.
type CFOverlay struct {
	BgColor      string  `json:"bg,omitempty"`
	TextColor    string  `json:"fg,omitempty"`
	DataBarPct   float64 `json:"barPct,omitempty"` // 0..1
	DataBarColor string  `json:"barColor,omitempty"`
	Icon         string  `json:"icon,omitempty"` // "up", "mid", "down"
}

// EvaluateCFForViewport computes conditional formatting overlays only for cells inside viewport.
func EvaluateCFForViewport(sh *workbook.Sheet, rules []CFRule, viewport coord.RangeRef) map[coord.CellRef]CFOverlay {
	return EvaluateCFForViewportWithWorkbook(nil, sh, rules, viewport)
}

// EvaluateCFForViewportWithWorkbook computes CF overlays including formula-based rules and icon sets.
func EvaluateCFForViewportWithWorkbook(wb *workbook.Workbook, sh *workbook.Sheet, rules []CFRule, viewport coord.RangeRef) map[coord.CellRef]CFOverlay {
	if len(rules) == 0 {
		return nil
	}
	vp := viewport.Normalize()
	out := make(map[coord.CellRef]CFOverlay)

	for _, rule := range rules {
		rg := rule.Range.Normalize()
		if !rg.Intersects(vp) {
			continue
		}

		switch rule.Kind {
		case CFColorScale, CFDataBar, CFIconSet:
			minV, maxV, hasNum := rangeMinMax(sh, rg)
			if !hasNum {
				continue
			}
			span := maxV - minV
			inter := intersectRange(rg, vp)
			sh.Grid.RangeRect(inter, func(ref coord.CellRef, rec storage.CellRecord) bool {
				v := sh.Grid.RecordToValue(rec)
				if v.Kind != value.KindNumber {
					return true
				}
				t := 0.5
				if span > 0 {
					t = clamp01((v.Num - minV) / span)
				}
				ov := out[ref]
				switch rule.Kind {
				case CFColorScale:
					minC := fallbackColor(rule.MinColor, "#FCA5A5")
					midC := fallbackColor(rule.MidColor, "#FEF08A")
					maxC := fallbackColor(rule.MaxColor, "#86EFAC")
					ov.BgColor = interpolate3Hex(minC, midC, maxC, t)
				case CFDataBar:
					ov.DataBarPct = math.Max(0.03, t)
					ov.DataBarColor = fallbackColor(rule.BarColor, "#60A5FA")
				case CFIconSet:
					switch {
					case t >= 0.67:
						ov.Icon = "up"
					case t >= 0.33:
						ov.Icon = "mid"
					default:
						ov.Icon = "down"
					}
				}
				out[ref] = ov
				return true
			})

		case CFFormula:
			if wb == nil || strings.TrimSpace(rule.Text) == "" {
				continue
			}
			parsed, err := parser.Parse(rule.Text)
			if err != nil {
				continue
			}
			evaluator := eval.New(nil)
			inter := intersectRange(rg, vp)
			for r := inter.Start.Row; r <= inter.End.Row; r++ {
				for c := inter.Start.Col; c <= inter.End.Col; c++ {
					ref := coord.CellRef{Row: r, Col: c}
					shifted := ast.ShiftRefs(parsed, r-rg.Start.Row, c-rg.Start.Col)
					res := evaluator.Eval(wb, sh.ID, ref, shifted)
					truthy := (res.Kind == value.KindBool && res.Bool) || (res.Kind == value.KindNumber && res.Num != 0)
					if truthy {
						ov := out[ref]
						ov.BgColor = fallbackColor(rule.BgColor, "#DCFCE7")
						ov.TextColor = fallbackColor(rule.TextColor, "#166534")
						out[ref] = ov
					}
				}
			}

		case CFDuplicates:
			counts := make(map[string]int)
			sh.Grid.RangeRect(rg, func(_ coord.CellRef, rec storage.CellRecord) bool {
				v := sh.Grid.RecordToValue(rec)
				if !v.IsEmpty() {
					counts[strings.ToLower(v.DisplayString())]++
				}
				return true
			})
			inter := intersectRange(rg, vp)
			sh.Grid.RangeRect(inter, func(ref coord.CellRef, rec storage.CellRecord) bool {
				v := sh.Grid.RecordToValue(rec)
				if v.IsEmpty() {
					return true
				}
				if counts[strings.ToLower(v.DisplayString())] > 1 {
					ov := out[ref]
					ov.BgColor = fallbackColor(rule.BgColor, "#FEE2E2")
					ov.TextColor = fallbackColor(rule.TextColor, "#991B1B")
					out[ref] = ov
				}
				return true
			})

		default:
			inter := intersectRange(rg, vp)
			sh.Grid.RangeRect(inter, func(ref coord.CellRef, rec storage.CellRecord) bool {
				v := sh.Grid.RecordToValue(rec)
				if matchesSimpleCFRule(v, rule) {
					ov := out[ref]
					if rule.BgColor != "" {
						ov.BgColor = rule.BgColor
					}
					if rule.TextColor != "" {
						ov.TextColor = rule.TextColor
					}
					out[ref] = ov
				}
				return true
			})
		}
	}

	if len(out) == 0 {
		return nil
	}
	return out
}

func matchesSimpleCFRule(v value.Value, rule CFRule) bool {
	switch rule.Kind {
	case CFGreater:
		return v.Kind == value.KindNumber && v.Num > rule.Val1
	case CFLess:
		return v.Kind == value.KindNumber && v.Num < rule.Val1
	case CFBetween:
		lo, hi := rule.Val1, rule.Val2
		if lo > hi {
			lo, hi = hi, lo
		}
		return v.Kind == value.KindNumber && v.Num >= lo && v.Num <= hi
	case CFEqual:
		if rule.Text != "" {
			return strings.EqualFold(v.DisplayString(), rule.Text)
		}
		return v.Kind == value.KindNumber && v.Num == rule.Val1
	case CFContains:
		return rule.Text != "" && strings.Contains(strings.ToLower(v.DisplayString()), strings.ToLower(rule.Text))
	default:
		return false
	}
}

func rangeMinMax(sh *workbook.Sheet, rg coord.RangeRef) (float64, float64, bool) {
	minV, maxV := math.Inf(1), math.Inf(-1)
	has := false
	sh.Grid.RangeRect(rg, func(_ coord.CellRef, rec storage.CellRecord) bool {
		if rec.Kind == value.KindNumber {
			if rec.Num < minV {
				minV = rec.Num
			}
			if rec.Num > maxV {
				maxV = rec.Num
			}
			has = true
		}
		return true
	})
	return minV, maxV, has
}

func intersectRange(a, b coord.RangeRef) coord.RangeRef {
	return coord.RangeRef{
		Start: coord.CellRef{Row: max(a.Start.Row, b.Start.Row), Col: max(a.Start.Col, b.Start.Col)},
		End:   coord.CellRef{Row: min(a.End.Row, b.End.Row), Col: min(a.End.Col, b.End.Col)},
	}
}

func clamp01(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

func fallbackColor(c, def string) string {
	if strings.TrimSpace(c) == "" {
		return def
	}
	return c
}

func parseHexRGB(hex string) (uint8, uint8, uint8) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return 200, 200, 200
	}
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return uint8(r), uint8(g), uint8(b)
}

func interpolate3Hex(c1, c2, c3 string, t float64) string {
	var r1, g1, b1, r2, g2, b2 uint8
	var localT float64
	if t <= 0.5 {
		r1, g1, b1 = parseHexRGB(c1)
		r2, g2, b2 = parseHexRGB(c2)
		localT = t * 2
	} else {
		r1, g1, b1 = parseHexRGB(c2)
		r2, g2, b2 = parseHexRGB(c3)
		localT = (t - 0.5) * 2
	}
	lerp := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*localT))
	}
	return fmt.Sprintf("#%02X%02X%02X", lerp(r1, r2), lerp(g1, g2), lerp(b1, b2))
}
