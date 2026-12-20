package eval

import (
	"fmt"
	"strings"

	"lisp-go/internal/ast"
	"lisp-go/internal/env"
)

type stackFrame struct {
	evaled    []ast.Value
	remaining *ast.List
	form      ast.Value
	scope     ast.Environment
	sawCond   bool
}

// EvalIter evaluates expr in scope using a single loop and an explicit heap
// stack of frames (no host-language recursion). Tail calls pop the call frame
// before pushing the body, giving TCO automatically; non-tail recursion grows
// only the heap stack.
func (e *Evaluator) EvalIter(expr ast.Value, scope ast.Environment) (ast.Value, error) {
	if expr == nil {
		return nil, ast.ErrInvalidValue
	}
	if sym, ok := expr.(ast.Symbol); ok {
		return scope.Get(sym)
	}
	if !ast.IsList(expr) || ast.IsNil(expr) {
		return expr, nil
	}

	stack := []*stackFrame{
		{evaled: make([]ast.Value, 0, 1)},
		{remaining: expr.(*ast.List), form: expr, scope: scope},
	}

	pushExpr := func(val ast.Value, sc ast.Environment) error {
		if val == nil {
			return ast.ErrInvalidValue
		}
		if ast.IsList(val) && !ast.IsNil(val) {
			stack = append(stack, &stackFrame{
				remaining: val.(*ast.List),
				form:      val,
				scope:     sc,
			})
			return nil
		}
		if sym, ok := val.(ast.Symbol); ok {
			resolved, err := sc.Get(sym)
			if err != nil {
				return err
			}
			stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, resolved)
			return nil
		}
		stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, val)
		return nil
	}

	for len(stack) > 1 {
		top := stack[len(stack)-1]
		var headOp ast.Value
		if len(top.evaled) > 0 {
			headOp = top.evaled[0]
		}

		// Case 1: all elements in this frame have been processed.
		if ast.IsNil(top.remaining) {
			switch h := headOp.(type) {
			case *ast.Lambda:
				newScope := h.Env.Child()
				remParams, partial, err := bindEvaluatedArgs(h.Params, top.evaled[1:], newScope)
				if err != nil {
					return nil, fmt.Errorf("in %s: %w", formatForm(top.form), err)
				}
				stack = stack[:len(stack)-1]
				if partial {
					stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, &ast.Lambda{
						Params: remParams,
						Body:   h.Body,
						Env:    newScope,
					})
				} else if err := pushExpr(h.Body, newScope); err != nil {
					return nil, err
				}

			case *ast.Dambda:
				newScope := top.scope.Child()
				_, partial, err := bindEvaluatedArgs(h.Params, top.evaled[1:], newScope)
				if err != nil {
					return nil, fmt.Errorf("in %s: %w", formatForm(top.form), err)
				}
				if partial {
					return nil, fmt.Errorf("%w: partial application is not supported for dambda in %s", ErrArity, formatForm(top.form))
				}
				stack = stack[:len(stack)-1]
				if err := pushExpr(h.Body, newScope); err != nil {
					return nil, err
				}

			case *ast.Racro:
				res, expanded, partial, err := expandRacroTail(h, ast.Nil, top.form)
				if err != nil {
					return nil, err
				}
				stack = stack[:len(stack)-1]
				if partial {
					stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, res)
				} else if err := pushExpr(expanded, top.scope); err != nil {
					return nil, err
				}

			case ast.SpecialForm:
				switch h {
				case ast.SFEval:
					if len(top.evaled) != 2 {
						return nil, fmt.Errorf("%w: expected 1 argument(s), got %d in %s", ErrArity, len(top.evaled)-1, formatForm(top.form))
					}
					tree := top.evaled[1]
					sc := top.scope
					stack = stack[:len(stack)-1]
					if err := pushExpr(tree, sc); err != nil {
						return nil, err
					}

				case ast.SFDef, ast.SFSet:
					if len(top.evaled) == 2 {
						return nil, fmt.Errorf("%w: expected name-value pairs in %s", ErrArity, formatForm(top.form))
					}
					if len(top.evaled) == 3 {
						if err := bindPair(top.scope, top.evaled[1].(ast.Symbol), top.evaled[2], h == ast.SFSet, top.form); err != nil {
							return nil, err
						}
					}
					stack = stack[:len(stack)-1]
					stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, ast.Nil)

				case ast.SFCond:
					if !top.sawCond {
						return nil, fmt.Errorf("%w: empty cond in %s", ErrArity, formatForm(top.form))
					}
					return nil, fmt.Errorf("%w in %s", ErrNoMatchingCondBranch, formatForm(top.form))

				case ast.SFDo:
					stack = stack[:len(stack)-1]
					stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, ast.Nil)

				case ast.SFQuote, ast.SFLambda, ast.SFDambda, ast.SFRacro, ast.SFDefmacro:
					return nil, fmt.Errorf("%w: missing arguments in %s", ErrArity, formatForm(top.form))

				default:
					res, err := e.applyVec(top.evaled, top.form, top.scope)
					if err != nil {
						return nil, err
					}
					stack = stack[:len(stack)-1]
					stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, res)
				}

			default:
				res, err := e.applyVec(top.evaled, top.form, top.scope)
				if err != nil {
					return nil, err
				}
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, res)
			}
			continue
		}

		// Case 2: short-circuit or special-form intercept before evaluating next item.
		if pred, ok := headOp.(ast.Pred); ok && len(top.evaled) >= 3 {
			n := len(top.evaled)
			okPair, err := applyBinaryPred(pred, top.evaled[n-2], top.evaled[n-1], top.form)
			if err != nil {
				return nil, err
			}
			if !okPair {
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, ast.Bool(false))
				continue
			}
		}

		if racro, ok := headOp.(*ast.Racro); ok {
			res, expanded, partial, err := expandRacroTail(racro, top.remaining, top.form)
			if err != nil {
				return nil, err
			}
			sc := top.scope
			stack = stack[:len(stack)-1]
			if partial {
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, res)
			} else if err := pushExpr(expanded, sc); err != nil {
				return nil, err
			}
			continue
		}

		if sf, ok := headOp.(ast.SpecialForm); ok {
			switch sf {
			case ast.SFQuote:
				args, err := expectArgs(top.remaining, 1, top.form)
				if err != nil {
					return nil, err
				}
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, args[0])
				continue

			case ast.SFLambda:
				params, body, err := parseCallableForm(top.remaining, top.form)
				if err != nil {
					return nil, err
				}
				sc := top.scope
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, &ast.Lambda{Params: params, Body: body, Env: sc})
				continue

			case ast.SFDambda:
				params, body, err := parseCallableForm(top.remaining, top.form)
				if err != nil {
					return nil, err
				}
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, &ast.Dambda{Params: params, Body: body})
				continue

			case ast.SFRacro:
				params, body, err := parseCallableForm(top.remaining, top.form)
				if err != nil {
					return nil, err
				}
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, &ast.Racro{Params: params, Body: body})
				continue

			case ast.SFDefmacro:
				args, err := expectArgs(top.remaining, 3, top.form)
				if err != nil {
					return nil, err
				}
				name, ok := args[0].(ast.Symbol)
				if !ok || !ast.IsSymbol(name) {
					return nil, fmt.Errorf("%w: defmacro name must be a symbol, got %s in %s", ErrType, formatForm(args[0]), formatForm(top.form))
				}
				paramsTail, err := ast.Cons(args[1], mustConsVal(args[2], ast.Nil))
				if err != nil {
					return nil, err
				}
				params, body, err := parseCallableForm(paramsTail, top.form)
				if err != nil {
					return nil, err
				}
				if err := e.macros.Define(name, &ast.Lambda{Params: params, Body: body, Env: top.scope}); err != nil {
					return nil, fmt.Errorf("in %s: %w", formatForm(top.form), err)
				}
				stack = stack[:len(stack)-1]
				stack[len(stack)-1].evaled = append(stack[len(stack)-1].evaled, ast.Nil)
				continue
			}
		}

		// Case 3: consume the next item from top.remaining.
		item, err := ast.Car(top.remaining)
		if err != nil {
			return nil, err
		}
		nextRem, err := ast.Cdr(top.remaining)
		if err != nil {
			return nil, err
		}
		top.remaining = nextRem

		if sf, ok := headOp.(ast.SpecialForm); ok {
			switch sf {
			case ast.SFDef, ast.SFSet:
				if len(top.evaled) == 3 {
					if err := bindPair(top.scope, top.evaled[1].(ast.Symbol), top.evaled[2], sf == ast.SFSet, top.form); err != nil {
						return nil, err
					}
					top.evaled = top.evaled[:1]
				}
				if len(top.evaled) == 1 {
					sym, ok := item.(ast.Symbol)
					if !ok || !ast.IsSymbol(sym) {
						return nil, fmt.Errorf("%w: expected symbol name, got %s in %s", ErrType, formatForm(item), formatForm(top.form))
					}
					top.evaled = append(top.evaled, sym)
					continue
				}
				if err := pushExpr(item, top.scope); err != nil {
					return nil, err
				}
				continue

			case ast.SFCond:
				top.sawCond = true
				if len(top.evaled) == 1 && ast.IsNil(top.remaining) {
					sc := top.scope
					stack = stack[:len(stack)-1]
					if err := pushExpr(item, sc); err != nil {
						return nil, err
					}
					continue
				}
				if len(top.evaled) == 2 {
					b, ok := top.evaled[1].(ast.Bool)
					if !ok {
						return nil, fmt.Errorf("%w: cond condition must be bool, got %s in %s", ErrType, typeOfSafe(top.evaled[1]), formatForm(top.form))
					}
					if bool(b) {
						sc := top.scope
						stack = stack[:len(stack)-1]
						if err := pushExpr(item, sc); err != nil {
							return nil, err
						}
					} else {
						top.evaled = top.evaled[:1]
					}
					continue
				}
				if err := pushExpr(item, top.scope); err != nil {
					return nil, err
				}
				continue

			case ast.SFDo:
				if ast.IsNil(top.remaining) {
					sc := top.scope
					stack = stack[:len(stack)-1]
					if err := pushExpr(item, sc); err != nil {
						return nil, err
					}
					continue
				}
				top.evaled = top.evaled[:1]
				if err := pushExpr(item, top.scope); err != nil {
					return nil, err
				}
				continue
			}
		}

		if err := pushExpr(item, top.scope); err != nil {
			return nil, err
		}
	}

	return stack[0].evaled[0], nil
}

func bindEvaluatedArgs(params *ast.List, vals []ast.Value, targetScope ast.Environment) (*ast.List, bool, error) {
	pCur := params
	idx := 0
	for {
		if ast.IsNil(pCur) {
			restList := ast.Nil
			for i := len(vals) - 1; i >= idx; i-- {
				var err error
				restList, err = ast.Cons(vals[i], restList)
				if err != nil {
					return nil, false, err
				}
			}
			if err := targetScope.Define(restArgsSym, restList); err != nil {
				return nil, false, err
			}
			return ast.Nil, false, nil
		}
		if idx >= len(vals) {
			return pCur, true, nil
		}
		pVal, err := ast.Car(pCur)
		if err != nil {
			return nil, false, err
		}
		if err := targetScope.Define(pVal.(ast.Symbol), vals[idx]); err != nil {
			return nil, false, err
		}
		idx++
		pCur, err = ast.Cdr(pCur)
		if err != nil {
			return nil, false, err
		}
	}
}

func expandRacroTail(fn *ast.Racro, tail *ast.List, form ast.Value) (*ast.Racro, ast.Value, bool, error) {
	subEnv := env.New(env.Config{})
	pCur := fn.Params
	aCur := tail

	for {
		if ast.IsNil(pCur) {
			if err := subEnv.Define(restArgsSym, aCur); err != nil {
				return nil, nil, false, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			break
		}
		if ast.IsNil(aCur) {
			expandedBody, err := racroExpand(fn.Body, subEnv)
			if err != nil {
				return nil, nil, false, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			return &ast.Racro{Params: pCur, Body: expandedBody}, nil, true, nil
		}

		pVal, err := ast.Car(pCur)
		if err != nil {
			return nil, nil, false, err
		}
		aRaw, err := ast.Car(aCur)
		if err != nil {
			return nil, nil, false, err
		}
		if err := subEnv.Define(pVal.(ast.Symbol), aRaw); err != nil {
			return nil, nil, false, fmt.Errorf("in %s: %w", formatForm(form), err)
		}

		pCur, err = ast.Cdr(pCur)
		if err != nil {
			return nil, nil, false, err
		}
		aCur, err = ast.Cdr(aCur)
		if err != nil {
			return nil, nil, false, err
		}
	}

	expanded, err := racroExpand(fn.Body, subEnv)
	if err != nil {
		return nil, nil, false, fmt.Errorf("in %s: %w", formatForm(form), err)
	}
	return nil, expanded, false, nil
}

func bindPair(scope ast.Environment, sym ast.Symbol, val ast.Value, isSet bool, form ast.Value) error {
	if isSet {
		if err := scope.Set(sym, val); err != nil {
			return fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return nil
	}
	if err := scope.Define(sym, val); err != nil {
		return fmt.Errorf("in %s: %w", formatForm(form), err)
	}
	return nil
}

func (e *Evaluator) applyVec(vec []ast.Value, form ast.Value, scope ast.Environment) (ast.Value, error) {
	if len(vec) == 0 {
		return ast.Nil, nil
	}
	head := vec[0]
	args := vec[1:]

	switch h := head.(type) {
	case ast.Op:
		if len(args) == 0 {
			return nil, fmt.Errorf("%w: operator without arguments in %s", ErrArity, formatForm(form))
		}
		acc := args[0]
		switch h {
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
		for _, arg := range args[1:] {
			var err error
			acc, err = applyBinaryOp(h, acc, arg, form)
			if err != nil {
				return nil, err
			}
		}
		return acc, nil

	case ast.Pred:
		if len(args) == 0 {
			return nil, fmt.Errorf("%w: predicate without arguments in %s", ErrArity, formatForm(form))
		}
		for i := 1; i < len(args); i++ {
			ok, err := applyBinaryPred(h, args[i-1], args[i], form)
			if err != nil {
				return nil, err
			}
			if !ok {
				return ast.Bool(false), nil
			}
		}
		return ast.Bool(true), nil

	case ast.SpecialForm:
		switch h {
		case ast.SFTypeof:
			if len(args) != 1 {
				return nil, fmt.Errorf("%w: expected 1 argument(s), got %d in %s", ErrArity, len(args), formatForm(form))
			}
			name, err := ast.TypeName(args[0])
			if err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			return ast.String(name), nil

		case ast.SFCons:
			if len(args) != 2 {
				return nil, fmt.Errorf("%w: expected 2 argument(s), got %d in %s", ErrArity, len(args), formatForm(form))
			}
			res, err := ast.Cons(args[0], args[1])
			if err != nil {
				return nil, fmt.Errorf("%w: %v in %s", ErrType, err, formatForm(form))
			}
			return res, nil

		case ast.SFCar:
			if len(args) != 1 {
				return nil, fmt.Errorf("%w: expected 1 argument(s), got %d in %s", ErrArity, len(args), formatForm(form))
			}
			if !ast.IsList(args[0]) {
				if e.opts.ImplicitListInterface {
					return args[0], nil
				}
				return nil, fmt.Errorf("%w: car expects list, got %s in %s", ErrType, typeOfSafe(args[0]), formatForm(form))
			}
			res, err := ast.Car(args[0])
			if err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			return res, nil

		case ast.SFCdr:
			if len(args) != 1 {
				return nil, fmt.Errorf("%w: expected 1 argument(s), got %d in %s", ErrArity, len(args), formatForm(form))
			}
			if !ast.IsList(args[0]) {
				if e.opts.ImplicitListInterface {
					return ast.Nil, nil
				}
				return nil, fmt.Errorf("%w: cdr expects list, got %s in %s", ErrType, typeOfSafe(args[0]), formatForm(form))
			}
			res, err := ast.Cdr(args[0])
			if err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			return res, nil

		case ast.SFSymbol:
			if len(args) != 1 {
				return nil, fmt.Errorf("%w: expected 1 argument(s), got %d in %s", ErrArity, len(args), formatForm(form))
			}
			text, err := ast.Repr(args[0])
			if err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			sym, err := ast.NewSymbol(text)
			if err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			return sym, nil

		case ast.SFPrint:
			parts, err := formatDisplayValues(args, form)
			if err != nil {
				return nil, err
			}
			if _, err := fmt.Fprintln(e.out, strings.Join(parts, " ")); err != nil {
				return nil, fmt.Errorf("print in %s: %w", formatForm(form), err)
			}
			return ast.Nil, nil

		case ast.SFRead:
			return e.readWithPromptValues(args, form)

		case ast.SFPanic:
			parts, err := formatDisplayValues(args, form)
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("%w: %s", ErrPanic, strings.Join(parts, " "))
		}
	}

	return nil, fmt.Errorf("%w: %s in %s", ErrNotCallable, formatForm(head), formatForm(form))
}

func formatDisplayValues(vals []ast.Value, form ast.Value) ([]string, error) {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		text, err := ast.Repr(v)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		parts = append(parts, text)
	}
	return parts, nil
}
