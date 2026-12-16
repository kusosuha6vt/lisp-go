package ast

// Op represents a built-in variadic arithmetic or string operator.
type Op uint8

const (
	OpAdd Op = iota + 1
	OpSub
	OpMul
	OpDiv
	OpMod
	OpConcat
)

func (Op) isValue() {}

// Pred represents a built-in variadic comparison predicate.
type Pred uint8

const (
	PredEq Pred = iota + 1
	PredGt
	PredLt
	PredGte
	PredLte
)

func (Pred) isValue() {}

// SpecialForm represents a core language special form keyword.
type SpecialForm uint8

const (
	SFQuote SpecialForm = iota + 1
	SFTypeof
	SFCons
	SFCar
	SFCdr
	SFCond
	SFEval
	SFSymbol
	SFDo
	SFPrint
	SFRead
	SFDef
	SFSet
	SFLambda
	SFDambda
	SFRacro
	SFDefmacro
	SFPanic
)

func (SpecialForm) isValue() {}

// valueToString is the single source of truth mapping core keyword AST values
// to their textual representation. stringToValue is derived automatically.
var valueToString = map[Value]string{
	OpAdd:    "+",
	OpSub:    "-",
	OpMul:    "*",
	OpDiv:    "/",
	OpMod:    "%",
	OpConcat: "++",

	PredEq:  "=",
	PredGt:  ">",
	PredLt:  "<",
	PredGte: ">=",
	PredLte: "<=",

	SFQuote:  "quote",
	SFTypeof: "typeof",
	SFCons:   "cons",
	SFCar:    "car",
	SFCdr:    "cdr",
	SFCond:   "cond",
	SFEval:   "eval",
	SFSymbol: "symbol",
	SFDo:     "do",
	SFPrint:  "print",
	SFRead:   "read",
	SFDef:    "def",
	SFSet:    "set!",
	SFLambda:   "lambda",
	SFDambda:   "dambda",
	SFRacro:    "racro",
	SFDefmacro: "defmacro",
	SFPanic:    "panic",
}

var stringToValue map[string]Value

func init() {
	stringToValue = make(map[string]Value, len(valueToString))
	for val, text := range valueToString {
		stringToValue[text] = val
	}
}

// KeywordString returns the canonical text for a core keyword AST value
// (Op, Pred, or SpecialForm).
func KeywordString(v Value) (string, bool) {
	s, ok := valueToString[v]
	return s, ok
}

// LookupKeyword resolves a token string to its core keyword AST value
// (Op, Pred, or SpecialForm), if registered.
func LookupKeyword(token string) (Value, bool) {
	v, ok := stringToValue[token]
	return v, ok
}
