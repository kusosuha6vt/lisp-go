package eval

import (
	"fmt"

	"lisp-go/internal/ast"
	"lisp-go/internal/env"
)

// MacroExpand runs compile-time macro expansion over expr using macros
// registered via defmacro. Macros only expand when they appear in the head
// position of a list; unchanged lists are returned as-is to avoid allocation.
func (e *Evaluator) MacroExpand(expr ast.Value) (ast.Value, error) {
	if !ast.IsList(expr) || ast.IsNil(expr) {
		return expr, nil
	}

	list := expr.(*ast.List)
	head, err := ast.Car(list)
	if err != nil {
		return nil, err
	}

	if sym, ok := head.(ast.Symbol); ok {
		if macroVal, err := e.macros.Get(sym); err == nil {
			if macroFn, ok := macroVal.(*ast.Lambda); ok {
				return e.expandMacroCall(macroFn, list)
			}
		}
	}

	return e.mapListExpand(list)
}

func (e *Evaluator) expandMacroCall(macroFn *ast.Lambda, form *ast.List) (ast.Value, error) {
	tail, err := ast.Cdr(form)
	if err != nil {
		return nil, err
	}

	macroScope := e.global.Child()
	pCur := macroFn.Params
	aCur := tail

	for {
		if ast.IsNil(pCur) {
			expandedRest, err := e.mapListExpand(aCur)
			if err != nil {
				return nil, err
			}
			if err := macroScope.Define(restArgsSym, expandedRest); err != nil {
				return nil, err
			}
			break
		}
		if ast.IsNil(aCur) {
			return nil, fmt.Errorf("%w: cannot partially apply macro in %s", ErrArity, formatForm(form))
		}

		pVal, err := ast.Car(pCur)
		if err != nil {
			return nil, err
		}
		aRaw, err := ast.Car(aCur)
		if err != nil {
			return nil, err
		}
		aExpanded, err := e.MacroExpand(aRaw)
		if err != nil {
			return nil, err
		}
		if err := macroScope.Define(pVal.(ast.Symbol), aExpanded); err != nil {
			return nil, err
		}

		pCur, err = ast.Cdr(pCur)
		if err != nil {
			return nil, err
		}
		aCur, err = ast.Cdr(aCur)
		if err != nil {
			return nil, err
		}
	}

	generated, err := e.EvalIn(macroFn.Body, macroScope)
	if err != nil {
		return nil, fmt.Errorf("macroexpand %s: %w", formatForm(form), err)
	}
	return e.MacroExpand(generated)
}

func (e *Evaluator) mapListExpand(list *ast.List) (*ast.List, error) {
	if ast.IsNil(list) {
		return ast.Nil, nil
	}

	var elems []ast.Value
	changed := false
	for cur := list; !ast.IsNil(cur); {
		item, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		expanded, err := e.MacroExpand(item)
		if err != nil {
			return nil, err
		}
		if !sameValue(item, expanded) {
			changed = true
		}
		elems = append(elems, expanded)
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}

	if !changed {
		return list, nil
	}

	out := ast.Nil
	for i := len(elems) - 1; i >= 0; i-- {
		var err error
		out, err = ast.Cons(elems[i], out)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func sameValue(a, b ast.Value) bool {
	if la, ok := a.(*ast.List); ok {
		lb, okB := b.(*ast.List)
		return okB && la == lb
	}
	return ast.Equal(a, b)
}

func (e *Evaluator) callRacro(fn *ast.Racro, tail *ast.List, form ast.Value, callScope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	subEnv := env.New(env.Config{})
	pCur := fn.Params
	aCur := tail

	for {
		if ast.IsNil(pCur) {
			if err := subEnv.Define(restArgsSym, aCur); err != nil {
				return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			break
		}
		if ast.IsNil(aCur) {
			expandedBody, err := racroExpand(fn.Body, subEnv)
			if err != nil {
				return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
			return &ast.Racro{Params: pCur, Body: expandedBody}, nil, nil
		}

		pVal, err := ast.Car(pCur)
		if err != nil {
			return nil, nil, err
		}
		aRaw, err := ast.Car(aCur)
		if err != nil {
			return nil, nil, err
		}
		if err := subEnv.Define(pVal.(ast.Symbol), aRaw); err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}

		pCur, err = ast.Cdr(pCur)
		if err != nil {
			return nil, nil, err
		}
		aCur, err = ast.Cdr(aCur)
		if err != nil {
			return nil, nil, err
		}
	}

	expanded, err := racroExpand(fn.Body, subEnv)
	if err != nil {
		return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
	}
	return e.evalWithStrict(expanded, callScope, strict)
}

// racroExpand substitutes symbols bound in subEnv while leaving unknown symbols
// untouched (even when AutoQuoting is disabled).
func racroExpand(expr ast.Value, subEnv ast.Environment) (ast.Value, error) {
	if sym, ok := expr.(ast.Symbol); ok {
		if val, err := subEnv.Get(sym); err == nil {
			return val, nil
		}
		return sym, nil
	}

	if !ast.IsList(expr) || ast.IsNil(expr) {
		return expr, nil
	}

	list := expr.(*ast.List)
	var elems []ast.Value
	for cur := list; !ast.IsNil(cur); {
		item, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		sub, err := racroExpand(item, subEnv)
		if err != nil {
			return nil, err
		}
		elems = append(elems, sub)
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}

	out := ast.Nil
	for i := len(elems) - 1; i >= 0; i-- {
		var err error
		out, err = ast.Cons(elems[i], out)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
