// Package eval implements the Lisp AST evaluator with hierarchical environments,
// lexical closures (lambda), and dynamic functions (dambda).
package eval

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"lisp-go/internal/ast"
	"lisp-go/internal/env"
	"lisp-go/internal/parser"
)

var restArgsSym = mustSym("rest-args")

func mustSym(name string) ast.Symbol {
	s, err := ast.NewSymbol(name)
	if err != nil {
		panic(err)
	}
	return s
}

func mustConsVal(head, tail ast.Value) *ast.List {
	l, err := ast.Cons(head, tail)
	if err != nil {
		panic(err)
	}
	return l
}

// Options configures evaluator and environment behavior.
type Options struct {
	// ImplicitListInterface lets car/cdr treat non-list atoms as 1-element lists.
	ImplicitListInterface bool
	// AutoQuoting returns unbound symbols as themselves instead of raising an error.
	AutoQuoting bool
	// ImmutableMode forbids set! and re-defining an existing binding in the same scope.
	ImmutableMode bool
	// EvalIter selects the explicit-stack iterative evaluator instead of recursive TCO eval.
	EvalIter bool
}

// Option is a functional option for configuring an Evaluator.
type Option func(*Evaluator)

// WithIO configures custom input and output streams used by print and read.
// If in is already a *bufio.Reader, it is reused directly to avoid double buffering.
func WithIO(in io.Reader, out io.Writer) Option {
	return func(e *Evaluator) {
		if in != nil {
			if br, ok := in.(*bufio.Reader); ok {
				e.in = br
			} else {
				e.in = bufio.NewReader(in)
			}
		}
		if out != nil {
			e.out = out
		}
	}
}

// WithImplicitListInterface enables or disables treating atoms as 1-element lists in car/cdr.
func WithImplicitListInterface(enabled bool) Option {
	return func(e *Evaluator) {
		e.opts.ImplicitListInterface = enabled
	}
}

// WithAutoQuoting enables or disables returning unbound symbols as themselves.
func WithAutoQuoting(enabled bool) Option {
	return func(e *Evaluator) {
		e.opts.AutoQuoting = enabled
	}
}

// WithImmutableMode forbids set! and re-defining an existing name in the same scope.
func WithImmutableMode(enabled bool) Option {
	return func(e *Evaluator) {
		e.opts.ImmutableMode = enabled
	}
}

// WithEvalIter selects the iterative explicit-stack evaluator.
func WithEvalIter(enabled bool) Option {
	return func(e *Evaluator) {
		e.opts.EvalIter = enabled
	}
}

// SetEvalIter switches between iterative and recursive TCO evaluation at runtime.
func (e *Evaluator) SetEvalIter(enabled bool) {
	e.opts.EvalIter = enabled
}

// EvalIterEnabled reports whether the iterative evaluator is active.
func (e *Evaluator) EvalIterEnabled() bool {
	return e.opts.EvalIter
}

// Evaluator evaluates Lisp AST values in a root environment.
type Evaluator struct {
	opts   Options
	global *env.Env
	macros *env.Env
	in     *bufio.Reader
	out    io.Writer
}

// New constructs an Evaluator with fresh global and macro environments.
func New(opts ...Option) *Evaluator {
	e := &Evaluator{
		in:  bufio.NewReader(os.Stdin),
		out: os.Stdout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	e.global = env.New(env.Config{
		AutoQuoting:   e.opts.AutoQuoting,
		ImmutableMode: e.opts.ImmutableMode,
	})
	e.macros = env.New(env.Config{})
	return e
}

// GlobalEnv returns the evaluator's root environment.
func (e *Evaluator) GlobalEnv() ast.Environment {
	return e.global
}

// EvalSource parses and evaluates all top-level expressions in src sequentially,
// returning the value of the last expression (or ast.Nil if src has no expressions).
func (e *Evaluator) EvalSource(src string) (ast.Value, error) {
	exprs, err := parser.ParseAll(src)
	if err != nil {
		return nil, err
	}
	var last ast.Value = ast.Nil
	for _, expr := range exprs {
		expanded, err := e.MacroExpand(expr)
		if err != nil {
			return nil, err
		}
		last, err = e.Eval(expanded)
		if err != nil {
			return nil, err
		}
	}
	return last, nil
}

// LoadFile reads a UTF-8 Lisp source file and evaluates it in the global environment.
func (e *Evaluator) LoadFile(path string) (ast.Value, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return e.EvalSource(string(data))
}

// lazyCall is an internal trampoline thunk representing a deferred tail call.
// It is intentionally NOT an ast.Value so it can never leak into user ASTs.
type lazyCall struct {
	expr  ast.Value
	scope ast.Environment
}

// Eval evaluates expr in the evaluator's global environment.
func (e *Evaluator) Eval(expr ast.Value) (ast.Value, error) {
	return e.EvalIn(expr, e.global)
}

// EvalIn evaluates expr strictly in the specified environment using the active engine.
func (e *Evaluator) EvalIn(expr ast.Value, scope ast.Environment) (ast.Value, error) {
	if e.opts.EvalIter {
		return e.EvalIter(expr, scope)
	}
	val, _, err := e.evalWithStrict(expr, scope, true)
	return val, err
}

func (e *Evaluator) evalWithStrict(expr ast.Value, scope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	if expr == nil {
		return nil, nil, ast.ErrInvalidValue
	}

	if sym, ok := expr.(ast.Symbol); ok {
		val, err := scope.Get(sym)
		return val, nil, err
	}

	if !ast.IsList(expr) {
		return expr, nil, nil
	}
	if ast.IsNil(expr) {
		return ast.Nil, nil, nil
	}

	rawHead, err := ast.Car(expr)
	if err != nil {
		return nil, nil, err
	}
	tail, err := ast.Cdr(expr)
	if err != nil {
		return nil, nil, err
	}

	head, err := e.EvalIn(rawHead, scope)
	if err != nil {
		return nil, nil, err
	}

	switch h := head.(type) {
	case ast.Op:
		val, err := e.evalOp(h, tail, expr, scope)
		return val, nil, err
	case ast.Pred:
		val, err := e.evalPred(h, tail, expr, scope)
		return val, nil, err
	case ast.SpecialForm:
		return e.evalSpecialForm(h, tail, expr, scope, strict)
	case *ast.Lambda:
		return e.callLambda(h, tail, expr, scope, strict)
	case *ast.Dambda:
		return e.callDambda(h, tail, expr, scope, strict)
	case *ast.Racro:
		return e.callRacro(h, tail, expr, scope, strict)
	default:
		return nil, nil, fmt.Errorf("%w: %s in %s", ErrNotCallable, formatForm(head), formatForm(expr))
	}
}

func (e *Evaluator) evalSpecialForm(sf ast.SpecialForm, tail *ast.List, form ast.Value, scope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	switch sf {
	case ast.SFQuote:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, nil, err
		}
		return args[0], nil, nil

	case ast.SFTypeof:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, nil, err
		}
		val, err := e.EvalIn(args[0], scope)
		if err != nil {
			return nil, nil, err
		}
		name, err := ast.TypeName(val)
		if err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return ast.String(name), nil, nil

	case ast.SFCons:
		args, err := expectArgs(tail, 2, form)
		if err != nil {
			return nil, nil, err
		}
		head, err := e.EvalIn(args[0], scope)
		if err != nil {
			return nil, nil, err
		}
		rest, err := e.EvalIn(args[1], scope)
		if err != nil {
			return nil, nil, err
		}
		res, err := ast.Cons(head, rest)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v in %s", ErrType, err, formatForm(form))
		}
		return res, nil, nil

	case ast.SFCar:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, nil, err
		}
		arg, err := e.EvalIn(args[0], scope)
		if err != nil {
			return nil, nil, err
		}
		if !ast.IsList(arg) {
			if e.opts.ImplicitListInterface {
				return arg, nil, nil
			}
			return nil, nil, fmt.Errorf("%w: car expects list, got %s in %s", ErrType, typeOfSafe(arg), formatForm(form))
		}
		res, err := ast.Car(arg)
		if err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return res, nil, nil

	case ast.SFCdr:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, nil, err
		}
		arg, err := e.EvalIn(args[0], scope)
		if err != nil {
			return nil, nil, err
		}
		if !ast.IsList(arg) {
			if e.opts.ImplicitListInterface {
				return ast.Nil, nil, nil
			}
			return nil, nil, fmt.Errorf("%w: cdr expects list, got %s in %s", ErrType, typeOfSafe(arg), formatForm(form))
		}
		res, err := ast.Cdr(arg)
		if err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return res, nil, nil

	case ast.SFCond:
		return e.evalCond(tail, form, scope, strict)

	case ast.SFEval:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, nil, err
		}
		tree, err := e.EvalIn(args[0], scope)
		if err != nil {
			return nil, nil, err
		}
		return e.evalWithStrict(tree, scope, strict)

	case ast.SFSymbol:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, nil, err
		}
		val, err := e.EvalIn(args[0], scope)
		if err != nil {
			return nil, nil, err
		}
		text, err := ast.Repr(val)
		if err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		sym, err := ast.NewSymbol(text)
		if err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return sym, nil, nil

	case ast.SFDo:
		return e.evalDo(tail, scope, strict)

	case ast.SFPrint:
		val, err := e.evalPrint(tail, form, scope)
		return val, nil, err

	case ast.SFRead:
		val, err := e.evalRead(tail, form, scope)
		return val, nil, err

	case ast.SFDef:
		val, err := e.evalBindPairs(tail, form, scope, false)
		return val, nil, err

	case ast.SFSet:
		val, err := e.evalBindPairs(tail, form, scope, true)
		return val, nil, err

	case ast.SFLambda:
		params, body, err := parseCallableForm(tail, form)
		if err != nil {
			return nil, nil, err
		}
		return &ast.Lambda{Params: params, Body: body, Env: scope}, nil, nil

	case ast.SFDambda:
		params, body, err := parseCallableForm(tail, form)
		if err != nil {
			return nil, nil, err
		}
		return &ast.Dambda{Params: params, Body: body}, nil, nil

	case ast.SFRacro:
		params, body, err := parseCallableForm(tail, form)
		if err != nil {
			return nil, nil, err
		}
		return &ast.Racro{Params: params, Body: body}, nil, nil

	case ast.SFDefmacro:
		args, err := expectArgs(tail, 3, form)
		if err != nil {
			return nil, nil, err
		}
		name, ok := args[0].(ast.Symbol)
		if !ok || !ast.IsSymbol(name) {
			return nil, nil, fmt.Errorf("%w: defmacro name must be a symbol, got %s in %s", ErrType, formatForm(args[0]), formatForm(form))
		}
		paramsTail, err := ast.Cons(args[1], mustConsVal(args[2], ast.Nil))
		if err != nil {
			return nil, nil, err
		}
		params, body, err := parseCallableForm(paramsTail, form)
		if err != nil {
			return nil, nil, err
		}
		if err := e.macros.Define(name, &ast.Lambda{Params: params, Body: body, Env: scope}); err != nil {
			return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return ast.Nil, nil, nil

	case ast.SFPanic:
		parts, err := e.evalDisplayArgs(tail, form, scope)
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("%w: %s", ErrPanic, strings.Join(parts, " "))

	default:
		return nil, nil, fmt.Errorf("%w: unsupported special form %s", ErrNotCallable, formatForm(form))
	}
}

func (e *Evaluator) evalBindPairs(tail *ast.List, form ast.Value, scope ast.Environment, isSet bool) (ast.Value, error) {
	cur := tail
	for !ast.IsNil(cur) {
		rawName, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		sym, ok := rawName.(ast.Symbol)
		if !ok || !ast.IsSymbol(sym) {
			return nil, fmt.Errorf("%w: expected symbol name, got %s in %s", ErrType, formatForm(rawName), formatForm(form))
		}

		afterName, err := ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
		if ast.IsNil(afterName) {
			return nil, fmt.Errorf("%w: expected name-value pairs in %s", ErrArity, formatForm(form))
		}

		rawVal, err := ast.Car(afterName)
		if err != nil {
			return nil, err
		}
		val, err := e.EvalIn(rawVal, scope)
		if err != nil {
			return nil, err
		}

		if isSet {
			if err := scope.Set(sym, val); err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
		} else {
			if err := scope.Define(sym, val); err != nil {
				return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
			}
		}

		cur, err = ast.Cdr(afterName)
		if err != nil {
			return nil, err
		}
	}
	return ast.Nil, nil
}

func parseCallableForm(tail *ast.List, form ast.Value) (*ast.List, ast.Value, error) {
	args, err := expectArgs(tail, 2, form)
	if err != nil {
		return nil, nil, err
	}
	params, ok := args[0].(*ast.List)
	if !ok || !ast.IsList(params) {
		return nil, nil, fmt.Errorf("%w: parameter list must be a list, got %s in %s", ErrType, formatForm(args[0]), formatForm(form))
	}
	// Validate every parameter is a symbol without mutating params.
	for cur := params; !ast.IsNil(cur); {
		p, err := ast.Car(cur)
		if err != nil {
			return nil, nil, err
		}
		if !ast.IsSymbol(p) {
			return nil, nil, fmt.Errorf("%w: parameter must be a symbol, got %s in %s", ErrType, formatForm(p), formatForm(form))
		}
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, nil, err
		}
	}
	return params, args[1], nil
}

func (e *Evaluator) callLambda(fn *ast.Lambda, tail *ast.List, form ast.Value, callScope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	newScope := fn.Env.Child()
	remParams, partial, err := e.bindCallArgs(fn.Params, tail, callScope, newScope)
	if err != nil {
		return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
	}
	if partial {
		return &ast.Lambda{Params: remParams, Body: fn.Body, Env: newScope}, nil, nil
	}
	return e.trampoline(&lazyCall{expr: fn.Body, scope: newScope}, strict)
}

func (e *Evaluator) callDambda(fn *ast.Dambda, tail *ast.List, form ast.Value, callScope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	newScope := callScope.Child()
	_, partial, err := e.bindCallArgs(fn.Params, tail, callScope, newScope)
	if err != nil {
		return nil, nil, fmt.Errorf("in %s: %w", formatForm(form), err)
	}
	if partial {
		return nil, nil, fmt.Errorf("%w: partial application is not supported for dambda in %s", ErrArity, formatForm(form))
	}
	return e.trampoline(&lazyCall{expr: fn.Body, scope: newScope}, strict)
}

func (e *Evaluator) trampoline(lc *lazyCall, strict bool) (ast.Value, *lazyCall, error) {
	if !strict {
		return nil, lc, nil
	}
	for lc != nil {
		val, next, err := e.evalWithStrict(lc.expr, lc.scope, false)
		if err != nil {
			return nil, nil, err
		}
		if next == nil {
			return val, nil, nil
		}
		lc = next
	}
	return ast.Nil, nil, nil
}

// bindCallArgs evaluates call arguments in callScope and binds them into targetScope.
// If arguments run out before params, it returns (remainingParams, true, nil).
// If params run out first, extra evaluated arguments are bound to rest-args.
func (e *Evaluator) bindCallArgs(params, args *ast.List, callScope, targetScope ast.Environment) (*ast.List, bool, error) {
	pCur := params
	aCur := args

	for {
		if ast.IsNil(pCur) {
			var extras []ast.Value
			for !ast.IsNil(aCur) {
				rawArg, err := ast.Car(aCur)
				if err != nil {
					return nil, false, err
				}
				val, err := e.EvalIn(rawArg, callScope)
				if err != nil {
					return nil, false, err
				}
				extras = append(extras, val)
				aCur, err = ast.Cdr(aCur)
				if err != nil {
					return nil, false, err
				}
			}

			restList := ast.Nil
			for i := len(extras) - 1; i >= 0; i-- {
				var err error
				restList, err = ast.Cons(extras[i], restList)
				if err != nil {
					return nil, false, err
				}
			}
			if err := targetScope.Define(restArgsSym, restList); err != nil {
				return nil, false, err
			}
			return ast.Nil, false, nil
		}

		if ast.IsNil(aCur) {
			return pCur, true, nil
		}

		pVal, err := ast.Car(pCur)
		if err != nil {
			return nil, false, err
		}
		aRaw, err := ast.Car(aCur)
		if err != nil {
			return nil, false, err
		}
		val, err := e.EvalIn(aRaw, callScope)
		if err != nil {
			return nil, false, err
		}
		if err := targetScope.Define(pVal.(ast.Symbol), val); err != nil {
			return nil, false, err
		}

		pCur, err = ast.Cdr(pCur)
		if err != nil {
			return nil, false, err
		}
		aCur, err = ast.Cdr(aCur)
		if err != nil {
			return nil, false, err
		}
	}
}

func (e *Evaluator) evalCond(tail *ast.List, form ast.Value, scope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	if ast.IsNil(tail) {
		return nil, nil, fmt.Errorf("%w: empty cond in %s", ErrArity, formatForm(form))
	}

	cur := tail
	for !ast.IsNil(cur) {
		first, err := ast.Car(cur)
		if err != nil {
			return nil, nil, err
		}
		afterFirst, err := ast.Cdr(cur)
		if err != nil {
			return nil, nil, err
		}

		if ast.IsNil(afterFirst) {
			return e.evalWithStrict(first, scope, strict)
		}

		condVal, err := e.EvalIn(first, scope)
		if err != nil {
			return nil, nil, err
		}
		b, ok := condVal.(ast.Bool)
		if !ok {
			return nil, nil, fmt.Errorf("%w: cond condition must be bool, got %s in %s", ErrType, typeOfSafe(condVal), formatForm(form))
		}

		branch, err := ast.Car(afterFirst)
		if err != nil {
			return nil, nil, err
		}
		if bool(b) {
			return e.evalWithStrict(branch, scope, strict)
		}

		cur, err = ast.Cdr(afterFirst)
		if err != nil {
			return nil, nil, err
		}
	}

	return nil, nil, fmt.Errorf("%w in %s", ErrNoMatchingCondBranch, formatForm(form))
}

func (e *Evaluator) evalDo(tail *ast.List, scope ast.Environment, strict bool) (ast.Value, *lazyCall, error) {
	if ast.IsNil(tail) {
		return ast.Nil, nil, nil
	}
	cur := tail
	for {
		raw, err := ast.Car(cur)
		if err != nil {
			return nil, nil, err
		}
		next, err := ast.Cdr(cur)
		if err != nil {
			return nil, nil, err
		}
		if ast.IsNil(next) {
			return e.evalWithStrict(raw, scope, strict)
		}
		if _, err := e.EvalIn(raw, scope); err != nil {
			return nil, nil, err
		}
		cur = next
	}
}

func (e *Evaluator) evalPrint(tail *ast.List, form ast.Value, scope ast.Environment) (ast.Value, error) {
	parts, err := e.evalDisplayArgs(tail, form, scope)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintln(e.out, strings.Join(parts, " ")); err != nil {
		return nil, fmt.Errorf("print in %s: %w", formatForm(form), err)
	}
	return ast.Nil, nil
}

func (e *Evaluator) evalRead(tail *ast.List, form ast.Value, scope ast.Environment) (ast.Value, error) {
	var vals []ast.Value
	for cur := tail; !ast.IsNil(cur); {
		raw, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		v, err := e.EvalIn(raw, scope)
		if err != nil {
			return nil, err
		}
		vals = append(vals, v)
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}
	return e.readWithPromptValues(vals, form)
}

func (e *Evaluator) readWithPromptValues(promptVals []ast.Value, form ast.Value) (ast.Value, error) {
	if len(promptVals) > 0 {
		parts, err := formatDisplayValues(promptVals, form)
		if err != nil {
			return nil, err
		}
		if _, err := fmt.Fprintln(e.out, strings.Join(parts, " ")); err != nil {
			return nil, fmt.Errorf("%w: writing prompt in %s: %v", ErrRead, formatForm(form), err)
		}
	}

	line, err := e.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || strings.TrimSpace(line) == "") {
		return nil, fmt.Errorf("%w in %s: %w", ErrRead, formatForm(form), err)
	}

	val, rest, err := parser.ParseOne(line)
	if err != nil {
		return nil, fmt.Errorf("%w in %s: %w", ErrRead, formatForm(form), err)
	}
	if extra, _, err := parser.ParseOne(rest); err == nil {
		return nil, fmt.Errorf("%w: trailing expression %s in %s", ErrRead, formatForm(extra), formatForm(form))
	} else if !errors.Is(err, parser.ErrEmptyInput) {
		return nil, fmt.Errorf("%w in %s: %w", ErrRead, formatForm(form), err)
	}

	return val, nil
}

func (e *Evaluator) evalDisplayArgs(tail *ast.List, form ast.Value, scope ast.Environment) ([]string, error) {
	var parts []string
	cur := tail
	for !ast.IsNil(cur) {
		raw, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		val, err := e.EvalIn(raw, scope)
		if err != nil {
			return nil, err
		}
		text, err := ast.Repr(val)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		parts = append(parts, text)
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}
	return parts, nil
}

func expectArgs(tail *ast.List, count int, form ast.Value) ([]ast.Value, error) {
	args := make([]ast.Value, 0, count)
	cur := tail
	for range count {
		if ast.IsNil(cur) {
			return nil, fmt.Errorf("%w: expected %d argument(s), got %d in %s", ErrArity, count, len(args), formatForm(form))
		}
		item, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		args = append(args, item)
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}
	if !ast.IsNil(cur) {
		return nil, fmt.Errorf("%w: expected %d argument(s), got too many in %s", ErrArity, count, formatForm(form))
	}
	return args, nil
}

func formatForm(v ast.Value) string {
	s, err := ast.Show(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return s
}

func typeOfSafe(v ast.Value) string {
	name, err := ast.TypeName(v)
	if err != nil {
		return fmt.Sprintf("%T", v)
	}
	return name
}
