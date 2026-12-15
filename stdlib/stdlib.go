// Package stdlib embeds the Lisp standard library source.
package stdlib

import _ "embed"

// Source contains the embedded Lisp standard library (lib.ls).
//
//go:embed lib.ls
var Source string
