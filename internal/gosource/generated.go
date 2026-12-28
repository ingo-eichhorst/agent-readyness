// Package gosource answers questions about single Go source files.
package gosource

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// IsGenerated reports whether the Go file at path was written by a program.
//
// This is the only rule ARS has for it: the standard header, a line comment
// matching ^// Code generated .* DO NOT EDIT\.$ before the package clause
// (https://go.dev/s/generatedcode). File names and other comments do not matter.
func IsGenerated(path string) (bool, error) {
	mode := parser.PackageClauseOnly | parser.ParseComments | parser.SkipObjectResolution
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, mode)
	if file == nil {
		return false, err // the file could not be read
	}
	// A syntax error still yields the comments read so far. It is not this
	// function's business to report it.
	return ast.IsGenerated(file), nil
}
