package solver

import (
	"math"
)

// linearModel holds an extracted affine model:
//
//	obj(x) = f0 + c^T x
//	g_i(x) = lhs_i(x) - rhs_i(x) = g0_i + A_i^T x   (op_i against 0)
type linearModel struct {
	f0  float64
	c   []float64
	g0  []float64
	a   [][]float64
	ops []ConstraintOp
}

// extractLinearModel probes p.Eval to extract exact affine coefficients and verifies linearity
// at two independent test points. Returns (model, true, true) when linear, (_, false, true) when
// nonlinear, or (_, false, false) when evaluation fails.
func extractLinearModel(p Problem) (linearModel, bool, bool) {
	n := p.NumVars
	m := algebraicCount(p)

	// Prefer probing around 0; if evaluation fails at 0, fall back to p.Initial.
	base := make([]float64, n)
	fBase, lhsBase, rhsBase, ok := p.Eval(base)
	if !ok {
		copy(base, p.Initial)
		fBase, lhsBase, rhsBase, ok = p.Eval(base)
		if !ok {
			return linearModel{}, false, false
		}
	}
	if len(lhsBase) != m || len(rhsBase) != m {
		return linearModel{}, false, false
	}

	gBase := make([]float64, m)
	for i := range m {
		gBase[i] = lhsBase[i] - rhsBase[i]
	}

	c := make([]float64, n)
	a := make([][]float64, m)
	for i := range m {
		a[i] = make([]float64, n)
	}

	probe := make([]float64, n)
	for j := range n {
		copy(probe, base)
		step := 1.0
		probe[j] += step
		fj, lj, rj, okJ := p.Eval(probe)
		if !okJ {
			return linearModel{}, false, false
		}
		c[j] = (fj - fBase) / step
		for i := range m {
			a[i][j] = ((lj[i] - rj[i]) - gBase[i]) / step
		}
	}

	// Shift constant terms from base to origin: f(x) = f0 + c^T x, g(x) = g0 + A x.
	f0 := fBase
	for j := range n {
		f0 -= c[j] * base[j]
	}
	g0 := make([]float64, m)
	for i := range m {
		g0[i] = gBase[i]
		for j := range n {
			g0[i] -= a[i][j] * base[j]
		}
	}

	// Verify linearity at two independent non-zero test vectors (catches quadratic, bilinear x_i*x_j,
	// piecewise IF/MAX/ABS, etc.).
	testPts := [][]float64{make([]float64, n), make([]float64, n)}
	for j := range n {
		testPts[0][j] = base[j] + 1.7 + 0.31*float64(j+1)
		testPts[1][j] = base[j] + 0.43 + 0.79*float64(n-j)
	}
	const linTol = 1e-6
	for _, xt := range testPts {
		ft, lt, rt, okT := p.Eval(xt)
		if !okT {
			return linearModel{}, false, true
		}
		predF := f0
		for j := range n {
			predF += c[j] * xt[j]
		}
		if math.Abs(ft-predF) > linTol*(1+math.Abs(ft)+math.Abs(predF)) {
			return linearModel{}, false, true
		}
		for i := range m {
			gotG := lt[i] - rt[i]
			predG := g0[i]
			for j := range n {
				predG += a[i][j] * xt[j]
			}
			if math.Abs(gotG-predG) > linTol*(1+math.Abs(gotG)+math.Abs(predG)) {
				return linearModel{}, false, true
			}
		}
	}

	ops := make([]ConstraintOp, 0, m)
	for _, cs := range p.Constraints {
		if cs.Op == OpLE || cs.Op == OpGE || cs.Op == OpEQ {
			ops = append(ops, cs.Op)
		}
	}

	return linearModel{f0: f0, c: c, g0: g0, a: a, ops: ops}, true, true
}

// solveSimplex solves a linear program using the Two-Phase Simplex algorithm with Bland's rule.
func solveSimplex(p Problem) Result {
	lm, isLin, ok := extractLinearModel(p)
	if !ok {
		return Result{
			Status:     StatusError,
			MethodUsed: MethodSimplex,
			Message:    "не удалось вычислить целевую ячейку или ограничения (ошибка в формуле)",
		}
	}
	if !isLin {
		return Result{
			Status:     StatusNonLinear,
			MethodUsed: MethodSimplex,
			Message:    "модель нелинейна: выберите нелинейный метод решения",
		}
	}

	// Build LP in non-negative variable space y >= 0:
	// If NonNegative is true:  y = x (numLP = n)
	// If NonNegative is false: x_j = y_{2j} - y_{2j+1} (numLP = 2n)
	n := p.NumVars
	numLP := n
	if !p.NonNegative {
		numLP = 2 * n
	}

	expandRow := func(row []float64) []float64 {
		if p.NonNegative {
			out := make([]float64, n)
			copy(out, row)
			return out
		}
		out := make([]float64, 2*n)
		for j := range n {
			out[2*j] = row[j]
			out[2*j+1] = -row[j]
		}
		return out
	}

	// Minimize objCoeff^T y.
	var objCoeff []float64
	rowsA := make([][]float64, 0, len(lm.a)+1)
	rowsB := make([]float64, 0, len(lm.a)+1)
	rowsOp := make([]ConstraintOp, 0, len(lm.a)+1)

	for i := range lm.a {
		// g0_i + a_i^T x op 0  <=>  a_i^T x op -g0_i
		rowsA = append(rowsA, expandRow(lm.a[i]))
		rowsB = append(rowsB, -lm.g0[i])
		rowsOp = append(rowsOp, lm.ops[i])
	}

	switch p.Goal {
	case GoalMin:
		objCoeff = expandRow(lm.c)
	case GoalMax:
		neg := make([]float64, n)
		for j := range n {
			neg[j] = -lm.c[j]
		}
		objCoeff = expandRow(neg)
	case GoalValue:
		// Add f0 + c^T x = TargetValue  <=>  c^T x = TargetValue - f0, minimize 0.
		rowsA = append(rowsA, expandRow(lm.c))
		rowsB = append(rowsB, p.TargetValue-lm.f0)
		rowsOp = append(rowsOp, OpEQ)
		objCoeff = make([]float64, numLP)
	}

	// Degenerate case: no constraints at all.
	if len(rowsA) == 0 {
		for _, cj := range objCoeff {
			if cj < -1e-12 {
				return Result{
					Status:     StatusUnbounded,
					MethodUsed: MethodSimplex,
					Message:    "целевая функция не ограничена — добавьте ограничения",
				}
			}
		}
		x := make([]float64, n)
		obj, cRes, _, evalOK := evaluateResult(p, x)
		if !evalOK {
			return Result{Status: StatusError, MethodUsed: MethodSimplex, Message: "ошибка вычисления модели в найденной точке"}
		}
		return Result{
			Status:      StatusOptimal,
			MethodUsed:  MethodSimplex,
			X:           x,
			Objective:   obj,
			Constraints: cRes,
			Message:     "Решение найдено (симплекс-метод)",
		}
	}

	y, status, iters := runTwoPhaseSimplex(objCoeff, rowsA, rowsB, rowsOp, max(p.MaxIter, 5000))
	if status == StatusInfeasible {
		return Result{
			Status:     StatusInfeasible,
			MethodUsed: MethodSimplex,
			Iterations: iters,
			Message:    "допустимого решения не существует (ограничения противоречивы)",
		}
	}
	if status == StatusUnbounded {
		return Result{
			Status:     StatusUnbounded,
			MethodUsed: MethodSimplex,
			Iterations: iters,
			Message:    "целевая функция не ограничена — добавьте ограничения",
		}
	}
	if status != StatusOptimal {
		return Result{
			Status:     StatusError,
			MethodUsed: MethodSimplex,
			Iterations: iters,
			Message:    "симплекс-метод не сошёлся за отведённое число итераций",
		}
	}

	x := make([]float64, n)
	if p.NonNegative {
		for j := range n {
			x[j] = cleanZero(y[j])
		}
	} else {
		for j := range n {
			x[j] = cleanZero(y[2*j] - y[2*j+1])
		}
	}

	obj, cRes, feasible, evalOK := evaluateResult(p, x)
	if !evalOK {
		return Result{Status: StatusError, MethodUsed: MethodSimplex, Iterations: iters, Message: "ошибка вычисления модели в найденной точке"}
	}
	if !feasible {
		return Result{
			Status:      StatusInfeasible,
			MethodUsed:  MethodSimplex,
			X:           x,
			Objective:   obj,
			Constraints: cRes,
			Iterations:  iters,
			Message:     "допустимого решения не существует",
		}
	}
	if p.Goal == GoalValue && math.Abs(obj-p.TargetValue) > max(p.Tolerance, 1e-6)*(1+math.Abs(p.TargetValue)) {
		return Result{
			Status:      StatusInfeasible,
			MethodUsed:  MethodSimplex,
			X:           x,
			Objective:   obj,
			Constraints: cRes,
			Iterations:  iters,
			Message:     "не удалось достичь заданного целевого значения при данных ограничениях",
		}
	}
	return Result{
		Status:      StatusOptimal,
		MethodUsed:  MethodSimplex,
		X:           x,
		Objective:   obj,
		Constraints: cRes,
		Iterations:  iters,
		Message:     "Решение найдено (симплекс-метод)",
	}
}

// runTwoPhaseSimplex minimizes c^T y subject to A y (op) b, y >= 0.
func runTwoPhaseSimplex(c []float64, A [][]float64, b []float64, ops []ConstraintOp, maxPivots int) ([]float64, Status, int) {
	m := len(A)
	numOrig := len(c)

	// Normalize every row so b[i] >= 0.
	normA := make([][]float64, m)
	normB := make([]float64, m)
	normOp := make([]ConstraintOp, m)
	for i := range m {
		normA[i] = make([]float64, numOrig)
		copy(normA[i], A[i])
		normB[i] = b[i]
		normOp[i] = ops[i]
		if normB[i] < -1e-12 {
			normB[i] = -normB[i]
			for j := range numOrig {
				normA[i][j] = -normA[i][j]
			}
			switch normOp[i] {
			case OpLE:
				normOp[i] = OpGE
			case OpGE:
				normOp[i] = OpLE
			}
		} else if normB[i] < 0 {
			normB[i] = 0
		}
	}

	// Count slack/surplus and artificial columns.
	slackCols := make([]int, m)
	artCols := make([]int, m)
	nextCol := numOrig
	for i := range m {
		slackCols[i] = -1
		artCols[i] = -1
		switch normOp[i] {
		case OpLE:
			slackCols[i] = nextCol
			nextCol++
		case OpGE:
			slackCols[i] = nextCol
			nextCol++
		}
	}
	numRealCols := nextCol
	for i := range m {
		if normOp[i] == OpGE || normOp[i] == OpEQ {
			artCols[i] = nextCol
			nextCol++
		}
	}
	totalCols := nextCol

	// Build simplex tableau: m constraint rows + 1 objective row; last column (totalCols) is RHS.
	tab := make([][]float64, m+1)
	for i := range m + 1 {
		tab[i] = make([]float64, totalCols+1)
	}
	basis := make([]int, m)
	hasArt := totalCols > numRealCols

	for i := range m {
		copy(tab[i][:numOrig], normA[i])
		tab[i][totalCols] = normB[i]
		switch normOp[i] {
		case OpLE:
			tab[i][slackCols[i]] = 1
			basis[i] = slackCols[i]
		case OpGE:
			tab[i][slackCols[i]] = -1
			tab[i][artCols[i]] = 1
			basis[i] = artCols[i]
		case OpEQ:
			tab[i][artCols[i]] = 1
			basis[i] = artCols[i]
		}
	}

	iters := 0
	// Phase I: minimize sum of artificial variables.
	if hasArt {
		for col := numRealCols; col < totalCols; col++ {
			tab[m][col] = 1
		}
		// Eliminate basic artificial variables from the Phase I objective row.
		for i := range m {
			if basis[i] >= numRealCols {
				for col := 0; col <= totalCols; col++ {
					tab[m][col] -= tab[i][col]
				}
			}
		}
		st, p1 := simplexPivotLoop(tab, basis, m, totalCols, maxPivots)
		iters += p1
		if st != StatusOptimal {
			return nil, st, iters
		}
		// Objective value stored in tab[m][totalCols] is -min(sum art).
		phase1Val := -tab[m][totalCols]
		if phase1Val > 1e-6 {
			return nil, StatusInfeasible, iters
		}

		// Drive any zero-valued artificial variables out of the basis.
		for i := range m {
			if basis[i] >= numRealCols {
				pivCol := -1
				bestAbs := 1e-10
				for col := 0; col < numRealCols; col++ {
					if math.Abs(tab[i][col]) > bestAbs {
						bestAbs = math.Abs(tab[i][col])
						pivCol = col
					}
				}
				if pivCol >= 0 {
					pivot(tab, i, pivCol)
					basis[i] = pivCol
					iters++
				}
			}
		}
	}

	// Build Phase II tableau (dropping artificial columns and any all-zero redundant rows).
	activeRows := make([]int, 0, m)
	for i := range m {
		if basis[i] >= numRealCols {
			continue // redundant row with zero artificial basic variable
		}
		activeRows = append(activeRows, i)
	}
	m2 := len(activeRows)
	tab2 := make([][]float64, m2+1)
	basis2 := make([]int, m2)
	for r, origR := range activeRows {
		tab2[r] = make([]float64, numRealCols+1)
		copy(tab2[r][:numRealCols], tab[origR][:numRealCols])
		tab2[r][numRealCols] = tab[origR][totalCols]
		basis2[r] = basis[origR]
	}
	tab2[m2] = make([]float64, numRealCols+1)
	copy(tab2[m2][:numOrig], c)

	// Zero out objective coefficients of current basic variables.
	for r := range m2 {
		bc := basis2[r]
		coef := tab2[m2][bc]
		if math.Abs(coef) > 1e-14 {
			for col := 0; col <= numRealCols; col++ {
				tab2[m2][col] -= coef * tab2[r][col]
			}
		}
	}

	st, p2 := simplexPivotLoop(tab2, basis2, m2, numRealCols, maxPivots-iters)
	iters += p2
	if st != StatusOptimal {
		return nil, st, iters
	}

	y := make([]float64, numOrig)
	for r := range m2 {
		if basis2[r] < numOrig {
			y[basis2[r]] = max(0, tab2[r][numRealCols])
		}
	}
	return y, StatusOptimal, iters
}

// simplexPivotLoop minimizes objective row tab[m] using Bland's rule to prevent cycling.
func simplexPivotLoop(tab [][]float64, basis []int, m, numCols, maxPivots int) (Status, int) {
	const eps = 1e-9
	const pivEps = 1e-11
	iters := 0
	for iters < maxPivots {
		// Bland's rule: first column with reduced cost < -eps.
		enter := -1
		for col := range numCols {
			if tab[m][col] < -eps {
				enter = col
				break
			}
		}
		if enter < 0 {
			return StatusOptimal, iters
		}

		// Minimum ratio test with Bland's tie-breaker (smallest basic variable index).
		leave := -1
		bestRatio := math.Inf(1)
		for i := range m {
			aij := tab[i][enter]
			if aij <= pivEps {
				continue
			}
			rhs := tab[i][numCols]
			if rhs < 0 && rhs > -1e-9 {
				rhs = 0
			}
			ratio := rhs / aij
			if ratio < bestRatio-1e-12 || (math.Abs(ratio-bestRatio) <= 1e-12 && (leave < 0 || basis[i] < basis[leave])) {
				bestRatio = ratio
				leave = i
			}
		}
		if leave < 0 {
			return StatusUnbounded, iters
		}
		pivot(tab, leave, enter)
		basis[leave] = enter
		iters++
	}
	return StatusError, iters
}

func pivot(tab [][]float64, row, col int) {
	pVal := tab[row][col]
	cols := len(tab[row])
	for j := range cols {
		tab[row][j] /= pVal
	}
	tab[row][col] = 1
	for i := range tab {
		if i == row {
			continue
		}
		factor := tab[i][col]
		if math.Abs(factor) < 1e-15 {
			continue
		}
		for j := range cols {
			tab[i][j] -= factor * tab[row][j]
		}
		tab[i][col] = 0
	}
}

func cleanZero(v float64) float64 {
	if math.Abs(v) < 1e-11 {
		return 0
	}
	return v
}
