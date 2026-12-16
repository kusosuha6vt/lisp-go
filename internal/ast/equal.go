package ast

// Equal reports whether two AST values are strictly equal in both type and
// structure. In particular, Int(1) != Float(1.0), Int(1) != Bool(true), and
// Symbol("x") != String("x"). List spines are compared iteratively.
func Equal(a, b Value) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	switch av := a.(type) {
	case Int:
		bv, ok := b.(Int)
		return ok && av == bv
	case Float:
		bv, ok := b.(Float)
		return ok && av == bv
	case String:
		bv, ok := b.(String)
		return ok && av == bv
	case Bool:
		bv, ok := b.(Bool)
		return ok && av == bv
	case Symbol:
		bv, ok := b.(Symbol)
		return ok && av.isValid() && bv.isValid() && av == bv
	case Op:
		bv, ok := b.(Op)
		return ok && av == bv
	case Pred:
		bv, ok := b.(Pred)
		return ok && av == bv
	case SpecialForm:
		bv, ok := b.(SpecialForm)
		return ok && av == bv
	case *List:
		bv, ok := b.(*List)
		if !ok {
			return false
		}
		return equalLists(av, bv)
	case *Lambda:
		bv, ok := b.(*Lambda)
		return ok && av == bv
	case *Dambda:
		bv, ok := b.(*Dambda)
		return ok && av == bv
	case *Racro:
		bv, ok := b.(*Racro)
		return ok && av == bv
	default:
		return false
	}
}

func equalLists(a, b *List) bool {
	la, okA := asValidList(a)
	lb, okB := asValidList(b)
	if !okA || !okB {
		return false
	}

	for !IsNil(la) && !IsNil(lb) {
		if !Equal(la.head, lb.head) {
			return false
		}
		la = la.tail
		lb = lb.tail
	}
	return IsNil(la) && IsNil(lb)
}
