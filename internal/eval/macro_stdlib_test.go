package eval_test

import (
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/eval"
)

func TestFixInImmutableMode(t *testing.T) {
	ev := newWithStdlib(t, eval.WithImmutableMode(true))
	res, err := ev.EvalSource(`
		(def fact (fix (lambda (self n)
			(cond (<= n 1) 1
			      (* n ((self self) (- n 1)))))))
		(def fib (fix (lambda (self n)
			(cond (<= n 1) n
			      (+ ((self self) (- n 1)) ((self self) (- n 2)))))))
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

func TestRacroSemanticsAndPartial(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def m (racro (a b) (+ a b)))
		(def m1 ((racro (a b) (+ a a b)) (+ 1 2)))
		(defracro inc-r (x) (+ x 1))
		(defracro unless (c body) (cond c nil body))
		(list
			(m (+ 3 4) (+ 5 6))
			(m1 (+ 5 6))
			(map inc-r '(1 2 3))
			(unless true (error "should not run"))
			(unless false 42))
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(18 17 (2 3 4) () 42)" {
		t.Errorf("got %s, want (18 17 (2 3 4) () 42)", got)
	}
}

func TestCompileTimeMacrosAndLazyLogic(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def x 10)
		(+= x 5)
		(-= x 3)
		(list
			x
			(or)
			(and)
			(or true (error "or must be lazy"))
			(or false false true (error "or must stop early"))
			(and false (error "and must be lazy"))
			(and true true false (error "and must stop early"))
			(not true)
			(not false))
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	if got != "(12 false true true true false false false true)" {
		t.Errorf("got %s, want (12 false true true true false false false true)", got)
	}

	// Verify macro does not expand in middle of a list, while '(or ...) shows expanded form.
	mid, err := ev.EvalSource(`'(1 2 += a 3)`)
	if err != nil {
		t.Fatalf("mid-list quote error: %v", err)
	}
	if s, _ := ast.Show(mid); s != "(1 2 += a 3)" {
		t.Errorf("macro unexpectedly expanded in middle of list: %s", s)
	}
	expandedOr, err := ev.EvalSource(`'(or false true)`)
	if err != nil {
		t.Fatalf("quote or error: %v", err)
	}
	if s, _ := ast.Show(expandedOr); s != "(cond false true true)" {
		t.Errorf("'(or false true) = %s, want (cond false true true)", s)
	}
}

func TestStdlibCoreFunctions(t *testing.T) {
	ev := newWithStdlib(t)
	tests := []struct {
		src  string
		want string
	}{
		{"(range 1 5)", "(1 2 3 4 5)"},
		{"(range 10 1)", "()"},
		{"(take 2 (range 1 5))", "(1 2)"},
		{"(take 10 (range 1 3))", "(1 2 3)"},
		{"(drop 2 (range 1 5))", "(3 4 5)"},
		{"(drop 10 (range 1 5))", "()"},
		{"(n-times 4 inc 0)", "4"},
		{"(list-ref 1 (range 10 15))", "11"},
		{"(map (lambda (x) (* x x)) (range 1 4))", "(1 4 9 16)"},
		{"(zip-with + '(1 2 3) '(10 20))", "(11 22)"},
		{"(intersperse 0 '(1 2 3))", "(1 0 2 0 3)"},
		{"(repeat 3 7)", "(7 7 7)"},
		{"(filter (lambda (x) (= 0 (% x 2))) (range 1 6))", "(2 4 6)"},
		{"(reduce + 0 (range 1 10))", "55"},
		{`(foldr ++ "" '("vasya" "petya"))`, `"petyavasya"`},
		{"(reverse (range 1 4))", "(4 3 2 1)"},
		{"(length (range 1 5))", "5"},
		{"(append '(1 2) '(3 4))", "(1 2 3 4)"},
		{"(concat '((1 2) (3) (4 5)))", "(1 2 3 4 5)"},
		{"(all (lambda (x) (= 0 (% x 2))) '(2 4 6))", "true"},
		{"(all (lambda (x) false) nil)", "true"},
		{"(any (lambda (x) (= 0 (% x 2))) '(1 3 4))", "true"},
		{"(any (lambda (x) true) nil)", "false"},
		{"(contains? 4 (range 1 5))", "true"},
		{"(distinct '(1 2 2 1 3))", "(2 1 3)"},
		{"(deep-map inc '(1 2 (3 4) 5))", "(2 3 (4 5) 6)"},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			res, err := ev.EvalSource(tc.src)
			if err != nil {
				t.Fatalf("EvalSource(%s) error: %v", tc.src, err)
			}
			got, _ := ast.Show(res)
			if got != tc.want {
				t.Errorf("%s = %s, want %s", tc.src, got, tc.want)
			}
		})
	}
}
