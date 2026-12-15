package eval

import (
	"fmt"

	"lisp-go/internal/ast"
)

func (e *Evaluator) evalOp(op ast.Op, tail *ast.List, form ast.Value, scope ast.Environment) (ast.Value, error) {
	if ast.IsNil(tail) {
		return nil, fmt.Errorf("%w: operator without arguments in %s", ErrArity, formatForm(form))
	}

	firstRaw, err := ast.Car(tail)
	if err != nil {
		return nil, err
	}
	acc, err := e.EvalIn(firstRaw, scope)
	if err != nil {
		return nil, err
	}

	switch op {
	case ast.OpConcat:
		s, err := ast.Repr(acc)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		acc = ast.String(s)
	case ast.OpMod:
		if _, ok := acc.(ast.Int); !ok {
			return nil, fmt.Errorf("%w: %% expects int, got %s in %s", ErrType, typeOfSafe(acc), formatForm(form))
		}
	default:
		if !isNumeric(acc) {
			return nil, fmt.Errorf("%w: numeric operator expects int or float, got %s in %s", ErrType, typeOfSafe(acc), formatForm(form))
		}
	}

	cur, err := ast.Cdr(tail)
	if err != nil {
		return nil, err
	}

	for !ast.IsNil(cur) {
		rawArg, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		arg, err := e.EvalIn(rawArg, scope)
		if err != nil {
			return nil, err
		}

		acc, err = applyBinaryOp(op, acc, arg, form)
		if err != nil {
			return nil, err
		}

		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}

	return acc, nil
}

func applyBinaryOp(op ast.Op, a, b ast.Value, form ast.Value) (ast.Value, error) {
	if op == ast.OpConcat {
		sa, err := ast.Repr(a)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		sb, err := ast.Repr(b)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return ast.String(sa + sb), nil
	}

	if op == ast.OpMod {
		ai, okA := a.(ast.Int)
		bi, okB := b.(ast.Int)
		if !okA || !okB {
			return nil, fmt.Errorf("%w: %% expects int operands in %s", ErrType, formatForm(form))
		}
		if bi == 0 {
			return nil, fmt.Errorf("%w in %s", ErrDivisionByZero, formatForm(form))
		}
		return ast.Int(ai % bi), nil
	}

	// Both Int -> stay Int (including C-style integer division).
	if ai, okA := a.(ast.Int); okA {
		if bi, okB := b.(ast.Int); okB {
			switch op {
			case ast.OpAdd:
				return ai + bi, nil
			case ast.OpSub:
				return ai - bi, nil
			case ast.OpMul:
				return ai * bi, nil
			case ast.OpDiv:
				if bi == 0 {
					return nil, fmt.Errorf("%w in %s", ErrDivisionByZero, formatForm(form))
				}
				return ai / bi, nil
			}
		}
	}

	af, okA := toFloat64(a)
	bf, okB := toFloat64(b)
	if !okA || !okB {
		return nil, fmt.Errorf("%w: numeric operator got %s and %s in %s", ErrType, typeOfSafe(a), typeOfSafe(b), formatForm(form))
	}

	switch op {
	case ast.OpAdd:
		return ast.Float(af + bf), nil
	case ast.OpSub:
		return ast.Float(af - bf), nil
	case ast.OpMul:
		return ast.Float(af * bf), nil
	case ast.OpDiv:
		if bf == 0 {
			return nil, fmt.Errorf("%w in %s", ErrDivisionByZero, formatForm(form))
		}
		return ast.Float(af / bf), nil
	default:
		return nil, fmt.Errorf("%w: unsupported operator in %s", ErrType, formatForm(form))
	}
}

func (e *Evaluator) evalPred(pred ast.Pred, tail *ast.List, form ast.Value, scope ast.Environment) (ast.Value, error) {
	if ast.IsNil(tail) {
		return nil, fmt.Errorf("%w: predicate without arguments in %s", ErrArity, formatForm(form))
	}

	firstRaw, err := ast.Car(tail)
	if err != nil {
		return nil, err
	}
	prev, err := e.EvalIn(firstRaw, scope)
	if err != nil {
		return nil, err
	}

	cur, err := ast.Cdr(tail)
	if err != nil {
		return nil, err
	}

	for !ast.IsNil(cur) {
		rawArg, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		next, err := e.EvalIn(rawArg, scope)
		if err != nil {
			return nil, err
		}

		ok, err := applyBinaryPred(pred, prev, next, form)
		if err != nil {
			return nil, err
		}
		if !ok {
			// Short-circuit: remaining arguments are not evaluated.
			return ast.Bool(false), nil
		}

		prev = next
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}

	return ast.Bool(true), nil
}

func applyBinaryPred(pred ast.Pred, a, b ast.Value, form ast.Value) (bool, error) {
	if pred == ast.PredEq {
		return ast.Equal(a, b), nil
	}

	if sa, okA := a.(ast.String); okA {
		if sb, okB := b.(ast.String); okB {
			return compareOrdered(pred, sa, sb), nil
		}
		return false, fmt.Errorf("%w: cannot compare str with %s in %s", ErrType, typeOfSafe(b), formatForm(form))
	}

	if ai, okA := a.(ast.Int); okA {
		if bi, okB := b.(ast.Int); okB {
			return compareOrdered(pred, ai, bi), nil
		}
	}

	af, okA := toFloat64(a)
	bf, okB := toFloat64(b)
	if !okA || !okB {
		return false, fmt.Errorf("%w: cannot order %s and %s in %s", ErrType, typeOfSafe(a), typeOfSafe(b), formatForm(form))
	}
	return compareOrdered(pred, af, bf), nil
}

func compareOrdered[T ~int64 | ~float64 | ~string](pred ast.Pred, a, b T) bool {
	switch pred {
	case ast.PredGt:
		return a > b
	case ast.PredLt:
		return a < b
	case ast.PredGte:
		return a >= b
	case ast.PredLte:
		return a <= b
	default:
		return false
	}
}

func isNumeric(v ast.Value) bool {
	switch v.(type) {
	case ast.Int, ast.Float:
		return true
	default:
		return false
	}
}

func toFloat64(v ast.Value) (float64, bool) {
	switch n := v.(type) {
	case ast.Int:
		return float64(n), true
	case ast.Float:
		return float64(n), true
	default:
		return 0, false
	}
}
