// Package solver implements constrained linear (two-phase Simplex) and nonlinear
// (augmented-Lagrangian Nelder-Mead with integer/binary support) optimization for OpenGrid.
package solver

import (
	"fmt"
	"math"
)

// GoalKind specifies the optimization sense of the objective cell.
type GoalKind string

// Objective senses.
const (
	GoalMax   GoalKind = "max"
	GoalMin   GoalKind = "min"
	GoalValue GoalKind = "value"
)

// MethodKind selects the optimization algorithm.
type MethodKind string

// Solving methods.
const (
	MethodAuto      MethodKind = "auto"
	MethodSimplex   MethodKind = "simplex"
	MethodNonlinear MethodKind = "nonlinear"
)

// ConstraintOp specifies a constraint relation.
type ConstraintOp string

// Constraint relations.
const (
	OpLE  ConstraintOp = "<="
	OpGE  ConstraintOp = ">="
	OpEQ  ConstraintOp = "="
	OpInt ConstraintOp = "int"
	OpBin ConstraintOp = "bin"
)

// Status describes the termination outcome of Solve.
type Status string

// Solve outcomes.
const (
	StatusOptimal    Status = "optimal"
	StatusFeasible   Status = "feasible"
	StatusInfeasible Status = "infeasible"
	StatusUnbounded  Status = "unbounded"
	StatusNonLinear  Status = "nonlinear"
	StatusError      Status = "error"
)

// ConstraintSpec describes one scalar constraint.
// For OpLE, OpGE, OpEQ, the i-th algebraic constraint compares lhs[i] and rhs[i] returned by Eval.
// For OpInt and OpBin, VarIndex identifies the decision variable (0..NumVars-1).
type ConstraintSpec struct {
	Op       ConstraintOp
	VarIndex int // Used for OpInt/OpBin; -1 for algebraic constraints
}

// EvalFunc evaluates the model at decision vector x.
// It returns the objective value, the LHS and RHS slices for all algebraic constraints
// (in the order they appear in Problem.Constraints, skipping OpInt/OpBin), and ok=false if
// any evaluated cell produced a spreadsheet error or non-number.
type EvalFunc func(x []float64) (obj float64, lhs []float64, rhs []float64, ok bool)

// Problem defines a single optimization task.
type Problem struct {
	NumVars     int
	Initial     []float64
	Goal        GoalKind
	TargetValue float64
	NonNegative bool
	Method      MethodKind
	Constraints []ConstraintSpec
	Eval        EvalFunc
	MaxIter     int
	Tolerance   float64
}

// ConstraintResult reports the evaluated state of one constraint at the final point.
type ConstraintResult struct {
	LHS       float64
	RHS       float64
	Slack     float64
	Binding   bool
	Satisfied bool
}

// Result holds the outcome of Solve.
type Result struct {
	Status      Status
	MethodUsed  MethodKind
	X           []float64
	Objective   float64
	Constraints []ConstraintResult
	Iterations  int
	Message     string
}

// Solve runs the requested optimization method on p.
func Solve(p Problem) Result {
	if p.NumVars <= 0 {
		return Result{Status: StatusError, Message: "не указаны изменяемые ячейки"}
	}
	if p.Eval == nil {
		return Result{Status: StatusError, Message: "внутренняя ошибка: не задана функция вычисления модели"}
	}
	if len(p.Initial) != p.NumVars {
		init := make([]float64, p.NumVars)
		copy(init, p.Initial)
		p.Initial = init
	}
	if p.Goal == "" {
		p.Goal = GoalMax
	}
	if p.Method == "" {
		p.Method = MethodAuto
	}
	if p.Tolerance <= 0 {
		p.Tolerance = 1e-6
	}
	if p.MaxIter <= 0 {
		p.MaxIter = 2500
	}

	hasDiscrete := false
	for _, c := range p.Constraints {
		if c.Op == OpInt || c.Op == OpBin {
			hasDiscrete = true
			break
		}
	}

	switch p.Method {
	case MethodSimplex:
		if hasDiscrete {
			return solveNonlinear(p)
		}
		return solveSimplex(p)
	case MethodNonlinear:
		return solveNonlinear(p)
	case MethodAuto:
		if !hasDiscrete {
			lpRes := solveSimplex(p)
			if lpRes.Status != StatusNonLinear {
				return lpRes
			}
		}
		return solveNonlinear(p)
	default:
		return Result{Status: StatusError, Message: fmt.Sprintf("неизвестный метод решения: %s", p.Method)}
	}
}

// evaluateResult evaluates p at x and computes constraint statuses, slack, and overall feasibility.
func evaluateResult(p Problem, x []float64) (obj float64, cRes []ConstraintResult, feasible bool, ok bool) {
	obj, lhs, rhs, ok := p.Eval(x)
	if !ok || math.IsNaN(obj) || math.IsInf(obj, 0) {
		return 0, nil, false, false
	}
	tol := max(p.Tolerance, 1e-6)
	feasible = true

	if p.NonNegative {
		for _, v := range x {
			if v < -tol {
				feasible = false
				break
			}
		}
	}

	cRes = make([]ConstraintResult, len(p.Constraints))
	algIdx := 0
	for i, c := range p.Constraints {
		switch c.Op {
		case OpLE:
			l, r := lhs[algIdx], rhs[algIdx]
			algIdx++
			if math.IsNaN(l) || math.IsNaN(r) || math.IsInf(l, 0) || math.IsInf(r, 0) {
				return 0, nil, false, false
			}
			slack := r - l
			scale := 1 + math.Abs(r)
			sat := slack >= -tol*scale
			bind := sat && math.Abs(slack) <= tol*scale*10
			if !sat {
				feasible = false
			}
			cRes[i] = ConstraintResult{LHS: l, RHS: r, Slack: max(0, slack), Binding: bind, Satisfied: sat}
		case OpGE:
			l, r := lhs[algIdx], rhs[algIdx]
			algIdx++
			if math.IsNaN(l) || math.IsNaN(r) || math.IsInf(l, 0) || math.IsInf(r, 0) {
				return 0, nil, false, false
			}
			slack := l - r
			scale := 1 + math.Abs(r)
			sat := slack >= -tol*scale
			bind := sat && math.Abs(slack) <= tol*scale*10
			if !sat {
				feasible = false
			}
			cRes[i] = ConstraintResult{LHS: l, RHS: r, Slack: max(0, slack), Binding: bind, Satisfied: sat}
		case OpEQ:
			l, r := lhs[algIdx], rhs[algIdx]
			algIdx++
			if math.IsNaN(l) || math.IsNaN(r) || math.IsInf(l, 0) || math.IsInf(r, 0) {
				return 0, nil, false, false
			}
			diff := math.Abs(l - r)
			scale := 1 + math.Abs(r)
			sat := diff <= tol*scale
			if !sat {
				feasible = false
			}
			cRes[i] = ConstraintResult{LHS: l, RHS: r, Slack: diff, Binding: sat, Satisfied: sat}
		case OpInt:
			v := x[c.VarIndex]
			dist := math.Abs(v - math.Round(v))
			sat := dist <= 1e-5
			if !sat {
				feasible = false
			}
			cRes[i] = ConstraintResult{LHS: v, RHS: math.Round(v), Slack: dist, Binding: sat, Satisfied: sat}
		case OpBin:
			v := x[c.VarIndex]
			rounded := math.Round(v)
			dist := math.Abs(v - rounded)
			sat := (rounded == 0 || rounded == 1) && dist <= 1e-5
			if !sat {
				feasible = false
			}
			cRes[i] = ConstraintResult{LHS: v, RHS: rounded, Slack: dist, Binding: sat, Satisfied: sat}
		}
	}
	return obj, cRes, feasible, true
}

// algebraicCount returns the number of algebraic (<=, >=, =) constraints in p.
func algebraicCount(p Problem) int {
	n := 0
	for _, c := range p.Constraints {
		if c.Op == OpLE || c.Op == OpGE || c.Op == OpEQ {
			n++
		}
	}
	return n
}

func objectiveBetter(p Problem, objA, objB float64) bool {
	switch p.Goal {
	case GoalMax:
		return objA > objB
	case GoalMin:
		return objA < objB
	case GoalValue:
		return math.Abs(objA-p.TargetValue) < math.Abs(objB-p.TargetValue)
	default:
		return objA > objB
	}
}
