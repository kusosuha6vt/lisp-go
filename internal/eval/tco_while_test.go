package eval_test

import (
	"bytes"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/eval"
)

func TestTailCallOptimization(t *testing.T) {
	var out bytes.Buffer
	ev := newWithStdlib(t, eval.WithIO(nil, &out))

	res, err := ev.EvalSource(`
		(defn sum-acc (n acc)
			(cond (= n 0) acc
			      (sum-acc (- n 1) (+ acc n))))

		(defn is-even (n)
			(cond (= n 0) true
			      (is-odd (- n 1))))
		(defn is-odd (n)
			(cond (= n 0) false
			      (is-even (- n 1))))

		(defn sum-with-log (n acc)
			(do
				(cond (= n 10000) (print "start") nil)
				(cond (= n 0) acc
				      (sum-with-log (- n 1) (+ acc n)))))

		(list
			(sum-acc 20000 0)
			(is-even 20000)
			(is-odd 20001)
			(sum-with-log 10000 0))
	`)
	if err != nil {
		t.Fatalf("TCO EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(200010000 true true 50005000)" {
		t.Errorf("got %s, want (200010000 true true 50005000)", got)
	}
	if out.String() != "start\n" {
		t.Errorf("log output = %q, want \"start\\n\"", out.String())
	}
}

func TestWhileWhenAndTailStdlib(t *testing.T) {
	var out bytes.Buffer
	ev := newWithStdlib(t, eval.WithIO(nil, &out))

	res, err := ev.EvalSource(`
		; Deep linear loop
		(def x 0)
		(def while-res (while (< x 10000) (+= x 1)))

		; Nested loops + hygiene check (user variable named f does not clash)
		(def f 0 sum 0)
		(while (< f 5)
			(def j 0)
			(while (< j 5)
				(+= sum j)
				(+= j 1))
			(+= f 1))

		; when runs body only when true
		(when true (print "a") (print "b"))
		(when false (print "nope"))

		; Tail-recursive stdlib helpers
		(list
			x
			while-res
			sum
			(length (range 1 5000))
			(map-tco inc '(1 2 3))
			(filter-tco (lambda (n) (= 0 (% n 2))) '(1 2 3 4 5 6))
			(distinct-tco '(1 2 2 1 3)))
	`)
	if err != nil {
		t.Fatalf("while/when test error: %v", err)
	}
	got, _ := ast.Show(res)
	want := "(10000 () 50 5000 (2 3 4) (2 4 6) (2 1 3))"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if out.String() != "a\nb\n" {
		t.Errorf("when output = %q, want \"a\\nb\\n\"", out.String())
	}
}
