// Package gosource answers questions about single Go source files.
package gosource

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// IsGenerated reports whether the Go file at path was written by a program.
//
// This is the only rule ARS has for it: the standard header, a comment line
// matching ^// Code generated .* DO NOT EDIT\.$ before the package clause
// (https://go.dev/s/generatedcode). File names and other comments do not matter.
// A file without a valid package clause is not a Go file, so it is not generated.
func IsGenerated(path string) (bool, error) {
	mode := parser.PackageClauseOnly | parser.ParseComments | parser.SkipObjectResolution
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, mode)
	if file == nil {
		return false, err // the file could not be read
	}
	// Syntax errors are reported by the parser that loads the packages.
	return ast.IsGenerated(file), nil
}
