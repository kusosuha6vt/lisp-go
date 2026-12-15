package eval

import "errors"

var (
	// ErrArity is returned when a form or operator receives an invalid number of arguments.
	ErrArity = errors.New("eval: wrong number of arguments")

	// ErrType is returned when an operation or form receives an argument of an incompatible type.
	ErrType = errors.New("eval: type mismatch")

	// ErrDivisionByZero is returned on division or modulo by zero.
	ErrDivisionByZero = errors.New("eval: division by zero")

	// ErrNotCallable is returned when the evaluated head of a list cannot be called.
	ErrNotCallable = errors.New("eval: head is not callable")

	// ErrNoMatchingCondBranch is returned when no branch in a cond form matches.
	ErrNoMatchingCondBranch = errors.New("eval: no matching cond branch")

	// ErrRead is returned when the read special form fails to read or parse input.
	ErrRead = errors.New("eval: read failed")

	// ErrPanic is returned when the Lisp panic/error special form is invoked.
	ErrPanic = errors.New("eval: panic")
)
