package analysis

import (
	"fmt"
	"strconv"
	"strings"

	"opengrid/internal/core/value"
)

// Data → Consolidate, Excel semantics: several source ranges are combined into one table.
// With TopRow / LeftCol the first row / column of each source holds labels and data is matched
// by label (case-insensitive, labels ordered by first appearance); without them data is matched
// by position. Only numbers take part in the calculation.

// ConsolidateRef points at a cell inside source Source (row and column relative to the range).
type ConsolidateRef struct {
	Source   int
	Row, Col int
}

// ConsolidateOptions selects the function and label usage.
type ConsolidateOptions struct {
	Func    string // SUM, AVERAGE, COUNT, MAX, MIN
	TopRow  bool
	LeftCol bool
}

// ConsolidateResult is the combined table without its label row/column.
type ConsolidateResult struct {
	RowLabels []string // set when LeftCol
	ColLabels []string // set when TopRow
	Values    [][]value.Value
	Contrib   [][][]ConsolidateRef // numeric source cells behind each value
}

// ConsolidateFuncs lists the supported functions.
var ConsolidateFuncs = []string{"SUM", "AVERAGE", "COUNT", "MAX", "MIN"}

type labelIndex struct {
	keys   map[string]int
	labels []string
}

func (l *labelIndex) id(key, label string) int {
	if i, ok := l.keys[key]; ok {
		return i
	}
	l.keys[key] = len(l.labels)
	l.labels = append(l.labels, label)
	return len(l.labels) - 1
}

// Consolidate combines sources (each a grid of cells, rows × columns).
func Consolidate(sources [][][]AdvFilterCell, opt ConsolidateOptions) (ConsolidateResult, error) {
	fn := strings.ToUpper(opt.Func)
	known := false
	for _, f := range ConsolidateFuncs {
		known = known || f == fn
	}
	if !known {
		return ConsolidateResult{}, fmt.Errorf("неизвестная функция консолидации %q", opt.Func)
	}
	if len(sources) == 0 {
		return ConsolidateResult{}, fmt.Errorf("добавьте хотя бы один диапазон")
	}
	rows := &labelIndex{keys: map[string]int{}}
	cols := &labelIndex{keys: map[string]int{}}
	type key struct{ r, c int }
	nums := map[key][]float64{}
	refs := map[key][]ConsolidateRef{}

	r0, c0 := 0, 0
	if opt.TopRow {
		r0 = 1
	}
	if opt.LeftCol {
		c0 = 1
	}
	for si, src := range sources {
		if len(src) <= r0 || len(src[0]) <= c0 {
			return ConsolidateResult{}, fmt.Errorf("диапазон %d слишком мал: нет данных кроме подписей", si+1)
		}
		colID := make([]int, len(src[0]))
		for c := c0; c < len(src[0]); c++ {
			colID[c] = -1
			if opt.TopRow {
				label := strings.TrimSpace(src[0][c].Text)
				if label == "" {
					continue
				}
				colID[c] = cols.id(strings.ToLower(label), label)
			} else {
				colID[c] = cols.id(strconv.Itoa(c-c0), "")
			}
		}
		for r := r0; r < len(src); r++ {
			var rowID int
			if opt.LeftCol {
				label := strings.TrimSpace(src[r][0].Text)
				if label == "" {
					continue
				}
				rowID = rows.id(strings.ToLower(label), label)
			} else {
				rowID = rows.id(strconv.Itoa(r-r0), "")
			}
			for c := c0; c < len(src[r]); c++ {
				if colID[c] < 0 || src[r][c].Value.Kind != value.KindNumber {
					continue
				}
				k := key{rowID, colID[c]}
				nums[k] = append(nums[k], src[r][c].Value.Num)
				refs[k] = append(refs[k], ConsolidateRef{Source: si, Row: r, Col: c})
			}
		}
	}

	res := ConsolidateResult{
		Values:  make([][]value.Value, len(rows.labels)),
		Contrib: make([][][]ConsolidateRef, len(rows.labels)),
	}
	if opt.LeftCol {
		res.RowLabels = rows.labels
	}
	if opt.TopRow {
		res.ColLabels = cols.labels
	}
	for r := range rows.labels {
		res.Values[r] = make([]value.Value, len(cols.labels))
		res.Contrib[r] = make([][]ConsolidateRef, len(cols.labels))
		for c := range cols.labels {
			xs := nums[key{r, c}]
			res.Contrib[r][c] = refs[key{r, c}]
			if len(xs) == 0 {
				res.Values[r][c] = value.Empty()
				continue
			}
			res.Values[r][c] = value.Number(aggregate(fn, xs))
		}
	}
	return res, nil
}

func aggregate(fn string, xs []float64) float64 {
	switch fn {
	case "COUNT":
		return float64(len(xs))
	case "MAX", "MIN":
		m := xs[0]
		for _, x := range xs[1:] {
			if (fn == "MAX" && x > m) || (fn == "MIN" && x < m) {
				m = x
			}
		}
		return m
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	if fn == "AVERAGE" {
		return sum / float64(len(xs))
	}
	return sum
}
