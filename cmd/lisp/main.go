package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"lisp-go/internal/ast"
	"lisp-go/internal/eval"
	"lisp-go/internal/parser"
	"lisp-go/stdlib"
)

func main() {
	reader := bufio.NewReader(os.Stdin)
	ev := eval.New(eval.WithIO(reader, os.Stdout))

	if _, err := ev.EvalSource(stdlib.Source); err != nil {
		fmt.Fprintf(os.Stderr, "Stdlib Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintln(os.Stdout, "lisp-go REPL (:l <file> to load, :s ei to toggle iterative eval, Ctrl+D to exit)")
	for {
		if ev.EvalIterEnabled() {
			fmt.Fprint(os.Stdout, "i>> ")
		} else {
			fmt.Fprint(os.Stdout, "r>> ")
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && strings.TrimSpace(line) == "" {
				fmt.Fprintln(os.Stdout)
				return
			}
			if !errors.Is(err, io.EOF) {
				fmt.Fprintf(os.Stderr, "Input Error: %v\n", err)
				os.Exit(1)
			}
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == ":s ei" {
			ev.SetEvalIter(!ev.EvalIterEnabled())
			fmt.Fprintf(os.Stdout, "eval_iter = %v\n", ev.EvalIterEnabled())
			if errors.Is(err, io.EOF) {
				return
			}
			continue
		}
		if strings.HasPrefix(trimmed, ":l ") {
			path := strings.TrimSpace(strings.TrimPrefix(trimmed, ":l "))
			res, loadErr := ev.LoadFile(path)
			if loadErr != nil {
				fmt.Fprintf(os.Stderr, "Load Error: %v\n", loadErr)
			} else if out, showErr := ast.Show(res); showErr == nil {
				fmt.Fprintln(os.Stdout, out)
			}
			if errors.Is(err, io.EOF) {
				return
			}
			continue
		}

		exprs, parseErr := parser.ParseAll(line)
		if parseErr != nil {
			fmt.Fprintf(os.Stderr, "Parse Error: %v\n", parseErr)
			continue
		}

		for _, expr := range exprs {
			expanded, expandErr := ev.MacroExpand(expr)
			if expandErr != nil {
				fmt.Fprintf(os.Stderr, "MacroExpand Error: %v\n", expandErr)
				continue
			}
			res, evalErr := ev.Eval(expanded)
			if evalErr != nil {
				fmt.Fprintf(os.Stderr, "Eval Error: %v\n", evalErr)
				continue
			}
			out, showErr := ast.Show(res)
			if showErr != nil {
				fmt.Fprintf(os.Stderr, "Show Error: %v\n", showErr)
				continue
			}
			fmt.Fprintln(os.Stdout, out)
		}

		if errors.Is(err, io.EOF) {
			return
		}
	}
}
