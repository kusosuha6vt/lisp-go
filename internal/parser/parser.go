// Package parser reads UTF-8 Lisp source text into ast.Value S-expressions.
package parser

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"lisp-go/internal/ast"
)

var (
	// ErrEmptyInput is returned by ParseOne when only whitespace/comments remain.
	ErrEmptyInput = errors.New("parser: empty input")

	// ErrUnclosedList is returned when EOF is reached before a matching ')'.
	ErrUnclosedList = errors.New("parser: missing closing parenthesis")

	// ErrUnexpectedCloseParen is returned when a stray ')' is encountered.
	ErrUnexpectedCloseParen = errors.New("parser: unexpected closing parenthesis")

	// ErrUnclosedString is returned when EOF is reached inside a string literal.
	ErrUnclosedString = errors.New("parser: missing closing quote")

	// ErrDanglingQuote is returned when "'" is not followed by an expression.
	ErrDanglingQuote = errors.New("parser: quote without expression")
)

// ParseOne parses the next S-expression from input and returns the parsed AST
// value along with the remaining unparsed suffix. If input contains only
// whitespace and comments, it returns (nil, "", ErrEmptyInput).
func ParseOne(input string) (ast.Value, string, error) {
	rest := skipIgnored(input)
	if rest == "" {
		return nil, "", ErrEmptyInput
	}
	return parseExpr(rest)
}

// ParseAll parses all top-level S-expressions in input in order.
// An input containing only whitespace/comments returns an empty slice and nil error.
func ParseAll(input string) ([]ast.Value, error) {
	var exprs []ast.Value
	rest := skipIgnored(input)
	for rest != "" {
		val, next, err := parseExpr(rest)
		if err != nil {
			return nil, err
		}
		exprs = append(exprs, val)
		rest = skipIgnored(next)
	}
	return exprs, nil
}

func parseExpr(input string) (ast.Value, string, error) {
	input = skipIgnored(input)
	if input == "" {
		return nil, "", ErrEmptyInput
	}

	switch input[0] {
	case '"':
		return parseString(input)
	case '\'':
		return parseQuote(input)
	case '(':
		return parseList(input[1:])
	case ')':
		return nil, "", fmt.Errorf("%w near %q", ErrUnexpectedCloseParen, preview(input))
	default:
		return parseAtom(input)
	}
}

func parseString(input string) (ast.Value, string, error) {
	// input[0] is '"'
	idx := strings.IndexByte(input[1:], '"')
	if idx < 0 {
		return nil, "", fmt.Errorf("%w near %q", ErrUnclosedString, preview(input))
	}
	content := input[1 : 1+idx]
	rest := input[1+idx+1:]
	return ast.String(content), rest, nil
}

func parseQuote(input string) (ast.Value, string, error) {
	// input[0] is '\''
	after := skipIgnored(input[1:])
	if after == "" || after[0] == ')' {
		return nil, "", fmt.Errorf("%w near %q", ErrDanglingQuote, preview(input))
	}

	quoted, rest, err := parseExpr(after)
	if err != nil {
		return nil, "", err
	}

	tail, err := ast.Cons(quoted, ast.Nil)
	if err != nil {
		return nil, "", err
	}
	list, err := ast.Cons(ast.SFQuote, tail)
	if err != nil {
		return nil, "", err
	}
	return list, rest, nil
}

// parseList parses elements iteratively up to ')' and constructs the immutable
// cons list from right to left so arbitrarily long lists do not exhaust the stack.
func parseList(input string) (ast.Value, string, error) {
	var elems []ast.Value
	rest := skipIgnored(input)

	for {
		if rest == "" {
			return nil, "", ErrUnclosedList
		}
		if rest[0] == ')' {
			rest = rest[1:]
			break
		}

		elem, next, err := parseExpr(rest)
		if err != nil {
			return nil, "", err
		}
		elems = append(elems, elem)
		rest = skipIgnored(next)
	}

	list := ast.Nil
	for i := len(elems) - 1; i >= 0; i-- {
		var err error
		list, err = ast.Cons(elems[i], list)
		if err != nil {
			return nil, "", err
		}
	}
	return list, rest, nil
}

func parseAtom(input string) (ast.Value, string, error) {
	end := 0
	for end < len(input) {
		r, size := utf8.DecodeRuneInString(input[end:])
		if isTokenDelimiter(r) {
			break
		}
		end += size
	}

	token := input[:end]
	rest := input[end:]

	val, err := parseToken(token)
	if err != nil {
		return nil, "", err
	}
	return val, rest, nil
}

func parseToken(token string) (ast.Value, error) {
	switch token {
	case "true":
		return ast.Bool(true), nil
	case "false":
		return ast.Bool(false), nil
	}

	if kw, ok := ast.LookupKeyword(token); ok {
		return kw, nil
	}

	if i, err := strconv.ParseInt(token, 10, 64); err == nil {
		return ast.Int(i), nil
	}

	if f, err := strconv.ParseFloat(token, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return ast.Float(f), nil
	}

	return ast.NewSymbol(token)
}

func skipIgnored(s string) string {
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) || r == ',' {
			i += size
			continue
		}
		if r == ';' {
			nl := strings.IndexByte(s[i:], '\n')
			if nl < 0 {
				return ""
			}
			i += nl + 1
			continue
		}
		break
	}
	return s[i:]
}

func isTokenDelimiter(r rune) bool {
	return unicode.IsSpace(r) || r == ',' || r == '(' || r == ')' || r == '"' || r == ';'
}

func preview(s string) string {
	const maxRunes = 32
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i] + "..."
		}
		count++
	}
	return s
}
