package ast

// Environment is the lexical/dynamic binding scope stored inside closures.
type Environment interface {
	Define(sym Symbol, val Value) error
	Get(sym Symbol) (Value, error)
	Set(sym Symbol, val Value) error
	Child() Environment
}

// Lambda represents a lexically scoped function capturing its birth environment.
type Lambda struct {
	Params *List
	Body   Value
	Env    Environment
}

func (*Lambda) isValue() {}

// Dambda represents a dynamically scoped function resolved against the call environment.
type Dambda struct {
	Params *List
	Body   Value
}

func (*Dambda) isValue() {}
