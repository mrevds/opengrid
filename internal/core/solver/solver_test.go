package solver

import (
	"math"
	"testing"
)

func assertNear(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.8f, want %.8f (tol %.1e)", name, got, want, tol)
	}
}

// Production mix LP (hand-verified):
// Maximize Z = 40*x1 + 30*x2
// s.t. 2*x1 + x2 <= 100, x1 + x2 <= 80, x1 <= 40, x1,x2 >= 0
// Intersection of first two constraints: x1 = 20, x2 = 60, Z = 2600.
func TestSimplex_MaxProductionMix(t *testing.T) {
	res := Solve(Problem{
		NumVars:     2,
		Goal:        GoalMax,
		NonNegative: true,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{
			{Op: OpLE, VarIndex: -1},
			{Op: OpLE, VarIndex: -1},
			{Op: OpLE, VarIndex: -1},
		},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			obj := 40*x[0] + 30*x[1]
			lhs := []float64{2*x[0] + x[1], x[0] + x[1], x[0]}
			rhs := []float64{100, 80, 40}
			return obj, lhs, rhs, true
		},
	})
	if res.Status != StatusOptimal || res.MethodUsed != MethodSimplex {
		t.Fatalf("unexpected status: %+v", res)
	}
	assertNear(t, "x1", res.X[0], 20, 1e-6)
	assertNear(t, "x2", res.X[1], 60, 1e-6)
	assertNear(t, "Z", res.Objective, 2600, 1e-6)
	if !res.Constraints[0].Binding || !res.Constraints[1].Binding || res.Constraints[2].Binding {
		t.Errorf("unexpected binding flags: %+v", res.Constraints)
	}
	assertNear(t, "slack[2]", res.Constraints[2].Slack, 20, 1e-6)
}

// Two-Phase Simplex with >= and = constraints (hand-verified):
// Minimize Z = 2*x1 + 3*x2
// s.t. x1 + x2 >= 10, 2*x1 + x2 >= 14, x1 + 3*x2 = 18, x1,x2 >= 0
// Optimum: x1 = 6, x2 = 4, Z = 24.
func TestSimplex_MinTwoPhaseEqualityAndGE(t *testing.T) {
	res := Solve(Problem{
		NumVars:     2,
		Goal:        GoalMin,
		NonNegative: true,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{
			{Op: OpGE, VarIndex: -1},
			{Op: OpGE, VarIndex: -1},
			{Op: OpEQ, VarIndex: -1},
		},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return 2*x[0] + 3*x[1],
				[]float64{x[0] + x[1], 2*x[0] + x[1], x[0] + 3*x[1]},
				[]float64{10, 14, 18},
				true
		},
	})
	if res.Status != StatusOptimal {
		t.Fatalf("status = %s (%s)", res.Status, res.Message)
	}
	assertNear(t, "x1", res.X[0], 6, 1e-6)
	assertNear(t, "x2", res.X[1], 4, 1e-6)
	assertNear(t, "Z", res.Objective, 24, 1e-6)
}

// Unrestricted (signed) variables: NonNegative = false.
// Maximize Z = -x1 + 2*x2 s.t. x1 >= -5, x2 <= 3, x1 + x2 >= -2 -> x1 = -5, x2 = 3, Z = 11.
func TestSimplex_UnrestrictedSignedVars(t *testing.T) {
	res := Solve(Problem{
		NumVars:     2,
		Goal:        GoalMax,
		NonNegative: false,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{
			{Op: OpGE, VarIndex: -1},
			{Op: OpLE, VarIndex: -1},
			{Op: OpGE, VarIndex: -1},
		},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return -x[0] + 2*x[1],
				[]float64{x[0], x[1], x[0] + x[1]},
				[]float64{-5, 3, -2},
				true
		},
	})
	if res.Status != StatusOptimal {
		t.Fatalf("status = %s (%s)", res.Status, res.Message)
	}
	assertNear(t, "x1", res.X[0], -5, 1e-6)
	assertNear(t, "x2", res.X[1], 3, 1e-6)
	assertNear(t, "Z", res.Objective, 11, 1e-6)
}

func TestSimplex_GoalValueInfeasibleAndUnbounded(t *testing.T) {
	// GoalValue: hit Z = 1500 in the production mix feasible set.
	valRes := Solve(Problem{
		NumVars:     2,
		Goal:        GoalValue,
		TargetValue: 1500,
		NonNegative: true,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{{Op: OpLE, VarIndex: -1}},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return 40*x[0] + 30*x[1], []float64{x[0] + x[1]}, []float64{80}, true
		},
	})
	if valRes.Status != StatusOptimal {
		t.Fatalf("GoalValue status = %+v", valRes)
	}
	assertNear(t, "GoalValue Z", valRes.Objective, 1500, 1e-5)

	// Infeasible: x1 + x2 <= 5 and x1 + x2 >= 10.
	infRes := Solve(Problem{
		NumVars:     2,
		Goal:        GoalMax,
		NonNegative: true,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{{Op: OpLE, VarIndex: -1}, {Op: OpGE, VarIndex: -1}},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return x[0] + x[1], []float64{x[0] + x[1], x[0] + x[1]}, []float64{5, 10}, true
		},
	})
	if infRes.Status != StatusInfeasible {
		t.Fatalf("expected StatusInfeasible, got %+v", infRes)
	}

	// Unbounded: maximize x1 + x2 s.t. x1 - x2 <= 5, x >= 0.
	unbRes := Solve(Problem{
		NumVars:     2,
		Goal:        GoalMax,
		NonNegative: true,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{{Op: OpLE, VarIndex: -1}},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return x[0] + x[1], []float64{x[0] - x[1]}, []float64{5}, true
		},
	})
	if unbRes.Status != StatusUnbounded {
		t.Fatalf("expected StatusUnbounded, got %+v", unbRes)
	}
}

// Constrained nonlinear QP (KKT exact solution):
// Minimize (x1 - 3)^2 + (x2 - 4)^2 s.t. x1 + x2 <= 5, x >= 0
// Unconstrained min is (3, 4); projection onto x1 + x2 = 5 is (2, 3), Z = 2.
func TestNonlinear_ConstrainedQuadraticAndAutoSwitch(t *testing.T) {
	prob := Problem{
		NumVars:     2,
		Initial:     []float64{0, 0},
		Goal:        GoalMin,
		NonNegative: true,
		Method:      MethodSimplex,
		Constraints: []ConstraintSpec{{Op: OpLE, VarIndex: -1}},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			dx := x[0] - 3
			dy := x[1] - 4
			return dx*dx + dy*dy, []float64{x[0] + x[1]}, []float64{5}, true
		},
	}

	// Explicit Simplex must reject nonlinear model.
	if r := Solve(prob); r.Status != StatusNonLinear {
		t.Fatalf("expected StatusNonLinear for Simplex on QP, got %+v", r)
	}

	// Auto switches to Nonlinear and finds exact KKT optimum (2, 3), Z = 2.
	prob.Method = MethodAuto
	res := Solve(prob)
	if res.Status != StatusOptimal || res.MethodUsed != MethodNonlinear {
		t.Fatalf("unexpected auto result: %+v", res)
	}
	assertNear(t, "x1", res.X[0], 2, 1e-3)
	assertNear(t, "x2", res.X[1], 3, 1e-3)
	assertNear(t, "Z", res.Objective, 2, 1e-4)
}

// Cobb-Douglas maximization (exact Lagrange solution):
// Maximize sqrt(x1 * x2) s.t. 2*x1 + 3*x2 <= 120, x >= 0
// Optimum: 2*x1 = 3*x2 = 60 -> x1 = 30, x2 = 20, Z = sqrt(600) ≈ 24.49489743.
func TestNonlinear_CobbDouglasAndGoalValue(t *testing.T) {
	res := Solve(Problem{
		NumVars:     2,
		Initial:     []float64{10, 10},
		Goal:        GoalMax,
		NonNegative: true,
		Method:      MethodNonlinear,
		Constraints: []ConstraintSpec{{Op: OpLE, VarIndex: -1}},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			if x[0] < 0 || x[1] < 0 {
				return 0, nil, nil, false
			}
			return math.Sqrt(x[0] * x[1]), []float64{2*x[0] + 3*x[1]}, []float64{120}, true
		},
	})
	if res.Status != StatusOptimal {
		t.Fatalf("status = %+v", res)
	}
	assertNear(t, "x1", res.X[0], 30, 5e-2)
	assertNear(t, "x2", res.X[1], 20, 5e-2)
	assertNear(t, "Z", res.Objective, math.Sqrt(600), 1e-3)

	// Nonlinear GoalValue: x^2 + 2*x = 15, x >= 0 -> x = 3.
	gv := Solve(Problem{
		NumVars:     1,
		Initial:     []float64{1},
		Goal:        GoalValue,
		TargetValue: 15,
		NonNegative: true,
		Method:      MethodNonlinear,
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return x[0]*x[0] + 2*x[0], nil, nil, true
		},
	})
	if gv.Status != StatusOptimal {
		t.Fatalf("GoalValue status = %+v", gv)
	}
	assertNear(t, "x", gv.X[0], 3, 1e-4)
	assertNear(t, "obj", gv.Objective, 15, 1e-4)
}

// Binary 0-1 knapsack & general integer problem (hand-verified):
//  1. Knapsack: max 10*x0 + 13*x1 + 18*x2 + 31*x3 s.t. 2*x0 + 3*x1 + 4*x2 + 7*x3 <= 10, x bin
//     -> optimum x = [0, 1, 0, 1], weight = 10, value = 44.
//  2. Integer: max 5*x0 + 4*x1 s.t. x0 + x1 <= 5, 10*x0 + 6*x1 <= 45, x int >= 0
//     -> LP opt (3.75, 1.25)=23.75; integer opt (3, 2)=23.
func TestNonlinear_BinaryKnapsackAndInteger(t *testing.T) {
	knap := Solve(Problem{
		NumVars:     4,
		Goal:        GoalMax,
		NonNegative: true,
		Method:      MethodAuto,
		Constraints: []ConstraintSpec{
			{Op: OpLE, VarIndex: -1},
			{Op: OpBin, VarIndex: 0},
			{Op: OpBin, VarIndex: 1},
			{Op: OpBin, VarIndex: 2},
			{Op: OpBin, VarIndex: 3},
		},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			val := 10*x[0] + 13*x[1] + 18*x[2] + 31*x[3]
			wt := 2*x[0] + 3*x[1] + 4*x[2] + 7*x[3]
			return val, []float64{wt}, []float64{10}, true
		},
	})
	if knap.Status != StatusOptimal {
		t.Fatalf("knapsack status = %+v", knap)
	}
	assertNear(t, "knapsack Z", knap.Objective, 44, 1e-6)
	wantBin := []float64{0, 1, 0, 1}
	for i, w := range wantBin {
		assertNear(t, "bin", knap.X[i], w, 1e-6)
	}

	intRes := Solve(Problem{
		NumVars:     2,
		Initial:     []float64{1, 1},
		Goal:        GoalMax,
		NonNegative: true,
		Method:      MethodAuto,
		Constraints: []ConstraintSpec{
			{Op: OpLE, VarIndex: -1},
			{Op: OpLE, VarIndex: -1},
			{Op: OpInt, VarIndex: 0},
			{Op: OpInt, VarIndex: 1},
		},
		Eval: func(x []float64) (float64, []float64, []float64, bool) {
			return 5*x[0] + 4*x[1],
				[]float64{x[0] + x[1], 10*x[0] + 6*x[1]},
				[]float64{5, 45},
				true
		},
	})
	if intRes.Status != StatusOptimal {
		t.Fatalf("int status = %+v", intRes)
	}
	assertNear(t, "int x0", intRes.X[0], 3, 1e-6)
	assertNear(t, "int x1", intRes.X[1], 2, 1e-6)
	assertNear(t, "int Z", intRes.Objective, 23, 1e-6)
}
