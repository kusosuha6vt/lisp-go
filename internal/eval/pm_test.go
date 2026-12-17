package eval_test

import (
	"errors"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/env"
	"lisp-go/internal/eval"
)

func TestPatternMatching(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`
		(def v '(1 "vasya" 3 (5 true 6) "petya" 8))
		(list
			; failing matches
			(pm '(_) v)
			(pm '(2 _ _ _ _ _) v)
			(pm '(_ _ _ (5 false 6) "petya" _) v)
			(pm '(2 & _) v)
			(match? '(1 _ 3) '(1 2))

			; succeeding matches
			(pm '(1 "vasya" 3 (5 true 6) "petya" 8) v)
			(pm '(_ "vasya" 3 (5 _ 6) _ _) v)
			(pm '(_ "vasya" 3 (5 & _) & _) v)
			(match? '(1 _ 3) '(1 99 3))

			; destructuring + string-tagged struct in cond
			(do
				(def obj '("point" 3 4))
				(cond
					(pm '("rect" w h) obj) (* w h)
					(pm '("point" px py) obj) (+ px py)
					0))

			; nested destructuring with & rest
			(do
				(pm '(1 a 3 (b & c) "petya" d & e) v)
				(list a b c d e)))
	`)
	if err != nil {
		t.Fatalf("EvalSource error: %v", err)
	}
	got, _ := ast.Show(res)
	want := `(false false false false false true true true true 7 ("vasya" 5 (true 6) 8 ()))`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPatternMatchDoesNotPolluteEnvOnFailure(t *testing.T) {
	ev := newWithStdlib(t)
	res, err := ev.EvalSource(`(pm '(1 leaked 2) '(1 10 3))`)
	if err != nil || res != ast.Bool(false) {
		t.Fatalf("expected false, got (%v, %v)", res, err)
	}
	if _, err := ev.EvalSource(`leaked`); !errors.Is(err, env.ErrUndefined) {
		t.Errorf("failed pm leaked binding into env: err = %v, want ErrUndefined", err)
	}
}

func TestPatternMatchRestErrors(t *testing.T) {
	ev := newWithStdlib(t)
	for _, src := range []string{
		`(pm '(a &) '(1 2))`,
		`(pm '(a & x y) '(1 2 3))`,
		`(pm '(a & 123) '(1 2))`,
	} {
		if _, err := ev.EvalSource(src); !errors.Is(err, eval.ErrPanic) {
			t.Errorf("%s err = %v, want ErrPanic", src, err)
		}
	}
}
