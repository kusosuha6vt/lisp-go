package env_test

import (
	"errors"
	"testing"

	"lisp-go/internal/ast"
	"lisp-go/internal/env"
)

func mustSym(t *testing.T, name string) ast.Symbol {
	t.Helper()
	s, err := ast.NewSymbol(name)
	if err != nil {
		t.Fatalf("NewSymbol(%q): %v", name, err)
	}
	return s
}

func TestEnvHierarchyDefineGetSet(t *testing.T) {
	root := env.New(env.Config{})
	x := mustSym(t, "x")
	y := mustSym(t, "y")

	if err := root.Define(x, ast.Int(10)); err != nil {
		t.Fatalf("Define error: %v", err)
	}

	child := root.Child()
	// Shadowing x in child must not alter root.
	if err := child.Define(x, ast.Int(20)); err != nil {
		t.Fatalf("child Define error: %v", err)
	}
	if v, err := child.Get(x); err != nil || v != ast.Int(20) {
		t.Fatalf("child.Get(x) = (%v, %v), want 20", v, err)
	}
	if v, err := root.Get(x); err != nil || v != ast.Int(10) {
		t.Fatalf("root.Get(x) = (%v, %v), want 10", v, err)
	}

	// Set mutates parent binding when not shadowed in child.
	if err := root.Define(y, ast.Int(1)); err != nil {
		t.Fatalf("Define(y): %v", err)
	}
	if err := child.Set(y, ast.Int(99)); err != nil {
		t.Fatalf("child.Set(y): %v", err)
	}
	if v, err := root.Get(y); err != nil || v != ast.Int(99) {
		t.Fatalf("root.Get(y) = (%v, %v), want 99", v, err)
	}

	// Set on undefined symbol must fail, not implicitly define.
	z := mustSym(t, "z")
	if err := child.Set(z, ast.Int(5)); !errors.Is(err, env.ErrUndefined) {
		t.Errorf("Set(undefined) err = %v, want ErrUndefined", err)
	}
	if _, err := child.Get(z); !errors.Is(err, env.ErrUndefined) {
		t.Errorf("Get(undefined) err = %v, want ErrUndefined", err)
	}
}

func TestEnvModes(t *testing.T) {
	t.Run("auto quoting returns unbound symbol", func(t *testing.T) {
		e := env.New(env.Config{AutoQuoting: true})
		foo := mustSym(t, "foo")
		v, err := e.Get(foo)
		if err != nil || v != foo {
			t.Fatalf("Get(foo) = (%v, %v), want foo", v, err)
		}
	})

	t.Run("immutable mode blocks rebind and set", func(t *testing.T) {
		e := env.New(env.Config{ImmutableMode: true})
		a := mustSym(t, "a")
		if err := e.Define(a, ast.Int(1)); err != nil {
			t.Fatalf("first Define failed: %v", err)
		}
		if err := e.Define(a, ast.Int(2)); !errors.Is(err, env.ErrImmutable) {
			t.Errorf("second Define err = %v, want ErrImmutable", err)
		}
		if err := e.Set(a, ast.Int(2)); !errors.Is(err, env.ErrImmutable) {
			t.Errorf("Set err = %v, want ErrImmutable", err)
		}
		// Shadowing in a child scope is still allowed.
		child := e.Child()
		if err := child.Define(a, ast.Int(2)); err != nil {
			t.Errorf("child Define failed in immutable mode: %v", err)
		}
	})

	t.Run("deep parent chain lookup is iterative", func(t *testing.T) {
		root := env.New(env.Config{})
		a := mustSym(t, "a")
		_ = root.Define(a, ast.Int(42))

		var cur ast.Environment = root
		for range 20_000 {
			cur = cur.Child()
		}
		v, err := cur.Get(a)
		if err != nil || v != ast.Int(42) {
			t.Fatalf("deep Get = (%v, %v), want 42", v, err)
		}
	})
}
