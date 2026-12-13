package ast

import (
	"fmt"
	"unique"
)

// Symbol is an immutable, interned identifier name.
// Two symbols created with the same name share the same canonical handle and
// compare equal with == in O(1) time.
type Symbol struct {
	handle unique.Handle[string]
}

func (Symbol) isValue() {}

// NewSymbol returns the interned Symbol for name.
// An empty name is rejected with ErrEmptySymbol.
func NewSymbol(name string) (Symbol, error) {
	if name == "" {
		return Symbol{}, ErrEmptySymbol
	}
	return Symbol{handle: unique.Make(name)}, nil
}

// Name returns the underlying string name of the symbol.
func (s Symbol) Name() string {
	if !s.isValid() {
		return ""
	}
	return s.handle.Value()
}

// SymbolName extracts the name from a Symbol Value, returning ErrNotASymbol
// if v is not a valid symbol.
func SymbolName(v Value) (string, error) {
	s, ok := v.(Symbol)
	if !ok || !s.isValid() {
		return "", fmt.Errorf("symbol-name: %w", ErrNotASymbol)
	}
	return s.handle.Value(), nil
}

// IsSymbol reports whether v is a valid interned Symbol.
func IsSymbol(v Value) bool {
	s, ok := v.(Symbol)
	return ok && s.isValid()
}

func (s Symbol) isValid() bool {
	return s.handle != (unique.Handle[string]{})
}
