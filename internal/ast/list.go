package ast

import "fmt"

// List is an immutable singly linked list (cons cell) forming the tree
// structure of Lisp S-expressions. Its fields are unexported so all callers
// interact exclusively through the ADT operations: Cons, Car, Cdr, Nil,
// IsList, and IsNil.
type List struct {
	head Value
	tail *List
}

func (*List) isValue() {}

// Nil is the unique singleton empty list shared by the entire program.
// All proper lists terminate at Nil.
var Nil = &List{}

// Cons prepends head onto an existing list tail and returns a new list without
// modifying tail. Dotted pairs are disallowed: tail must be a valid list.
func Cons(head Value, tail Value) (*List, error) {
	if head == nil {
		return nil, fmt.Errorf("cons head: %w", ErrInvalidValue)
	}
	if s, ok := head.(Symbol); ok && !s.isValid() {
		return nil, fmt.Errorf("cons head: %w", ErrInvalidValue)
	}

	tailList, ok := asValidList(tail)
	if !ok {
		return nil, fmt.Errorf("cons tail: %w", ErrNotAList)
	}

	return &List{
		head: head,
		tail: tailList,
	}, nil
}

// Car returns the first element (head) of a non-empty list.
func Car(v Value) (Value, error) {
	l, ok := asValidList(v)
	if !ok {
		return nil, fmt.Errorf("car: %w", ErrNotAList)
	}
	if l == Nil {
		return nil, fmt.Errorf("car: %w", ErrEmptyList)
	}
	return l.head, nil
}

// Cdr returns the remainder (tail) of a non-empty list.
func Cdr(v Value) (*List, error) {
	l, ok := asValidList(v)
	if !ok {
		return nil, fmt.Errorf("cdr: %w", ErrNotAList)
	}
	if l == Nil {
		return nil, fmt.Errorf("cdr: %w", ErrEmptyList)
	}
	return l.tail, nil
}

// IsList reports whether v is a valid list (including Nil).
func IsList(v Value) bool {
	_, ok := asValidList(v)
	return ok
}

// IsNil reports whether v is the singleton empty list Nil.
func IsNil(v Value) bool {
	l, ok := v.(*List)
	return ok && l == Nil
}

func asValidList(v Value) (*List, bool) {
	l, ok := v.(*List)
	if !ok || l == nil {
		return nil, false
	}
	// Reject zero-initialized &List{} constructed outside Cons/Nil.
	if l != Nil && l.tail == nil {
		return nil, false
	}
	return l, true
}
