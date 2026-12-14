// Package eval implements the core Lisp AST evaluator.
// At this stage (stateless calculator), there is no environment or user-defined
// functions yet — only primitives, variadic operators/predicates, and core special forms.
package eval

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"lisp-go/internal/ast"
	"lisp-go/internal/parser"
)

// Options configures evaluator behavior.
type Options struct {
	// ImplicitListInterface, when true, lets car/cdr treat non-list atoms as
	// single-element lists: (car x) -> x, (cdr x) -> nil.
	ImplicitListInterface bool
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

// Evaluator evaluates Lisp AST values.
type Evaluator struct {
	opts Options
	in   *bufio.Reader
	out  io.Writer
}

// New constructs an Evaluator with os.Stdin/os.Stdout by default.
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
	return e
}

// Eval evaluates a single AST value and returns the resulting AST value.
func (e *Evaluator) Eval(expr ast.Value) (ast.Value, error) {
	if expr == nil {
		return nil, ast.ErrInvalidValue
	}

	if !ast.IsList(expr) {
		return expr, nil
	}
	if ast.IsNil(expr) {
		return ast.Nil, nil
	}

	rawHead, err := ast.Car(expr)
	if err != nil {
		return nil, err
	}
	tail, err := ast.Cdr(expr)
	if err != nil {
		return nil, err
	}

	head, err := e.Eval(rawHead)
	if err != nil {
		return nil, err
	}

	switch h := head.(type) {
	case ast.Op:
		return e.evalOp(h, tail, expr)
	case ast.Pred:
		return e.evalPred(h, tail, expr)
	case ast.SpecialForm:
		return e.evalSpecialForm(h, tail, expr)
	default:
		return nil, fmt.Errorf("%w: %s in %s", ErrNotCallable, formatForm(head), formatForm(expr))
	}
}

func (e *Evaluator) evalSpecialForm(sf ast.SpecialForm, tail *ast.List, form ast.Value) (ast.Value, error) {
	switch sf {
	case ast.SFQuote:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, err
		}
		return args[0], nil

	case ast.SFTypeof:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, err
		}
		val, err := e.Eval(args[0])
		if err != nil {
			return nil, err
		}
		name, err := ast.TypeName(val)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return ast.String(name), nil

	case ast.SFCons:
		args, err := expectArgs(tail, 2, form)
		if err != nil {
			return nil, err
		}
		head, err := e.Eval(args[0])
		if err != nil {
			return nil, err
		}
		rest, err := e.Eval(args[1])
		if err != nil {
			return nil, err
		}
		res, err := ast.Cons(head, rest)
		if err != nil {
			return nil, fmt.Errorf("%w: %v in %s", ErrType, err, formatForm(form))
		}
		return res, nil

	case ast.SFCar:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, err
		}
		arg, err := e.Eval(args[0])
		if err != nil {
			return nil, err
		}
		if !ast.IsList(arg) {
			if e.opts.ImplicitListInterface {
				return arg, nil
			}
			return nil, fmt.Errorf("%w: car expects list, got %s in %s", ErrType, typeOfSafe(arg), formatForm(form))
		}
		res, err := ast.Car(arg)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return res, nil

	case ast.SFCdr:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, err
		}
		arg, err := e.Eval(args[0])
		if err != nil {
			return nil, err
		}
		if !ast.IsList(arg) {
			if e.opts.ImplicitListInterface {
				return ast.Nil, nil
			}
			return nil, fmt.Errorf("%w: cdr expects list, got %s in %s", ErrType, typeOfSafe(arg), formatForm(form))
		}
		res, err := ast.Cdr(arg)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return res, nil

	case ast.SFCond:
		return e.evalCond(tail, form)

	case ast.SFEval:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, err
		}
		tree, err := e.Eval(args[0])
		if err != nil {
			return nil, err
		}
		return e.Eval(tree)

	case ast.SFSymbol:
		args, err := expectArgs(tail, 1, form)
		if err != nil {
			return nil, err
		}
		val, err := e.Eval(args[0])
		if err != nil {
			return nil, err
		}
		text, err := ast.Repr(val)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		sym, err := ast.NewSymbol(text)
		if err != nil {
			return nil, fmt.Errorf("in %s: %w", formatForm(form), err)
		}
		return sym, nil

	case ast.SFDo:
		return e.evalDo(tail)

	case ast.SFPrint:
		return e.evalPrint(tail, form)

	case ast.SFRead:
		return e.evalRead(tail, form)

	default:
		return nil, fmt.Errorf("%w: unsupported special form %s", ErrNotCallable, formatForm(form))
	}
}

func (e *Evaluator) evalCond(tail *ast.List, form ast.Value) (ast.Value, error) {
	if ast.IsNil(tail) {
		return nil, fmt.Errorf("%w: empty cond in %s", ErrArity, formatForm(form))
	}

	cur := tail
	for !ast.IsNil(cur) {
		first, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		afterFirst, err := ast.Cdr(cur)
		if err != nil {
			return nil, err
		}

		// Single remaining expression is the else branch.
		if ast.IsNil(afterFirst) {
			return e.Eval(first)
		}

		condVal, err := e.Eval(first)
		if err != nil {
			return nil, err
		}
		b, ok := condVal.(ast.Bool)
		if !ok {
			return nil, fmt.Errorf("%w: cond condition must be bool, got %s in %s", ErrType, typeOfSafe(condVal), formatForm(form))
		}

		branch, err := ast.Car(afterFirst)
		if err != nil {
			return nil, err
		}
		if bool(b) {
			return e.Eval(branch)
		}

		cur, err = ast.Cdr(afterFirst)
		if err != nil {
			return nil, err
		}
	}

	return nil, fmt.Errorf("%w in %s", ErrNoMatchingCondBranch, formatForm(form))
}

func (e *Evaluator) evalDo(tail *ast.List) (ast.Value, error) {
	var result ast.Value = ast.Nil
	cur := tail
	for !ast.IsNil(cur) {
		raw, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		result, err = e.Eval(raw)
		if err != nil {
			return nil, err
		}
		cur, err = ast.Cdr(cur)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (e *Evaluator) evalPrint(tail *ast.List, form ast.Value) (ast.Value, error) {
	parts, err := e.evalDisplayArgs(tail, form)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintln(e.out, strings.Join(parts, " ")); err != nil {
		return nil, fmt.Errorf("print in %s: %w", formatForm(form), err)
	}
	return ast.Nil, nil
}

func (e *Evaluator) evalRead(tail *ast.List, form ast.Value) (ast.Value, error) {
	if !ast.IsNil(tail) {
		parts, err := e.evalDisplayArgs(tail, form)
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

func (e *Evaluator) evalDisplayArgs(tail *ast.List, form ast.Value) ([]string, error) {
	var parts []string
	cur := tail
	for !ast.IsNil(cur) {
		raw, err := ast.Car(cur)
		if err != nil {
			return nil, err
		}
		val, err := e.Eval(raw)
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

// expectArgs collects exactly count arguments from tail, reporting the enclosing
// form in any arity error.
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
