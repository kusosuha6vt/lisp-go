package eval_test

import (
	"errors"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/env"
	"lisp-go/internal/eval"
	"lisp-go/stdlib"
)

func newWithStdlib(t *testing.T, opts ...eval.Option) *eval.Evaluator {
	t.Helper()
	ev := eval.New(opts...)
	if _, err := ev.EvalSource(stdlib.Source); err != nil {
		t.Fatalf("loading stdlib failed: %v", err)
	}
	return ev
}

func TestDefSetAndSequentialPairs(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def a 1 b (* a 10))
		(set! a (+ a 4) b (+ a b))
		(list a b)
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(5 15)" {
		t.Errorf("got %s, want (5 15)", got)
	}
}

func TestLambdaClosurePartialAndRestArgs(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def make-adder (lambda (k) (lambda (x) (+ x k))))
		(def add10 (make-adder 10))
		(def add2 ((lambda (x y) (+ x y)) 2))
		(def rest-fn (lambda (x) (cons x rest-args)))
		(list (add10 5) (add2 7) (rest-fn 1 2 3) (rest-fn 9))
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(15 9 (1 2 3) (9))" {
		t.Errorf("got %s, want (15 9 (1 2 3) (9))", got)
	}
}

func TestLexicalLambdaVsDynamicDambda(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def pi 3)
		(def lex (lambda (r) (* 2 pi r)))
		(def dyn (dambda (r) (* 2 pi r)))
		(def run-with-new-pi (lambda (fn) (do (def pi 10) (fn 1))))
		(list (run-with-new-pi lex) (run-with-new-pi dyn))
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(6 20)" {
		t.Errorf("got %s, want (6 20)", got)
	}

	// Dambda partial application must fail with ErrArity.
	if _, err := ev.EvalSource(`((dambda (x y) (+ x y)) 1)`); !errors.Is(err, eval.ErrArity) {
		t.Errorf("dambda partial application err = %v, want ErrArity", err)
	}
}

func TestFactorialAndFibonacci(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def fact (lambda (n)
			(cond (<= n 1) 1
			      (* n (fact (- n 1))))))
		(def fib (lambda (n)
			(cond (< n 2) n
			      (+ (fib (- n 1)) (fib (- n 2))))))
		(list (fact 7) (fib 10))
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(5040 55)" {
		t.Errorf("got %s, want (5040 55)", got)
	}
}

func TestEnvOptionsInEval(t *testing.T) {
	evImm := eval.New(eval.WithImmutableMode(true))
	if _, err := evImm.EvalSource(`(def a 1) (def a 2)`); !errors.Is(err, env.ErrImmutable) {
		t.Errorf("re-def in immutable mode err = %v, want ErrImmutable", err)
	}

	evAuto := eval.New(eval.WithAutoQuoting(true))
	v, err := evAuto.EvalSource(`unbound-sym`)
	if err != nil || !ast.IsSymbol(v) {
		t.Fatalf("autoquote unbound-sym = (%v, %v), want symbol", v, err)
	}

	evStrict := eval.New()
	if _, err := evStrict.EvalSource(`unbound-sym`); !errors.Is(err, env.ErrUndefined) {
		t.Errorf("strict unbound-sym err = %v, want ErrUndefined", err)
	}
}
