package ast_test

import (
	"testing"

	"lisp-go/internal/ast"
)

func TestKeywordsRoundTripAndShow(t *testing.T) {
	keywords := []struct {
		val  ast.Value
		text string
	}{
		{ast.OpAdd, "+"},
		{ast.OpSub, "-"},
		{ast.OpMul, "*"},
		{ast.OpDiv, "/"},
		{ast.OpMod, "%"},
		{ast.OpConcat, "++"},
		{ast.PredEq, "="},
		{ast.PredGt, ">"},
		{ast.PredLt, "<"},
		{ast.PredGte, ">="},
		{ast.PredLte, "<="},
		{ast.SFQuote, "quote"},
		{ast.SFTypeof, "typeof"},
		{ast.SFCons, "cons"},
		{ast.SFCar, "car"},
		{ast.SFCdr, "cdr"},
		{ast.SFCond, "cond"},
		{ast.SFEval, "eval"},
		{ast.SFSymbol, "symbol"},
		{ast.SFDo, "do"},
		{ast.SFPrint, "print"},
		{ast.SFRead, "read"},
	}

	for _, kw := range keywords {
		gotText, ok := ast.KeywordString(kw.val)
		if !ok || gotText != kw.text {
			t.Errorf("KeywordString(%#v) = (%q, %v), want (%q, true)", kw.val, gotText, ok, kw.text)
		}
		gotVal, ok := ast.LookupKeyword(kw.text)
		if !ok || gotVal != kw.val {
			t.Errorf("LookupKeyword(%q) = (%#v, %v), want (%#v, true)", kw.text, gotVal, ok, kw.val)
		}
		shown, err := ast.Show(kw.val)
		if err != nil || shown != kw.text {
			t.Errorf("Show(%#v) = (%q, %v), want (%q, nil)", kw.val, shown, err, kw.text)
		}
	}

	// Ensure Int(1) is never confused with any enum or Bool(true).
	if s, err := ast.Show(ast.Int(1)); err != nil || s != "1" {
		t.Fatalf("Show(Int(1)) = (%q, %v), want (\"1\", nil)", s, err)
	}
	if _, ok := ast.KeywordString(ast.Int(1)); ok {
		t.Fatal("KeywordString(Int(1)) unexpectedly matched a keyword")
	}
}

func TestRepr(t *testing.T) {
	if got, err := ast.Repr(ast.String("вася")); err != nil || got != "вася" {
		t.Errorf("Repr(String) = (%q, %v), want (\"вася\", nil)", got, err)
	}
	nested := mustCons(t, ast.String("вася"), mustCons(t, ast.Int(1), ast.Nil))
	if got, err := ast.Repr(nested); err != nil || got != `("вася" 1)` {
		t.Errorf("Repr(list) = (%q, %v), want (`(\"вася\" 1)`, nil)", got, err)
	}
}

func TestEqual(t *testing.T) {
	list12a := mustCons(t, ast.Int(1), mustCons(t, ast.Int(2), ast.Nil))
	list12b := mustCons(t, ast.Int(1), mustCons(t, ast.Int(2), ast.Nil))
	list13 := mustCons(t, ast.Int(1), mustCons(t, ast.Int(3), ast.Nil))

	tests := []struct {
		name string
		a, b ast.Value
		want bool
	}{
		{"same int", ast.Int(1), ast.Int(1), true},
		{"int vs float", ast.Int(1), ast.Float(1.0), false},
		{"int vs bool", ast.Int(1), ast.Bool(true), false},
		{"symbol vs string", mustSymbol(t, "x"), ast.String("x"), false},
		{"same symbol", mustSymbol(t, "x"), mustSymbol(t, "x"), true},
		{"same list structure", list12a, list12b, true},
		{"different list elements", list12a, list13, false},
		{"nil vs nil", ast.Nil, ast.Nil, true},
		{"nil vs non-empty", ast.Nil, list12a, false},
		{"same op", ast.OpAdd, ast.OpAdd, true},
		{"different op", ast.OpAdd, ast.OpSub, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ast.Equal(tc.a, tc.b); got != tc.want {
				t.Errorf("Equal(%#v, %#v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}
