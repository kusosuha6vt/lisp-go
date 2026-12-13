package ast_test

import (
	"errors"
	"sync"
	"testing"

	"lisp-go/internal/ast"
)

func TestSymbolInterningAndIdentity(t *testing.T) {
	s1 := mustSymbol(t, "x")
	s2 := mustSymbol(t, "x")
	other := mustSymbol(t, "y")

	if s1 != s2 {
		t.Fatal("two NewSymbol(\"x\") calls did not return identical interned symbols")
	}
	if s1 == other {
		t.Fatal("distinct symbols compared equal")
	}

	// Symbol and String with the same text must be distinct AST values.
	var symVal ast.Value = s1
	var strVal ast.Value = ast.String("x")
	if symVal == strVal {
		t.Fatal("Symbol(\"x\") must not equal String(\"x\")")
	}
	if !ast.IsSymbol(symVal) {
		t.Fatal("IsSymbol(Symbol) = false, want true")
	}
	if ast.IsSymbol(strVal) {
		t.Fatal("IsSymbol(String) = true, want false")
	}
}

func TestSymbolNames(t *testing.T) {
	names := []string{
		"x",
		"+",
		"rest-args",
		"123",
		"переменная",
		"with space\nand newline",
	}
	for _, want := range names {
		sym := mustSymbol(t, want)
		if got := sym.Name(); got != want {
			t.Errorf("sym.Name() = %q, want %q", got, want)
		}
		got, err := ast.SymbolName(sym)
		if err != nil || got != want {
			t.Errorf("SymbolName(%v) = (%q, %v), want (%q, nil)", sym, got, err, want)
		}
	}
}

func TestSymbolErrors(t *testing.T) {
	if _, err := ast.NewSymbol(""); !errors.Is(err, ast.ErrEmptySymbol) {
		t.Errorf("NewSymbol(\"\") err = %v, want ErrEmptySymbol", err)
	}

	if ast.IsSymbol(ast.Symbol{}) {
		t.Error("IsSymbol(Symbol{}) = true, want false")
	}
	if got := (ast.Symbol{}).Name(); got != "" {
		t.Errorf("Symbol{}.Name() = %q, want empty string", got)
	}

	for _, v := range []ast.Value{ast.Symbol{}, ast.String("x"), ast.Int(1), ast.Nil, nil} {
		if _, err := ast.SymbolName(v); !errors.Is(err, ast.ErrNotASymbol) {
			t.Errorf("SymbolName(%#v) err = %v, want ErrNotASymbol", v, err)
		}
	}
}

func TestSymbolConcurrentInterning(t *testing.T) {
	const workers = 16
	results := make([]ast.Symbol, workers)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			results[idx] = mustSymbol(t, "concurrent-sym")
		}(i)
	}
	wg.Wait()

	for i := 1; i < workers; i++ {
		if results[i] != results[0] {
			t.Fatalf("worker %d got different symbol instance", i)
		}
	}
}
