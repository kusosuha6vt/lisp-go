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
