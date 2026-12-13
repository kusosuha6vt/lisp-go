package ast_test

import (
	"errors"
	"testing"

	"lisp-go/internal/ast"
)

func mustCons(t *testing.T, head ast.Value, tail ast.Value) *ast.List {
	t.Helper()
	l, err := ast.Cons(head, tail)
	if err != nil {
		t.Fatalf("Cons(%v, %v) unexpected error: %v", head, tail, err)
	}
	return l
}

func mustSymbol(t *testing.T, name string) ast.Symbol {
	t.Helper()
	s, err := ast.NewSymbol(name)
	if err != nil {
		t.Fatalf("NewSymbol(%q) unexpected error: %v", name, err)
	}
	return s
}

func TestNilSingleton(t *testing.T) {
	if !ast.IsList(ast.Nil) {
		t.Fatal("IsList(Nil) = false, want true")
	}
	if !ast.IsNil(ast.Nil) {
		t.Fatal("IsNil(Nil) = false, want true")
	}

	var typedNil *ast.List
	if ast.IsList(typedNil) {
		t.Fatal("IsList((*List)(nil)) = true, want false")
	}
	if ast.IsNil(typedNil) {
		t.Fatal("IsNil((*List)(nil)) = true, want false")
	}

	zeroList := &ast.List{}
	if ast.IsList(zeroList) {
		t.Fatal("IsList(&List{}) = true, want false")
	}
	if ast.IsNil(zeroList) {
		t.Fatal("IsNil(&List{}) = true, want false")
	}
}

func TestConsCarCdrAndImmutability(t *testing.T) {
	tail := mustCons(t, ast.Int(2), ast.Nil)
	list := mustCons(t, ast.Int(1), tail)

	if !ast.IsList(list) || ast.IsNil(list) {
		t.Fatalf("expected non-empty list, got IsList=%v IsNil=%v", ast.IsList(list), ast.IsNil(list))
	}

	head, err := ast.Car(list)
	if err != nil || head != ast.Int(1) {
		t.Fatalf("Car(list) = (%v, %v), want (1, nil)", head, err)
	}

	rest, err := ast.Cdr(list)
	if err != nil {
		t.Fatalf("Cdr(list) unexpected error: %v", err)
	}
	if rest != tail {
		t.Fatal("Cdr(list) did not preserve structural sharing with original tail")
	}

	second, err := ast.Car(rest)
	if err != nil || second != ast.Int(2) {
		t.Fatalf("Car(Cdr(list)) = (%v, %v), want (2, nil)", second, err)
	}

	end, err := ast.Cdr(rest)
	if err != nil {
		t.Fatalf("Cdr(Cdr(list)) unexpected error: %v", err)
	}
	if end != ast.Nil || !ast.IsNil(end) {
		t.Fatal("tail of last element is not the singleton Nil")
	}

	// Prepending another head must not mutate list.
	extended := mustCons(t, ast.Int(0), list)
	origHead, err := ast.Car(list)
	if err != nil || origHead != ast.Int(1) {
		t.Fatalf("original list head changed after Cons: got (%v, %v)", origHead, err)
	}
	extRest, err := ast.Cdr(extended)
	if err != nil || extRest != list {
		t.Fatalf("Cdr(extended) = (%v, %v), want original list", extRest, err)
	}
}

func TestListErrors(t *testing.T) {
	t.Run("cons rejects non-list tail (no dotted pairs)", func(t *testing.T) {
		cases := []ast.Value{
			ast.Int(2),
			ast.String("tail"),
			ast.Bool(true),
			mustSymbol(t, "x"),
			nil,
			(*ast.List)(nil),
			&ast.List{},
		}
		for _, tail := range cases {
			if _, err := ast.Cons(ast.Int(1), tail); !errors.Is(err, ast.ErrNotAList) {
				t.Errorf("Cons(1, %#v) err = %v, want ErrNotAList", tail, err)
			}
		}
	})

	t.Run("cons rejects invalid head", func(t *testing.T) {
		if _, err := ast.Cons(nil, ast.Nil); !errors.Is(err, ast.ErrInvalidValue) {
			t.Errorf("Cons(nil, Nil) err = %v, want ErrInvalidValue", err)
		}
		if _, err := ast.Cons(ast.Symbol{}, ast.Nil); !errors.Is(err, ast.ErrInvalidValue) {
			t.Errorf("Cons(Symbol{}, Nil) err = %v, want ErrInvalidValue", err)
		}
	})

	t.Run("car and cdr on empty list", func(t *testing.T) {
		if _, err := ast.Car(ast.Nil); !errors.Is(err, ast.ErrEmptyList) {
			t.Errorf("Car(Nil) err = %v, want ErrEmptyList", err)
		}
		if _, err := ast.Cdr(ast.Nil); !errors.Is(err, ast.ErrEmptyList) {
			t.Errorf("Cdr(Nil) err = %v, want ErrEmptyList", err)
		}
	})

	t.Run("car and cdr on non-list", func(t *testing.T) {
		for _, v := range []ast.Value{ast.Int(1), ast.String("a"), nil, (*ast.List)(nil), &ast.List{}} {
			if _, err := ast.Car(v); !errors.Is(err, ast.ErrNotAList) {
				t.Errorf("Car(%#v) err = %v, want ErrNotAList", v, err)
			}
			if _, err := ast.Cdr(v); !errors.Is(err, ast.ErrNotAList) {
				t.Errorf("Cdr(%#v) err = %v, want ErrNotAList", v, err)
			}
		}
	})
}
