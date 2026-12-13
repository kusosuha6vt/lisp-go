package ast_test

import (
	"errors"
	"strings"
	"testing"

	"lisp-go/internal/ast"
)

func TestShowPrimitivesAndSymbols(t *testing.T) {
	tests := []struct {
		name string
		val  ast.Value
		want string
	}{
		{name: "zero int", val: ast.Int(0), want: "0"},
		{name: "negative int", val: ast.Int(-42), want: "-42"},
		{name: "fractional float", val: ast.Float(3.14), want: "3.14"},
		{name: "integral float keeps dot zero", val: ast.Float(1.0), want: "1.0"},
		{name: "zero float keeps dot zero", val: ast.Float(0.0), want: "0.0"},
		{name: "bool true", val: ast.Bool(true), want: "true"},
		{name: "bool false", val: ast.Bool(false), want: "false"},
		{name: "empty string", val: ast.String(""), want: `""`},
		{name: "ascii string", val: ast.String("hello"), want: `"hello"`},
		{name: "cyrillic string", val: ast.String("привет"), want: `"привет"`},
		{name: "symbol bare", val: mustSymbol(t, "x"), want: "x"},
		{name: "numeric symbol", val: mustSymbol(t, "123"), want: "123"},
		{name: "empty list", val: ast.Nil, want: "()"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ast.Show(tc.val)
			if err != nil {
				t.Fatalf("Show(%#v) unexpected error: %v", tc.val, err)
			}
			if got != tc.want {
				t.Errorf("Show(%#v) = %q, want %q", tc.val, got, tc.want)
			}
		})
	}
}

func TestShowNestedHeterogeneousLists(t *testing.T) {
	// Build: (1 "hello" true (2 3.5 x) ())
	inner := mustCons(t, ast.Int(2),
		mustCons(t, ast.Float(3.5),
			mustCons(t, mustSymbol(t, "x"), ast.Nil)))

	tree := mustCons(t, ast.Int(1),
		mustCons(t, ast.String("hello"),
			mustCons(t, ast.Bool(true),
				mustCons(t, inner,
					mustCons(t, ast.Nil, ast.Nil)))))

	got, err := ast.Show(tree)
	if err != nil {
		t.Fatalf("Show(tree) unexpected error: %v", err)
	}
	want := `(1 "hello" true (2 3.5 x) ())`
	if got != want {
		t.Errorf("Show(tree) = %q, want %q", got, want)
	}

	// Rebuilding the exact same tree manually must produce the identical string.
	rebuilt := mustCons(t, ast.Int(1),
		mustCons(t, ast.String("hello"),
			mustCons(t, ast.Bool(true),
				mustCons(t, mustCons(t, ast.Int(2),
					mustCons(t, ast.Float(3.5),
						mustCons(t, mustSymbol(t, "x"), ast.Nil))),
					mustCons(t, ast.Nil, ast.Nil)))))
	got2, err := ast.Show(rebuilt)
	if err != nil {
		t.Fatalf("Show(rebuilt) unexpected error: %v", err)
	}
	if got != got2 {
		t.Errorf("round-trip mismatch: %q != %q", got, got2)
	}
}

func TestShowLongListIterative(t *testing.T) {
	const n = 20_000
	list := ast.Nil
	for i := n; i >= 1; i-- {
		list = mustCons(t, ast.Int(i), list)
	}

	got, err := ast.Show(list)
	if err != nil {
		t.Fatalf("Show(long list) unexpected error: %v", err)
	}
	if !strings.HasPrefix(got, "(1 2 3 ") || !strings.HasSuffix(got, " 19999 20000)") {
		t.Fatalf("Show(long list) produced unexpected boundaries: start=%q end=%q", got[:20], got[len(got)-20:])
	}
}

func TestShowErrors(t *testing.T) {
	invalid := []ast.Value{
		nil,
		ast.Symbol{},
		(*ast.List)(nil),
		&ast.List{},
	}
	for _, v := range invalid {
		if _, err := ast.Show(v); !errors.Is(err, ast.ErrInvalidValue) {
			t.Errorf("Show(%#v) err = %v, want ErrInvalidValue", v, err)
		}
	}
}
