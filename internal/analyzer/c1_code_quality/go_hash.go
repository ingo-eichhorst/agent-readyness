package c1

import (
	"encoding/binary"
	"go/ast"
	"hash/fnv"
	"reflect"
)

// openNode is a node whose children are still being visited.
type openNode struct {
	node  ast.Node
	start int // where the bytes of the node begin in the buffer
}

// hashFileStatements returns a hash for every statement of a file. Two statements have
// the same hash if their syntax trees are equal all the way down, with everything that is
// nested in them: bodies, else branches, cases, init statements and function literals.
//
// Names of identifiers and comments do not count, so a copy with renamed variables is
// still a copy. That includes names of functions and types, true, false and nil. Names
// after a dot, operators and literals do count.
//
// The bytes of a node are its type, its own properties and the hashes of its children,
// which all have the same length. So each node is hashed once, however deep it is nested,
// and two different trees never write the same bytes, short of a collision of the 64-bit
// hash.
func hashFileStatements(file *ast.File) map[ast.Stmt]uint64 {
	hashes := make(map[ast.Stmt]uint64)
	digest := fnv.New64a()
	var buf []byte
	var open []openNode

	ast.Inspect(file, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.CommentGroup:
			return false
		case nil: // all children of the last open node are done
			last := open[len(open)-1]
			open = open[:len(open)-1]
			digest.Reset()
			digest.Write(buf[last.start:])
			sum := digest.Sum64()
			if stmt, ok := last.node.(ast.Stmt); ok {
				hashes[stmt] = sum
			}
			buf = binary.BigEndian.AppendUint64(buf[:last.start], sum)
			return true
		}
		open = append(open, openNode{n, len(buf)})
		buf = appendNodeProperties(buf, n)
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

func appendCount(buf []byte, count int) []byte {
	return binary.AppendUvarint(buf, uint64(count))
}

// appendString puts the length first, so that the end of the string is clear.
func appendString(buf []byte, s string) []byte {
	return append(appendCount(buf, len(s)), s...)
}

func appendFlags(buf []byte, flags ...bool) []byte {
	for _, flag := range flags {
		if flag {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	}
	return buf
}
