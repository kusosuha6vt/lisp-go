package eval_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/eval"
	"lisp-go/internal/parser"
)

func evalSource(t *testing.T, ev *eval.Evaluator, src string) ast.Value {
	t.Helper()
	val, _, err := parser.ParseOne(src)
	if err != nil {
		t.Fatalf("ParseOne(%q) error: %v", src, err)
	}
	res, err := ev.Eval(val)
	if err != nil {
		t.Fatalf("Eval(%q) unexpected error: %v", src, err)
	}
	return res
}

func evalExpectErr(t *testing.T, ev *eval.Evaluator, src string, wantErr error) error {
	t.Helper()
	val, _, err := parser.ParseOne(src)
	if err != nil {
		t.Fatalf("ParseOne(%q) error: %v", src, err)
	}
	_, err = ev.Eval(val)
	if !errors.Is(err, wantErr) {
		t.Fatalf("Eval(%q) err = %v, want %v", src, err, wantErr)
	}
	return err
}

func TestArithmeticAndConcat(t *testing.T) {
	ev := eval.New()
	tests := []struct {
		src  string
		want string
	}{
		{"(+ 1 2 3)", "6"},
		{"(+ 1 0.5)", "1.5"},
		{"(- 10 3 2)", "5"},
		{"(- 10)", "10"},
		{"(* 2 3 4)", "24"},
		{"(/ 10 3)", "3"},
		{"(/ 10 4.0)", "2.5"},
		{"(/ 10.0 4)", "2.5"},
		{"(/ 100)", "100"},
		{"(% 10 3)", "1"},
		{`(++ "a" 1 "b")`, `"a1b"`},
		{`(++ 42)`, `"42"`},
		{`(++ '(1 "x"))`, `"(1 "x")"`},
		{"(+ 1 (* 2 (- 10 5)) 4)", "15"},
		{"()", "()"},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			res := evalSource(t, ev, tc.src)
			got, err := ast.Show(res)
			if err != nil {
				t.Fatalf("Show error: %v", err)
			}
			if got != tc.want {
				t.Errorf("Eval(%s) = %s, want %s", tc.src, got, tc.want)
			}
		})
	}
}

func TestPredicatesAndShortCircuit(t *testing.T) {
	ev := eval.New()
	tests := []struct {
		src  string
		want ast.Bool
	}{
		{"(= 1 1 1)", true},
		{"(= 1 1.0)", false},
		{"(= 1 true)", false},
		{"(= '(1 2) '(1 2))", true},
		{"(= '(1 2) '(1 3))", false},
		{"(< 1 2 3)", true},
		{"(< 1 2 2)", false},
		{"(<= 1 2 2 3)", true},
		{"(> 5 3 1)", true},
		{"(>= 5 5 1)", true},
		{"(< 42)", true},
		{`(< "a" "b" "c")`, true},
		// Lazy short-circuit: (/ 1 0) must NOT be evaluated once 3 < 2 is false.
		{"(< 3 2 (/ 1 0))", false},
		{"(= 1 2 (/ 1 0))", false},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			res := evalSource(t, ev, tc.src)
			if res != tc.want {
				t.Errorf("Eval(%s) = %v, want %v", tc.src, res, tc.want)
			}
		})
	}
}

func TestCoreSpecialForms(t *testing.T) {
	ev := eval.New()
	tests := []struct {
		src  string
		want string
	}{
		{"(quote (+ 1 2))", "(+ 1 2)"},
		{"'(+ 1 2)", "(+ 1 2)"},
		{"''(+ 1 2)", "(quote (+ 1 2))"},
		{"(eval (quote (+ 1 2 3)))", "6"},
		{"(typeof 1)", `"int"`},
		{"(typeof 1.5)", `"float"`},
		{`(typeof "вася")`, `"str"`},
		{"(typeof true)", `"bool"`},
		{"(typeof '(1 2))", `"list"`},
		{"(typeof (symbol 42))", `"symbol"`},
		{"(cons 1 (cons 2 '()))", "(1 2)"},
		{"(car (cdr '(1 2 3)))", "2"},
		{"(cond false 1 true 2)", "2"},
		{"(cond false 1 42)", "42"},
		{"(cond 42)", "42"},
		{"(cond true 7 (/ 1 0))", "7"},
		{"(cond false (/ 1 0) 99)", "99"},
		{"(do)", "()"},
		{"(do (+ 1 2) (+ 3 4))", "7"},
		{"(symbol 42)", "42"},
		{`(symbol "привет")`, "привет"},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			res := evalSource(t, ev, tc.src)
			got, err := ast.Show(res)
			if err != nil {
				t.Fatalf("Show error: %v", err)
			}
			if got != tc.want {
				t.Errorf("Eval(%s) = %s, want %s", tc.src, got, tc.want)
			}
		})
	}
}

func TestPrintAndReadIO(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("(1 2 3)\n")
	ev := eval.New(eval.WithIO(in, &out))

	res := evalSource(t, ev, `(print "вася" 1 '(2 "a"))`)
	if !ast.IsNil(res) {
		t.Fatalf("print returned %v, want Nil", res)
	}
	if got := out.String(); got != "вася 1 (2 \"a\")\n" {
		t.Errorf("print output = %q, want %q", got, "вася 1 (2 \"a\")\n")
	}

	out.Reset()
	readVal := evalSource(t, ev, `(read "Enter list:")`)
	if got := out.String(); got != "Enter list:\n" {
		t.Errorf("read prompt = %q, want %q", got, "Enter list:\n")
	}
	shown, err := ast.Show(readVal)
	if err != nil || shown != "(1 2 3)" {
		t.Errorf("read value = (%q, %v), want \"(1 2 3)\"", shown, err)
	}
}

func TestImplicitListInterfaceOption(t *testing.T) {
	ev := eval.New(eval.WithImplicitListInterface(true))
	if got := evalSource(t, ev, "(car 1)"); got != ast.Int(1) {
		t.Errorf("car(1) with implicit list = %v, want 1", got)
	}
	if got := evalSource(t, ev, "(cdr 1)"); !ast.IsNil(got) {
		t.Errorf("cdr(1) with implicit list = %v, want Nil", got)
	}
}

func TestEvalErrorsIncludeForm(t *testing.T) {
	ev := eval.New()
	tests := []struct {
		src     string
		wantErr error
	}{
		{"(+)", eval.ErrArity},
		{"(<)", eval.ErrArity},
		{"(quote)", eval.ErrArity},
		{"(quote 1 2)", eval.ErrArity},
		{"(typeof)", eval.ErrArity},
		{"(eval 1 2)", eval.ErrArity},
		{"(car 1 2)", eval.ErrArity},
		{"(cons 1 2)", eval.ErrType},
		{"(car 1)", eval.ErrType},
		{"(cdr 1)", eval.ErrType},
		{"(car '())", ast.ErrEmptyList},
		{"(cdr '())", ast.ErrEmptyList},
		{"(cond)", eval.ErrArity},
		{"(cond false 1)", eval.ErrNoMatchingCondBranch},
		{"(cond 1 2)", eval.ErrType},
		{`(+ 1 "вася")`, eval.ErrType},
		{"(/ 10 0)", eval.ErrDivisionByZero},
		{"(% 10 0)", eval.ErrDivisionByZero},
		{"(1 2 3)", eval.ErrNotCallable},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			err := evalExpectErr(t, ev, tc.src, tc.wantErr)
			// Verify error message mentions the failing form for debuggability.
			if !strings.Contains(err.Error(), "(") {
				t.Errorf("error message %q does not include form context", err.Error())
			}
		})
	}
}
