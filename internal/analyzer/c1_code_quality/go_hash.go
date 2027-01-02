package c1

import (
	"go/ast"
	"reflect"
)

// hashFileStatements returns a hash for every statement of a file. Two statements have
// the same hash if their syntax trees are equal all the way down, with everything that is
// nested in them: bodies, else branches, cases, init statements and function literals.
//
// Names of identifiers and comments do not count, so a copy with renamed variables is
// still a copy. That includes names of functions and types, true, false and nil. Names
// after a dot, operators and literals do count.
//
// hashTree applies the same rule to Python and TypeScript.
func hashFileStatements(file *ast.File) map[ast.Stmt]uint64 {
	hashes := make(map[ast.Stmt]uint64)
	hasher := newNodeHasher()
	var open []ast.Node

	ast.Inspect(file, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.CommentGroup:
			return false
		case nil: // all children of the last open node are done
			sum := hasher.close()
			if stmt, ok := open[len(open)-1].(ast.Stmt); ok {
				hashes[stmt] = sum
			}
			open = open[:len(open)-1]
			return true
		}
		open = append(open, n)
		hasher.open()
		hasher.buf = appendNodeProperties(hasher.buf, n)
		return true
	})
	return hashes
}

// appendNodeProperties appends the type of a node and everything about it that its
// children do not tell: operators, literals, names after a dot, how long its lists are and
// which of its optional parts are there. Without the last one, a[:x] and a[x:] would be the
// same. In some nodes the types of the children tell that too. It is written all the same,
// so that it holds without a proof for each type.
func appendNodeProperties(buf []byte, node ast.Node) []byte {
	buf = appendString(buf, reflect.TypeOf(node).Elem().Name())

	switch n := node.(type) {
	// Operators, literals and names
	case *ast.BasicLit:
		return appendString(append(buf, byte(n.Kind)), n.Value)
	case *ast.SelectorExpr:
		return appendString(buf, n.Sel.Name)
	case *ast.BinaryExpr:
		return append(buf, byte(n.Op))
	case *ast.UnaryExpr:
		return append(buf, byte(n.Op))
	case *ast.IncDecStmt:
		return append(buf, byte(n.Tok))
	case *ast.BranchStmt:
		return append(buf, byte(n.Tok))
	case *ast.GenDecl:
		return append(buf, byte(n.Tok))
	case *ast.ChanType:
		return append(buf, byte(n.Dir))
	case *ast.AssignStmt:
		return appendCount(append(buf, byte(n.Tok)), len(n.Lhs))

	// Lists that another child follows
	case *ast.CaseClause:
		return appendCount(buf, len(n.List))
	case *ast.Field:
		return appendCount(buf, len(n.Names))
	case *ast.ValueSpec:
		return appendFlags(appendCount(buf, len(n.Names)), n.Type != nil)

	// Optional parts
	case *ast.CallExpr:
		return appendFlags(buf, n.Ellipsis.IsValid())
	case *ast.CompositeLit:
		return appendFlags(buf, n.Type != nil)
	case *ast.SliceExpr:
		return appendFlags(buf, n.Low != nil, n.High != nil, n.Max != nil)
	case *ast.FuncType:
		return appendFlags(buf, n.TypeParams != nil, n.Results != nil)
	case *ast.TypeSpec:
		return appendFlags(buf, n.TypeParams != nil, n.Assign.IsValid())
	case *ast.IfStmt:
		return appendFlags(buf, n.Init != nil, n.Else != nil)
	case *ast.ForStmt:
		return appendFlags(buf, n.Init != nil, n.Cond != nil, n.Post != nil)
	case *ast.RangeStmt:
		return appendFlags(append(buf, byte(n.Tok)), n.Key != nil, n.Value != nil)
	case *ast.SwitchStmt:
		return appendFlags(buf, n.Init != nil, n.Tag != nil)
	case *ast.TypeSwitchStmt:
		return appendFlags(buf, n.Init != nil)
	case *ast.CommClause:
		return appendFlags(buf, n.Comm != nil)
	}
	return buf
}
