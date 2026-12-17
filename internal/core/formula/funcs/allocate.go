package funcs

import (
	"math"
	"sort"

	"opengrid/internal/core/value"
)

func registerAllocate(r *Registry) {
	r.RegisterArray("ALLOCATE", fnAllocate)
}

// fnAllocate implements ALLOCATE(amount, weights, [precision]).
// It allocates amount proportionally to weights using the largest-remainder (Hamilton) method
// so the rounded cells sum to round(amount, precision) exactly.
func fnAllocate(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if len(args) < 2 || len(args) > 3 {
		return Matrix{}, value.ErrValue
	}
	amount, ec := ToNumber(args[0].AsScalar())
	if ec != value.ErrNone {
		return Matrix{}, ec
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return Matrix{}, value.ErrNum
	}

	wm := argToMatrix(args[1])
	n := len(wm.Data)
	if wm.Rows <= 0 || wm.Cols <= 0 || n == 0 {
		return Matrix{}, value.ErrValue
	}

	weights := make([]float64, n)
	totalWeight := 0.0
	for i, v := range wm.Data {
		if v.IsError() {
			return Matrix{}, v.Err
		}
		w, wErr := ToNumber(v)
		if wErr != value.ErrNone {
			return Matrix{}, wErr
		}
		if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
			return Matrix{}, value.ErrNum
		}
		weights[i] = w
		totalWeight += w
	}
	if totalWeight <= 0 || math.IsNaN(totalWeight) || math.IsInf(totalWeight, 0) {
		return Matrix{}, value.ErrNum
	}

	prec := 2
	if len(args) >= 3 && !args[2].Omitted {
		pv := args[2].AsScalar()
		if pv.IsError() {
			return Matrix{}, pv.Err
		}
		if !pv.IsEmpty() {
			p, pErr := ToNumber(pv)
			if pErr != value.ErrNone {
				return Matrix{}, pErr
			}
			if math.IsNaN(p) || math.IsInf(p, 0) {
				return Matrix{}, value.ErrNum
			}
			prec = int(math.Trunc(p))
		}
	}
	if prec < -12 || prec > 12 {
		return Matrix{}, value.ErrNum
	}

	scale := math.Pow10(prec)
	absAmount := math.Abs(amount)
	scaledTotal := absAmount * scale
	if math.IsNaN(scaledTotal) || math.IsInf(scaledTotal, 0) || scaledTotal >= 1e15 {
		return Matrix{}, value.ErrNum
	}
	totalUnits := int64(math.Round(scaledTotal))

	out := make([]value.Value, n)
	if totalUnits == 0 {
		for i := range out {
			out[i] = value.Number(0)
		}
		return Matrix{Rows: wm.Rows, Cols: wm.Cols, Data: out}, value.ErrNone
	}

	sign := 1.0
	if amount < 0 {
		sign = -1.0
	}

	floorUnits := make([]int64, n)
	rems := make([]float64, n)
	positiveIdx := make([]int, 0, n)
	var sumFloors int64
	for i, w := range weights {
		if w == 0 {
			continue
		}
		exact := float64(totalUnits) * (w / totalWeight)
		fl := math.Floor(exact)
		u := int64(fl)
		floorUnits[i] = u
		rems[i] = exact - fl
		sumFloors += u
		positiveIdx = append(positiveIdx, i)
	}

	// Distribute any remaining minor units to the entries with the largest remainders.
	if sumFloors < totalUnits {
		deficit := totalUnits - sumFloors
		sort.Slice(positiveIdx, func(a, b int) bool {
			ia, ib := positiveIdx[a], positiveIdx[b]
			if rems[ia] != rems[ib] {
				return rems[ia] > rems[ib]
			}
			return ia < ib
		})
		for k := int64(0); k < deficit; k++ {
			floorUnits[positiveIdx[int(k)%len(positiveIdx)]]++
		}
	} else if sumFloors > totalUnits {
		// Guard against rare floating-point overshoot across an integer boundary.
		excess := sumFloors - totalUnits
		nonZero := make([]int, 0, len(positiveIdx))
		for _, idx := range positiveIdx {
			if floorUnits[idx] > 0 {
				nonZero = append(nonZero, idx)
			}
		}
		sort.Slice(nonZero, func(a, b int) bool {
			ia, ib := nonZero[a], nonZero[b]
			if rems[ia] != rems[ib] {
				return rems[ia] < rems[ib]
			}
			return ia > ib
		})
		for k := int64(0); k < excess && len(nonZero) > 0; k++ {
			idx := nonZero[int(k)%len(nonZero)]
			if floorUnits[idx] > 0 {
				floorUnits[idx]--
			}
		}
	}

	invStep := math.Pow10(-prec)
	for i, u := range floorUnits {
		if u == 0 {
			out[i] = value.Number(0)
			continue
		}
		if prec >= 0 {
			out[i] = value.Number(sign * float64(u) / scale)
		} else {
			out[i] = value.Number(sign * float64(u) * invStep)
		}
	}
	return Matrix{Rows: wm.Rows, Cols: wm.Cols, Data: out}, value.ErrNone
}
