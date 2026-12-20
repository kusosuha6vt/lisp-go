package eval_test

import (
	"bytes"
	"strings"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/eval"
)

func TestEvalIterParityWithRecursiveEval(t *testing.T) {
	program := `
		; Sequential def/set!, closures, partial application, dambda, racro, macros
		(def a 1 b (+ a 10))
		(set! a (+ a 4) b (+ a b))

		(def pi 3)
		(def lex (lambda (r) (* 2 pi r)))
		(def dyn (dambda (r) (* 2 pi r)))
		(def run-pi (lambda (fn) (do (def pi 10) (fn 1))))

		(defracro unless (c body) (cond c nil body))
		(def add2 ((lambda (x y) (+ x y)) 2))

		; Pattern matching
		(def obj '("point" 3 4))
		(def pt-sum (cond (pm '("point" px py) obj) (+ px py) 0))

		; Loops (while + when)
		(def k 0 acc 0)
		(while (< k 100)
			(when (= 0 (% k 2)) (+= acc k))
			(+= k 1))

		; CPS + TCO
		(defn sum-cps (n cont)
			(cond (= n 0) (cont 0)
			      (sum-cps (- n 1) (lambda (r) (cont (+ n r))))))

		; Lazy predicate short-circuit
		(def lazy-pred (< 3 2 (/ 1 0)))

		(list
			(+ 1 (* 2 (- 10 5)) 4)
			a b
			(run-pi lex)
			(run-pi dyn)
			(add2 7)
			(unless true (error "no"))
			(unless false 99)
			pt-sum
			acc
			(sum-cps 1000 id)
			lazy-pred
			(map-tco inc '(1 2 3))
			(eval '(+ 10 20)))
	`

	evRec := newWithStdlib(t, eval.WithEvalIter(false))
	evIter := newWithStdlib(t, eval.WithEvalIter(true))

	gotRec, err := evRec.EvalSource(program)
	if err != nil {
		t.Fatalf("recursive eval error: %v", err)
	}
	gotIter, err := evIter.EvalSource(program)
	if err != nil {
		t.Fatalf("iterative eval error: %v", err)
	}

	sRec, _ := ast.Show(gotRec)
	sIter, _ := ast.Show(gotIter)
	if sRec != sIter {
		t.Fatalf("parity mismatch:\n  recursive: %s\n  iterative: %s", sRec, sIter)
	}
	want := "(15 5 16 6 20 9 () 99 7 2450 500500 false (2 3 4) 30)"
	if sIter != want {
		t.Errorf("got  %s\nwant %s", sIter, want)
	}
}

func TestEvalIterDeepTailAndNonTailRecursion(t *testing.T) {
	ev := newWithStdlib(t, eval.WithEvalIter(true))
	res, err := ev.EvalSource(`
		; Tail-recursive sum (constant explicit stack)
		(defn sum-tail (n acc)
			(cond (= n 0) acc
			      (sum-tail (- n 1) (+ acc n))))

		; Non-tail recursive sum (heap stack only, never overflows host stack)
		(defn sum-nontail (n)
			(cond (= n 0) 0
			      (+ n (sum-nontail (- n 1)))))

		(list (sum-tail 20000 0) (sum-nontail 5000))
	`)
	if err != nil {
		t.Fatalf("EvalIter deep recursion error: %v", err)
	}
	if got, _ := ast.Show(res); got != "(200010000 12502500)" {
		t.Errorf("got %s, want (200010000 12502500)", got)
	}
}

func TestEvalIterIO(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("(+ 2 3)\n")
	ev := newWithStdlib(t, eval.WithEvalIter(true), eval.WithIO(in, &out))

	res, err := ev.EvalSource(`(do (print "hi" 1) (eval (read "expr:")))`)
	if err != nil {
		t.Fatalf("EvalIter IO error: %v", err)
	}
	if res != ast.Int(5) {
		t.Errorf("got %v, want 5", res)
	}
	if out.String() != "hi 1\nexpr:\n" {
		t.Errorf("output = %q, want %q", out.String(), "hi 1\nexpr:\n")
	}
}
