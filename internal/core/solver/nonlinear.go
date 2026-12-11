package solver

import (
	"math"
	"sort"
)

// solveNonlinear solves general constrained nonlinear (and mixed-integer) problems via an
// augmented-Lagrangian / progressive penalty Nelder-Mead optimizer with multi-scale restarts
// and discrete local polish for int/bin constraints.
func solveNonlinear(p Problem) Result {
	n := p.NumVars
	m := algebraicCount(p)
	tol := max(p.Tolerance, 1e-6)

	isInt := make([]bool, n)
	isBin := make([]bool, n)
	hasDiscrete := false
	for _, c := range p.Constraints {
		if c.Op == OpInt && c.VarIndex >= 0 && c.VarIndex < n {
			isInt[c.VarIndex] = true
			hasDiscrete = true
		}
		if c.Op == OpBin && c.VarIndex >= 0 && c.VarIndex < n {
			isBin[c.VarIndex] = true
			isInt[c.VarIndex] = true
			hasDiscrete = true
		}
	}

	clamp := func(x []float64) []float64 {
		out := make([]float64, n)
		for j := range n {
			v := x[j]
			if isBin[j] {
				if v < 0 {
					v = 0
				} else if v > 1 {
					v = 1
				}
			} else if p.NonNegative && v < 0 {
				v = 0
			}
			out[j] = v
		}
		return out
	}

	// Prepare starting vector; if evaluation fails at initial point, try simple positive fallback.
	xCur := clamp(p.Initial)
	if _, _, _, ok := p.Eval(xCur); !ok {
		for _, fill := range []float64{1, 0.5, 0} {
			cand := make([]float64, n)
			for j := range n {
				cand[j] = fill
			}
			cand = clamp(cand)
			if _, _, _, ok2 := p.Eval(cand); ok2 {
				xCur = cand
				break
			}
		}
	}
	initObj, _, _, okInit := p.Eval(xCur)
	if !okInit {
		return Result{
			Status:     StatusError,
			MethodUsed: MethodNonlinear,
			Message:    "не удалось вычислить целевую ячейку в начальной точке",
		}
	}

	// Best feasible continuous point observed across all evaluations.
	hasBestFeas := false
	bestFeasX := make([]float64, n)
	bestFeasObj := 0.0

	// Best point by minimum constraint violation (used for diagnostics if infeasible).
	bestViol := math.Inf(1)
	bestViolX := append([]float64(nil), xCur...)

	algOps := make([]ConstraintOp, 0, m)
	for _, c := range p.Constraints {
		if c.Op == OpLE || c.Op == OpGE || c.Op == OpEQ {
			algOps = append(algOps, c.Op)
		}
	}

	// Evaluate raw scalar goal + constraint violations (excluding discrete rounding during relaxation).
	evalViol := func(rawX []float64) (goalVal float64, obj float64, viols []float64, totalViol float64, ok bool) {
		xc := clamp(rawX)
		obj, lhs, rhs, evalOK := p.Eval(xc)
		if !evalOK || math.IsNaN(obj) || math.IsInf(obj, 0) {
			return 0, 0, nil, 0, false
		}
		switch p.Goal {
		case GoalMax:
			goalVal = -obj
		case GoalMin:
			goalVal = obj
		case GoalValue:
			d := obj - p.TargetValue
			goalVal = d * d
		}
		viols = make([]float64, m)
		for i, op := range algOps {
			l, r := lhs[i], rhs[i]
			if math.IsNaN(l) || math.IsNaN(r) || math.IsInf(l, 0) || math.IsInf(r, 0) {
				return 0, 0, nil, 0, false
			}
			var v float64
			switch op {
			case OpLE:
				if l > r {
					v = l - r
				}
			case OpGE:
				if r > l {
					v = r - l
				}
			case OpEQ:
				v = math.Abs(l - r)
			}
			viols[i] = v
			totalViol += v
		}

		// Track best feasible (for continuous problems; discrete feasibility checked separately).
		if !hasDiscrete && totalViol <= tol*float64(max(1, m)) {
			if !hasBestFeas || objectiveBetter(p, obj, bestFeasObj) {
				hasBestFeas = true
				bestFeasObj = obj
				copy(bestFeasX, xc)
			}
		}
		if totalViol < bestViol {
			bestViol = totalViol
			copy(bestViolX, xc)
		}
		return goalVal, obj, viols, totalViol, true
	}

	// Objective scale keeps penalty weights well-conditioned regardless of currency magnitude (e.g. 1e6 RUB).
	objScale := math.Max(1.0, math.Abs(initObj))
	if p.Goal == GoalValue {
		objScale = math.Max(1.0, math.Abs(p.TargetValue-initObj))
	}

	// Augmented Lagrangian outer loop + Nelder-Mead inner loop.
	lambda := make([]float64, m)
	totalIters := 0
	maxOuter := 8
	if m == 0 {
		maxOuter = 3
	}
	stepScales := []float64{1.0, 0.25, 0.05, 0.01, 0.002, 0.0005, 1e-4, 2e-5}
	mu := 10.0 * objScale
	perStageBudget := max(250, p.MaxIter/maxOuter)

	for outer := 0; outer < maxOuter && totalIters < p.MaxIter; outer++ {
		stageMu := mu
		stageLin := 2.0 * objScale * math.Pow(4, float64(outer))
		evalPen := func(rawX []float64) float64 {
			goalVal, _, viols, totalViol, ok := evalViol(rawX)
			if !ok {
				return 1e30
			}
			pen := goalVal
			// Penalize stepping outside non-negative/binary box softly so simplex moves inward.
			for j := range n {
				if p.NonNegative && rawX[j] < 0 {
					d := -rawX[j]
					pen += stageLin*d + 0.5*stageMu*d*d
				}
				if isBin[j] {
					if rawX[j] < 0 {
						d := -rawX[j]
						pen += stageLin*d + 0.5*stageMu*d*d
					} else if rawX[j] > 1 {
						d := rawX[j] - 1
						pen += stageLin*d + 0.5*stageMu*d*d
					}
				}
			}
			for i, v := range viols {
				if v > 0 {
					pen += lambda[i]*v + 0.5*stageMu*v*v
				}
			}
			if totalViol > 0 {
				pen += stageLin * totalViol
			}
			return pen
		}

		scale := stepScales[min(outer, len(stepScales)-1)]
		nextX, used := nelderMeadMinimize(xCur, scale, evalPen, min(perStageBudget, p.MaxIter-totalIters))
		totalIters += used
		xCur = clamp(nextX)

		_, objCur, viols, totalViol, okCur := evalViol(xCur)
		if okCur {
			for i, v := range viols {
				lambda[i] += stageMu * v
			}
			if totalViol > tol {
				mu *= 10
			} else {
				mu *= 2
			}
			// Early exit if GoalValue reached within tolerance and feasible.
			if p.Goal == GoalValue && totalViol <= tol && math.Abs(objCur-p.TargetValue) <= tol*(1+math.Abs(p.TargetValue)) && !hasDiscrete {
				break
			}
		}
	}

	finalX := xCur
	if hasBestFeas {
		// Compare finalX against bestFeasX if finalX is also feasible.
		objF, _, feasF, okF := evaluateResult(p, finalX)
		if !okF || !feasF || objectiveBetter(p, bestFeasObj, objF) {
			finalX = bestFeasX
		}
	}

	// Discrete search (branch-and-bound + coordinate polish) for int / bin constraints.
	if hasDiscrete {
		discX, discOK, discIters := polishDiscrete(p, finalX, isInt, isBin, clamp)
		totalIters += discIters
		if discOK {
			finalX = discX
		}
	}

	for j := range finalX {
		finalX[j] = cleanZero(finalX[j])
	}

	obj, cRes, feasible, okFinal := evaluateResult(p, finalX)
	if !okFinal {
		return Result{
			Status:     StatusError,
			MethodUsed: MethodNonlinear,
			Iterations: totalIters,
			Message:    "ошибка вычисления модели в найденной точке",
		}
	}
	if !feasible {
		// Try the point with minimum constraint violation for reporting.
		if bObj, bRes, _, bOK := evaluateResult(p, bestViolX); bOK {
			finalX, obj, cRes = bestViolX, bObj, bRes
		}
		return Result{
			Status:      StatusInfeasible,
			MethodUsed:  MethodNonlinear,
			X:           finalX,
			Objective:   obj,
			Constraints: cRes,
			Iterations:  totalIters,
			Message:     "не удалось найти допустимое решение, удовлетворяющее всем ограничениям",
		}
	}
	if p.Goal == GoalValue && math.Abs(obj-p.TargetValue) > max(tol*10, 1e-4)*(1+math.Abs(p.TargetValue)) {
		return Result{
			Status:      StatusFeasible,
			MethodUsed:  MethodNonlinear,
			X:           finalX,
			Objective:   obj,
			Constraints: cRes,
			Iterations:  totalIters,
			Message:     "найдено допустимое решение, но целевое значение достигнуто приближённо",
		}
	}
	return Result{
		Status:      StatusOptimal,
		MethodUsed:  MethodNonlinear,
		X:           finalX,
		Objective:   obj,
		Constraints: cRes,
		Iterations:  totalIters,
		Message:     "Решение найдено (нелинейный метод)",
	}
}

// nelderMeadMinimize runs the standard Nelder-Mead downhill simplex method starting at start.
func nelderMeadMinimize(start []float64, stepScale float64, f func([]float64) float64, maxIter int) ([]float64, int) {
	d := len(start)
	simplex := make([][]float64, d+1)
	vals := make([]float64, d+1)

	simplex[0] = append([]float64(nil), start...)
	vals[0] = f(simplex[0])
	for i := range d {
		pt := append([]float64(nil), start...)
		delta := stepScale * math.Max(1.0, math.Abs(start[i]))
		pt[i] += delta
		simplex[i+1] = pt
		vals[i+1] = f(pt)
	}

	centroid := make([]float64, d)
	reflected := make([]float64, d)
	expanded := make([]float64, d)
	contracted := make([]float64, d)
	order := make([]int, d+1)
	sortedS := make([][]float64, d+1)
	sortedV := make([]float64, d+1)

	iters := 0
	for iters < maxIter {
		iters++
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return vals[order[i]] < vals[order[j]] })
		for i, idx := range order {
			sortedS[i] = simplex[idx]
			sortedV[i] = vals[idx]
		}
		copy(simplex, sortedS)
		copy(vals, sortedV)

		// Convergence check: both function spread and simplex diameter small.
		fSpread := vals[d] - vals[0]
		maxDist := 0.0
		for i := 1; i <= d; i++ {
			for j := range d {
				dist := math.Abs(simplex[i][j] - simplex[0][j])
				if dist > maxDist {
					maxDist = dist
				}
			}
		}
		if fSpread <= 1e-12*(1+math.Abs(vals[0])) && maxDist <= 1e-9 {
			break
		}

		// Centroid of best d vertices.
		for j := range d {
			s := 0.0
			for i := range d {
				s += simplex[i][j]
			}
			centroid[j] = s / float64(d)
		}

		// Reflection (alpha = 1).
		for j := range d {
			reflected[j] = centroid[j] + (centroid[j] - simplex[d][j])
		}
		fr := f(reflected)
		if fr < vals[0] {
			// Expansion (gamma = 2).
			for j := range d {
				expanded[j] = centroid[j] + 2*(reflected[j]-centroid[j])
			}
			fe := f(expanded)
			if fe < fr {
				copy(simplex[d], expanded)
				vals[d] = fe
			} else {
				copy(simplex[d], reflected)
				vals[d] = fr
			}
			continue
		}
		if fr < vals[d-1] {
			copy(simplex[d], reflected)
			vals[d] = fr
			continue
		}

		// Contraction (rho = 0.5).
		if fr < vals[d] {
			// Outside contraction.
			for j := range d {
				contracted[j] = centroid[j] + 0.5*(reflected[j]-centroid[j])
			}
			fc := f(contracted)
			if fc <= fr {
				copy(simplex[d], contracted)
				vals[d] = fc
				continue
			}
		} else {
			// Inside contraction.
			for j := range d {
				contracted[j] = centroid[j] + 0.5*(simplex[d][j]-centroid[j])
			}
			fc := f(contracted)
			if fc < vals[d] {
				copy(simplex[d], contracted)
				vals[d] = fc
				continue
			}
		}

		// Shrink toward best vertex (sigma = 0.5).
		for i := 1; i <= d; i++ {
			for j := range d {
				simplex[i][j] = simplex[0][j] + 0.5*(simplex[i][j]-simplex[0][j])
			}
			vals[i] = f(simplex[i])
		}
	}

	return append([]float64(nil), simplex[0]...), iters
}

// polishDiscrete searches integer/binary neighbors around the relaxed solution xRelax
// (exact enumeration for <= 10 binary variables, plus floor/ceil corner enumeration and
// coordinate descent for general integer variables).
func polishDiscrete(p Problem, xRelax []float64, isInt, isBin []bool, clamp func([]float64) []float64) ([]float64, bool, int) {
	n := p.NumVars
	evals := 0
	found := false
	bestX := make([]float64, n)
	bestObj := 0.0

	tryCandidate := func(cand []float64) {
		evals++
		obj, _, feas, ok := evaluateResult(p, cand)
		if !ok || !feas {
			return
		}
		if !found || objectiveBetter(p, obj, bestObj) {
			found = true
			bestObj = obj
			copy(bestX, cand)
		}
	}

	// Count binary-only variables; if all discrete vars are binary and count <= 10, enumerate all 2^k combinations.
	var binVars []int
	allDiscreteAreBin := true
	for j := range n {
		if isBin[j] {
			binVars = append(binVars, j)
		} else if isInt[j] {
			allDiscreteAreBin = false
		}
	}
	if allDiscreteAreBin && len(binVars) > 0 && len(binVars) <= 10 && len(binVars) == n {
		total := 1 << len(binVars)
		cand := make([]float64, n)
		for mask := range total {
			for bit, j := range binVars {
				if (mask>>bit)&1 == 1 {
					cand[j] = 1
				} else {
					cand[j] = 0
				}
			}
			tryCandidate(cand)
		}
		return bestX, found, evals
	}

	// Round relaxed solution and test surrounding floor/ceil corners (up to 10 discrete vars -> <= 1024 corners).
	var discIdx []int
	for j := range n {
		if isInt[j] {
			discIdx = append(discIdx, j)
		}
	}
	base := clamp(xRelax)
	for _, j := range discIdx {
		if isBin[j] {
			if base[j] >= 0.5 {
				base[j] = 1
			} else {
				base[j] = 0
			}
		} else {
			base[j] = math.Round(base[j])
		}
	}
	tryCandidate(base)

	if len(discIdx) <= 10 {
		total := 1 << len(discIdx)
		cand := make([]float64, n)
		for mask := range total {
			copy(cand, xRelax)
			for bit, j := range discIdx {
				if isBin[j] {
					if (mask>>bit)&1 == 1 {
						cand[j] = 1
					} else {
						cand[j] = 0
					}
				} else if (mask>>bit)&1 == 1 {
					cand[j] = math.Ceil(xRelax[j])
				} else {
					cand[j] = math.Floor(xRelax[j])
				}
			}
			cand = clamp(cand)
			tryCandidate(cand)
		}
	}

	// Coordinate integer hill-climbing from best feasible (or rounded base) for ±1, ±2 steps.
	seed := base
	if found {
		seed = append([]float64(nil), bestX...)
	}
	for range 20 {
		improved := false
		for _, j := range discIdx {
			for _, step := range []float64{-1, 1} {
				cand := append([]float64(nil), seed...)
				cand[j] += step
				if isBin[j] && (cand[j] < 0 || cand[j] > 1) {
					continue
				}
				if p.NonNegative && cand[j] < 0 {
					continue
				}
				prevBest := bestObj
				wasFound := found
				tryCandidate(cand)
				if found && (!wasFound || objectiveBetter(p, bestObj, prevBest)) {
					copy(seed, bestX)
					improved = true
				}
			}
		}
		if !improved {
			break
		}
	}
	return bestX, found, evals
}
