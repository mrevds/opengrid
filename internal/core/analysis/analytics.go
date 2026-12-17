package analysis

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"opengrid/internal/core/value"
)

// ---------- Column profile ----------

// ValueCount is one of the most frequent values of a column.
type ValueCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// HistBin is one bar of a numeric distribution.
type HistBin struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Count int     `json:"count"`
}

// ColumnStats summarises one column: types, gaps, uniqueness and the numeric distribution.
type ColumnStats struct {
	Rows          int          `json:"rows"`
	Empty         int          `json:"empty"`
	Numbers       int          `json:"numbers"`
	Text          int          `json:"text"`
	Bools         int          `json:"bools"`
	Errors        int          `json:"errors"`
	NumbersAsText int          `json:"numbersAsText"`
	Unique        int          `json:"unique"`
	Duplicates    int          `json:"duplicates"` // filled cells minus unique values
	Min           float64      `json:"min"`
	Max           float64      `json:"max"`
	Mean          float64      `json:"mean"`
	Median        float64      `json:"median"`
	StdDev        float64      `json:"stdDev"`
	Q1            float64      `json:"q1"`
	Q3            float64      `json:"q3"`
	Outliers      int          `json:"outliers"`
	OutlierSample []float64    `json:"outlierSample"`
	MinLen        int          `json:"minLen"`
	MaxLen        int          `json:"maxLen"`
	Top           []ValueCount `json:"top"`
	Histogram     []HistBin    `json:"histogram"`
	Kind          string       `json:"kind"` // Numbers | Text | Booleans | Mixed | Empty
}

// ProfileColumnStats computes a ColumnStats. Outliers use Tukey's fences (1.5 × IQR).
func ProfileColumnStats(vals []value.Value) ColumnStats {
	p := ColumnStats{Rows: len(vals)}
	counts := map[string]int{}
	var order []string
	var nums []float64
	p.MinLen = -1
	for _, v := range vals {
		if v.IsEmpty() || (v.Kind == value.KindString && strings.TrimSpace(v.Str) == "") {
			p.Empty++
			continue
		}
		switch v.Kind {
		case value.KindNumber:
			p.Numbers++
			nums = append(nums, v.Num)
		case value.KindBool:
			p.Bools++
		case value.KindError:
			p.Errors++
		default:
			p.Text++
			if _, ok := ParseTextNumberCandidate(v.Str); ok {
				p.NumbersAsText++
			}
			n := len([]rune(v.Str))
			if p.MinLen < 0 || n < p.MinLen {
				p.MinLen = n
			}
			p.MaxLen = max(p.MaxLen, n)
		}
		s := v.DisplayString()
		if counts[s] == 0 {
			order = append(order, s)
		}
		counts[s]++
	}
	if p.MinLen < 0 {
		p.MinLen = 0
	}
	filled := p.Rows - p.Empty
	p.Unique = len(counts)
	p.Duplicates = filled - p.Unique

	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	for _, s := range order[:min(5, len(order))] {
		if counts[s] < 2 && len(p.Top) > 0 {
			break
		}
		p.Top = append(p.Top, ValueCount{Value: s, Count: counts[s]})
	}

	switch {
	case filled == 0:
		p.Kind = "Empty"
	case p.Numbers == filled:
		p.Kind = "Numbers"
	case p.Text == filled:
		p.Kind = "Text"
	case p.Bools == filled:
		p.Kind = "Booleans"
	default:
		p.Kind = "Mixed"
	}

	if len(nums) == 0 {
		return p
	}
	sort.Float64s(nums)
	p.Min, p.Max = nums[0], nums[len(nums)-1]
	sum := 0.0
	for _, x := range nums {
		sum += x
	}
	p.Mean = sum / float64(len(nums))
	if len(nums) > 1 {
		ss := 0.0
		for _, x := range nums {
			ss += (x - p.Mean) * (x - p.Mean)
		}
		p.StdDev = math.Sqrt(ss / float64(len(nums)-1))
	}
	p.Median = quantile(nums, 0.5)
	p.Q1, p.Q3 = quantile(nums, 0.25), quantile(nums, 0.75)
	iqr := p.Q3 - p.Q1
	lo, hi := p.Q1-1.5*iqr, p.Q3+1.5*iqr
	for _, x := range nums {
		if x < lo || x > hi {
			p.Outliers++
			if len(p.OutlierSample) < 10 {
				p.OutlierSample = append(p.OutlierSample, x)
			}
		}
	}
	p.Histogram = histogram(nums, 10)
	return p
}

// quantile uses linear interpolation between closest ranks, as QUARTILE.INC / PERCENTILE.INC.
func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := q * float64(len(sorted)-1)
	i := int(math.Floor(pos))
	if i >= len(sorted)-1 {
		return sorted[len(sorted)-1]
	}
	return sorted[i] + (pos-float64(i))*(sorted[i+1]-sorted[i])
}

func histogram(sorted []float64, bins int) []HistBin {
	lo, hi := sorted[0], sorted[len(sorted)-1]
	if lo == hi {
		return []HistBin{{From: lo, To: hi, Count: len(sorted)}}
	}
	bins = min(bins, len(sorted))
	w := (hi - lo) / float64(bins)
	out := make([]HistBin, bins)
	for i := range out {
		out[i] = HistBin{From: lo + float64(i)*w, To: lo + float64(i+1)*w}
	}
	for _, x := range sorted {
		i := int((x - lo) / w)
		if i >= bins {
			i = bins - 1
		}
		out[i].Count++
	}
	return out
}

// ---------- Split by regular expression ----------

// Regex split modes.
const (
	RegexSplitDelimiter = "split"   // the pattern is a separator
	RegexSplitExtract   = "extract" // capture groups (or whole matches) become columns
)

// RegexSplit splits every text into parts. It returns the parts per input and the widest row.
func RegexSplit(texts []string, pattern, mode string) ([][]string, int, error) {
	if pattern == "" {
		return nil, 0, fmt.Errorf("enter a pattern")
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid regular expression: %w", err)
	}
	out := make([][]string, len(texts))
	widest := 0
	for i, s := range texts {
		if s == "" {
			continue
		}
		var parts []string
		switch mode {
		case RegexSplitExtract:
			if re.NumSubexp() > 0 {
				if m := re.FindStringSubmatch(s); m != nil {
					parts = m[1:]
				}
			} else {
				parts = re.FindAllString(s, 64)
			}
		default:
			parts = re.Split(s, 65)
			if len(parts) == 1 {
				parts = nil // no separator: leave the row as it is
			}
		}
		for j := range parts {
			parts[j] = strings.TrimSpace(parts[j])
		}
		out[i] = parts
		widest = max(widest, len(parts))
	}
	if widest > 64 {
		return nil, 0, fmt.Errorf("more than 64 output columns — refine the pattern")
	}
	return out, widest, nil
}

// ---------- Linear regression (Analysis ToolPak) ----------

// Regression is an ordinary least squares fit y = b0 + b1·x1 + … + bk·xk.
type Regression struct {
	N       int       // observations used
	K       int       // regressors (without the intercept)
	Coef    []float64 // b0..bk
	StdErr  []float64
	TStat   []float64
	R2      float64
	AdjR2   float64
	MultR   float64
	SE      float64 // standard error of the estimate
	SSReg   float64
	SSRes   float64
	F       float64
	Skipped int // rows dropped because y or some x is not a number
}

// LinearRegression fits y on the columns of xs (xs[i] is the i-th observation).
func LinearRegression(y []value.Value, xs [][]value.Value) (Regression, error) {
	if len(y) != len(xs) {
		return Regression{}, fmt.Errorf("ranges Y and X must have the same number of rows")
	}
	if len(xs) == 0 || len(xs[0]) == 0 {
		return Regression{}, fmt.Errorf("no data")
	}
	k := len(xs[0])
	if k > 16 {
		return Regression{}, fmt.Errorf("at most 16 X columns supported")
	}
	var ys []float64
	var rows [][]float64
	skipped := 0
	for i := range y {
		if y[i].Kind != value.KindNumber {
			skipped++
			continue
		}
		row := make([]float64, k+1)
		row[0] = 1
		ok := true
		for j := range k {
			if xs[i][j].Kind != value.KindNumber {
				ok = false
				break
			}
			row[j+1] = xs[i][j].Num
		}
		if !ok {
			skipped++
			continue
		}
		ys = append(ys, y[i].Num)
		rows = append(rows, row)
	}
	n, p := len(ys), k+1
	if n <= p {
		return Regression{}, fmt.Errorf("too few observations: need more than %d numeric rows", p)
	}
	// Normal equations: (XᵀX) b = Xᵀy.
	xtx := make([][]float64, p)
	xty := make([]float64, p)
	for a := range p {
		xtx[a] = make([]float64, p)
		for i := range n {
			xty[a] += rows[i][a] * ys[i]
			for b := range p {
				xtx[a][b] += rows[i][a] * rows[i][b]
			}
		}
	}
	inv, ok := invert(xtx)
	if !ok {
		return Regression{}, fmt.Errorf("columns of X are linearly dependent — remove duplicate columns")
	}
	r := Regression{N: n, K: k, Skipped: skipped, Coef: make([]float64, p)}
	for a := range p {
		for b := range p {
			r.Coef[a] += inv[a][b] * xty[b]
		}
	}
	mean := 0.0
	for _, v := range ys {
		mean += v
	}
	mean /= float64(n)
	for i := range n {
		fit := 0.0
		for a := range p {
			fit += r.Coef[a] * rows[i][a]
		}
		r.SSRes += (ys[i] - fit) * (ys[i] - fit)
		r.SSReg += (fit - mean) * (fit - mean)
	}
	sst := r.SSReg + r.SSRes
	dfRes := float64(n - p)
	if sst > 0 {
		r.R2 = r.SSReg / sst
	}
	r.MultR = math.Sqrt(r.R2)
	r.AdjR2 = 1 - (1-r.R2)*float64(n-1)/dfRes
	mse := r.SSRes / dfRes
	r.SE = math.Sqrt(mse)
	if mse > 0 {
		r.F = (r.SSReg / float64(k)) / mse
	} else {
		r.F = math.Inf(1)
	}
	r.StdErr = make([]float64, p)
	r.TStat = make([]float64, p)
	for a := range p {
		r.StdErr[a] = math.Sqrt(math.Max(0, mse*inv[a][a]))
		if r.StdErr[a] > 0 {
			r.TStat[a] = r.Coef[a] / r.StdErr[a]
		}
	}
	return r, nil
}

// invert returns the inverse of a square matrix by Gauss–Jordan with partial pivoting.
func invert(m [][]float64) ([][]float64, bool) {
	n := len(m)
	a := make([][]float64, n)
	scale := 0.0
	for i := range n {
		a[i] = make([]float64, 2*n)
		copy(a[i], m[i])
		a[i][n+i] = 1
		for j := range n {
			scale = math.Max(scale, math.Abs(m[i][j]))
		}
	}
	eps := 1e-12 * math.Max(scale, 1)
	for c := range n {
		piv := c
		for r := c + 1; r < n; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[piv][c]) {
				piv = r
			}
		}
		if math.Abs(a[piv][c]) < eps {
			return nil, false
		}
		a[c], a[piv] = a[piv], a[c]
		d := a[c][c]
		for j := range 2 * n {
			a[c][j] /= d
		}
		for r := range n {
			if r == c || a[r][c] == 0 {
				continue
			}
			f := a[r][c]
			for j := range 2 * n {
				a[r][j] -= f * a[c][j]
			}
		}
	}
	out := make([][]float64, n)
	for i := range n {
		out[i] = a[i][n:]
	}
	return out, true
}
