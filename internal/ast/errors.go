package ast

import "errors"

var (
	// ErrNotAList is returned when a list operation receives a non-list value
	// (including attempts to create dotted pairs with Cons).
	ErrNotAList = errors.New("ast: value is not a list")

	// ErrEmptyList is returned when Car or Cdr is called on Nil.
	ErrEmptyList = errors.New("ast: list is empty")

	// ErrNotASymbol is returned when a symbol operation receives a non-symbol value.
	ErrNotASymbol = errors.New("ast: value is not a symbol")

	// ErrEmptySymbol is returned when attempting to construct a symbol with an empty name.
	ErrEmptySymbol = errors.New("ast: symbol name must not be empty")

	// ErrInvalidValue is returned when a nil or uninitialized AST value is encountered.
	ErrInvalidValue = errors.New("ast: invalid or nil value")
)
