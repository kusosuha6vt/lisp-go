package ast

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Show serializes an AST value into its canonical Lisp textual representation.
// It returns a string rather than printing to stdout so it can be composed
// recursively, tested, and verified against the parser round-trip invariant.
func Show(v Value) (string, error) {
	var b strings.Builder
	if err := writeShow(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

// Repr returns the display representation of an AST value used by ++, print,
// read, and symbol: top-level String values are returned without surrounding
// quotes, while all other values (including strings nested inside lists) use Show.
func Repr(v Value) (string, error) {
	if s, ok := v.(String); ok {
		return string(s), nil
	}
	return Show(v)
}

// TypeName returns the Lisp type name reported by the typeof special form.
func TypeName(v Value) (string, error) {
	if v == nil {
		return "", fmt.Errorf("typeof: %w", ErrInvalidValue)
	}
	switch val := v.(type) {
	case Int:
		return "int", nil
	case Float:
		return "float", nil
	case String:
		return "str", nil
	case Bool:
		return "bool", nil
	case Symbol:
		if !val.isValid() {
			return "", fmt.Errorf("typeof: %w", ErrInvalidValue)
		}
		return "symbol", nil
	case *List:
		if _, ok := asValidList(val); !ok {
			return "", fmt.Errorf("typeof: %w", ErrInvalidValue)
		}
		return "list", nil
	case Op:
		return "op", nil
	case Pred:
		return "pred", nil
	case SpecialForm:
		return "special-form", nil
	case *Lambda:
		return "lambda", nil
	case *Dambda:
		return "dambda", nil
	case *Racro:
		return "racro", nil
	default:
		return "", fmt.Errorf("typeof: unsupported type %T: %w", v, ErrInvalidValue)
	}
}

func writeShow(b *strings.Builder, v Value) error {
	if v == nil {
		return fmt.Errorf("show: %w", ErrInvalidValue)
	}

	switch val := v.(type) {
	case Int:
		b.WriteString(strconv.FormatInt(int64(val), 10))
		return nil

	case Float:
		b.WriteString(formatFloat(float64(val)))
		return nil

	case Bool:
		if val {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return nil

	case String:
		b.WriteByte('"')
		b.WriteString(string(val))
		b.WriteByte('"')
		return nil

	case Symbol:
		if !val.isValid() {
			return fmt.Errorf("show: %w", ErrInvalidValue)
		}
		b.WriteString(val.Name())
		return nil

	case *List:
		l, ok := asValidList(val)
		if !ok {
			return fmt.Errorf("show: %w", ErrInvalidValue)
		}
		b.WriteByte('(')
		first := true
		for !IsNil(l) {
			if !first {
				b.WriteByte(' ')
			}
			first = false
			if err := writeShow(b, l.head); err != nil {
				return err
			}
			l = l.tail
		}
		b.WriteByte(')')
		return nil

	case Op, Pred, SpecialForm:
		text, ok := KeywordString(val)
		if !ok {
			return fmt.Errorf("show: unknown keyword %v: %w", val, ErrInvalidValue)
		}
		b.WriteString(text)
		return nil

	case *Lambda:
		if val == nil {
			return fmt.Errorf("show: %w", ErrInvalidValue)
		}
		return writeCallable(b, SFLambda, val.Params, val.Body)

	case *Dambda:
		if val == nil {
			return fmt.Errorf("show: %w", ErrInvalidValue)
		}
		return writeCallable(b, SFDambda, val.Params, val.Body)

	case *Racro:
		if val == nil {
			return fmt.Errorf("show: %w", ErrInvalidValue)
		}
		return writeCallable(b, SFRacro, val.Params, val.Body)

	default:
		return fmt.Errorf("show: unsupported type %T: %w", v, ErrInvalidValue)
	}
}

// formatFloat formats a float64 so that integral finite values retain a
// trailing ".0" (e.g. 1.0 -> "1.0"), preserving type distinction from Int
// across print/read round-trips.
func formatFloat(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

func writeCallable(b *strings.Builder, kw SpecialForm, params *List, body Value) error {
	name, _ := KeywordString(kw)
	b.WriteByte('(')
	b.WriteString(name)
	b.WriteByte(' ')
	if err := writeShow(b, params); err != nil {
		return err
	}
	b.WriteByte(' ')
	if err := writeShow(b, body); err != nil {
		return err
	}
	b.WriteByte(')')
	return nil
}
