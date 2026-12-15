// Package env implements hierarchical lexical/dynamic variable environments.
package env

import (
	"errors"
	"fmt"

	"lisp-go/internal/ast"
)

var (
	// ErrUndefined is returned when reading or setting an unbound symbol.
	ErrUndefined = errors.New("env: undefined symbol")

	// ErrImmutable is returned when trying to rebind or mutate in immutable mode.
	ErrImmutable = errors.New("env: cannot mutate binding in immutable mode")
)

// Config controls binding semantics shared across an environment hierarchy.
type Config struct {
	AutoQuoting   bool
	ImmutableMode bool
}

// Env is a chained scope mapping symbol names to AST values.
type Env struct {
	parent *Env
	values map[string]ast.Value
	cfg    *Config
}

// New creates a root environment with the given configuration.
func New(cfg Config) *Env {
	c := cfg
	return &Env{
		values: make(map[string]ast.Value),
		cfg:    &c,
	}
}

// Child creates a new child scope inheriting parent's bindings and config.
func (e *Env) Child() ast.Environment {
	return &Env{
		parent: e,
		values: make(map[string]ast.Value),
		cfg:    e.cfg,
	}
}

// Define binds sym to val in the current scope only.
func (e *Env) Define(sym ast.Symbol, val ast.Value) error {
	name, err := ast.SymbolName(sym)
	if err != nil {
		return err
	}
	if e.cfg.ImmutableMode {
		if _, exists := e.values[name]; exists {
			return fmt.Errorf("%w: %s", ErrImmutable, name)
		}
	}
	e.values[name] = val
	return nil
}

// Get looks up sym iteratively up the parent chain.
func (e *Env) Get(sym ast.Symbol) (ast.Value, error) {
	name, err := ast.SymbolName(sym)
	if err != nil {
		return nil, err
	}
	for cur := e; cur != nil; cur = cur.parent {
		if val, ok := cur.values[name]; ok {
			return val, nil
		}
	}
	if e.cfg.AutoQuoting {
		return sym, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUndefined, name)
}

// Set finds sym iteratively up the parent chain and updates it in place.
// Setting an undefined symbol returns ErrUndefined rather than implicitly defining it.
func (e *Env) Set(sym ast.Symbol, val ast.Value) error {
	name, err := ast.SymbolName(sym)
	if err != nil {
		return err
	}
	if e.cfg.ImmutableMode {
		return fmt.Errorf("%w: %s", ErrImmutable, name)
	}
	for cur := e; cur != nil; cur = cur.parent {
		if _, ok := cur.values[name]; ok {
			cur.values[name] = val
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrUndefined, name)
}
