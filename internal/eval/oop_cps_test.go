package eval_test

import (
	"errors"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/eval"
)

func TestClosureOOPAccount(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(defn account (value)
			(defn add (x) (+= value x) value)
			(defn withdraw (x)
				(cond
					(> x value) (error "insufficient funds")
					(do (-= value x) value)))
			(lambda (msg) (eval msg)))

		(def a (account 0))
		(def b (account 100))
		((a 'add) 10)
		((b 'withdraw) 40)
		(list (a 'value) (b 'value))
	`)
	if err != nil {
		t.Fatalf("OOP account error: %v", err)
	}
	if got, _ := ast.Show(res); got != "(10 60)" {
		t.Errorf("got %s, want (10 60)", got)
	}

	// Overdraft must panic without modifying balance.
	if _, err := ev.EvalSource(`((a 'withdraw) 100)`); !errors.Is(err, eval.ErrPanic) {
		t.Errorf("overdraft err = %v, want ErrPanic", err)
	}
	bal, err := ev.EvalSource(`(a 'value)`)
	if err != nil || bal != ast.Int(10) {
		t.Errorf("balance after failed withdraw = (%v, %v), want 10", bal, err)
	}
}

func TestImperativeMultisetDynamicFields(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(defn multiset ()
			(def p-1-1 0 p-1-2 0 p-2-1 0 p-2-2 0)
			(def total-count 0 distinct-count 0)

			(defn key-sym (pt)
				(symbol (++ "p-" (car pt) "-" (car (cdr pt)))))

			(defn add (pt)
				(def k (key-sym pt))
				(def cur (eval k))
				(+= total-count 1)
				(when (= cur 0) (+= distinct-count 1))
				(eval (list set! k (+ cur 1))))

			(defn remove (pt)
				(def k (key-sym pt))
				(def cur (eval k))
				(when (> cur 0)
					(-= total-count 1)
					(when (= cur 1) (-= distinct-count 1))
					(eval (list set! k (- cur 1)))))

			(lambda (msg) (eval msg)))

		(def m (multiset))
		((m 'add) '(1 1))
		((m 'add) '(1 1))
		(def s1 (list (m 'total-count) (m 'distinct-count)))
		((m 'remove) '(1 1))
		(def s2 (list (m 'total-count) (m 'distinct-count)))
		((m 'remove) '(1 1))
		((m 'remove) '(2 2)) ; silent no-op on zero
		(def s3 (list (m 'total-count) (m 'distinct-count)))
		(list s1 s2 s3)
	`)
	if err != nil {
		t.Fatalf("multiset error: %v", err)
	}
	if got, _ := ast.Show(res); got != "((2 1) (1 1) (0 0))" {
		t.Errorf("got %s, want ((2 1) (1 1) (0 0))", got)
	}
}

func TestCPSAndCoinChange(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(defn sum-cps (n k)
			(cond (= n 0) (k 0)
			      (sum-cps (- n 1) (lambda (r) (k (+ n r))))))

		(defn map-cps (f l k)
			(cond (nil? l) (k nil)
			      (map-cps f (cdr l) (lambda (tail) (k (cons (f (car l)) tail))))))

		(defn cc (amount coins)
			(cond
				(= amount 0) 1
				(or (< amount 0) (nil? coins)) 0
				(+ (cc (- amount (car coins)) coins)
				   (cc amount (cdr coins)))))

		(list
			(sum-cps 5000 id)
			(map-cps inc '(1 2 3) id)
			(cc 0 '(1 5))
			(cc 3 nil)
			(cc 100 '(1 5 10 25 50)))
	`)
	if err != nil {
		t.Fatalf("CPS/cc error: %v", err)
	}
	if got, _ := ast.Show(res); got != "(12502500 (2 3 4) 1 0 292)" {
		t.Errorf("got %s, want (12502500 (2 3 4) 1 0 292)", got)
	}
}
