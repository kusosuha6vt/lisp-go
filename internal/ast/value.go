// Package ast defines the core Abstract Syntax Tree value types, the immutable
// List ADT, the interned Symbol ADT, and AST serialization (Show).
package ast

// Value represents any node in the Lisp AST.
// The interface is sealed to this package via the unexported isValue method.
type Value interface {
	isValue()
}

// Int represents a 64-bit signed integer primitive.
type Int int64

// Float represents a 64-bit IEEE-754 floating-point primitive.
type Float float64

// String represents an immutable string primitive.
type String string

// Bool represents a boolean primitive (true or false).
type Bool bool

func (Int) isValue()    {}
func (Float) isValue()  {}
func (String) isValue() {}
func (Bool) isValue()   {}
