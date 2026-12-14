package parser_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/parser"
)

func TestParseAndShowRoundTrip(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"42", "42"},
		{"-7", "-7"},
		{"3.14", "3.14"},
		{"1.0", "1.0"},
		{"true", "true"},
		{"false", "false"},
		{`"привет, мир"`, `"привет, мир"`},
		{"()", "()"},
		{"(+ 1 2 3)", "(+ 1 2 3)"},
		{"(1, 2, 3) ; trailing comment", "(1 2 3)"},
		{"'(+ 1 2)", "(quote (+ 1 2))"},
		{"''(+ 1 2)", "(quote (quote (+ 1 2)))"},
		{"переменная", "переменная"},
		{"inf", "inf"},
		{"nan", "nan"},
		{"True", "True"}, // case-sensitive: symbol, not bool
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			val, rest, err := parser.ParseOne(tc.input)
			if err != nil {
				t.Fatalf("ParseOne(%q) error: %v", tc.input, err)
			}
			if _, _, err := parser.ParseOne(rest); !errors.Is(err, parser.ErrEmptyInput) {
				t.Fatalf("expected empty remainder after %q, got %q", tc.input, rest)
			}
			shown, err := ast.Show(val)
			if err != nil {
				t.Fatalf("Show error: %v", err)
			}
			if shown != tc.want {
				t.Errorf("Show(ParseOne(%q)) = %q, want %q", tc.input, shown, tc.want)
			}

			// Verify read(show(ast)) == ast round-trip invariant.
			reparsed, _, err := parser.ParseOne(shown)
			if err != nil {
				t.Fatalf("re-parse %q failed: %v", shown, err)
			}
			if !ast.Equal(val, reparsed) {
				t.Errorf("round-trip AST mismatch for %q: %#v != %#v", tc.input, val, reparsed)
			}
		})
	}
}

func TestSpecialTokensAreSymbols(t *testing.T) {
	for _, tok := range []string{"inf", "-inf", "nan", "NaN", "True", "False", "вася"} {
		val, _, err := parser.ParseOne(tok)
		if err != nil {
			t.Fatalf("ParseOne(%q) error: %v", tok, err)
		}
		if !ast.IsSymbol(val) {
			t.Errorf("ParseOne(%q) = %T (%v), want ast.Symbol", tok, val, val)
		}
	}
}

func TestParseAllMultipleAndComments(t *testing.T) {
	src := `
	; header comment
	(+ 1 2)
	'(a, b, c) ; inline comment
	"строка"
	`
	exprs, err := parser.ParseAll(src)
	if err != nil {
		t.Fatalf("ParseAll error: %v", err)
	}
	if len(exprs) != 3 {
		t.Fatalf("got %d expressions, want 3", len(exprs))
	}
}

func TestParseLongListIterative(t *testing.T) {
	const n = 20_000
	var b strings.Builder
	b.WriteByte('(')
	for i := 1; i <= n; i++ {
		if i > 1 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%d", i)
	}
	b.WriteByte(')')

	val, _, err := parser.ParseOne(b.String())
	if err != nil {
		t.Fatalf("ParseOne(long list) error: %v", err)
	}
	if !ast.IsList(val) || ast.IsNil(val) {
		t.Fatal("expected non-empty list")
	}
	head, err := ast.Car(val)
	if err != nil || head != ast.Int(1) {
		t.Fatalf("Car = (%v, %v), want 1", head, err)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  error
	}{
		{"empty", "   ; comment only", parser.ErrEmptyInput},
		{"unclosed list", "(+ 1 2", parser.ErrUnclosedList},
		{"extra close paren", ")", parser.ErrUnexpectedCloseParen},
		{"unclosed string", `"hello`, parser.ErrUnclosedString},
		{"dangling quote at eof", "'   ", parser.ErrDanglingQuote},
		{"dangling quote before close paren", "(')", parser.ErrDanglingQuote},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := parser.ParseOne(tc.input); !errors.Is(err, tc.want) {
				t.Errorf("ParseOne(%q) err = %v, want %v", tc.input, err, tc.want)
			}
		})
	}
}
