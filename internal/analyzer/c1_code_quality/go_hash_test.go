package c1

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	arsparser "github.com/ingo-eichhorst/agent-readyness/internal/parser"
)

// parseGoSource returns source as a package with one file.
func parseGoSource(t *testing.T, source string) *arsparser.ParsedPackage {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "a.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	return &arsparser.ParsedPackage{Fset: fset, Syntax: []*ast.File{file}}
}

// hashBody returns the hash of a function body.
func hashBody(t *testing.T, body string) uint64 {
	t.Helper()
	file := parseGoSource(t, "package p\nfunc f() {\n"+body+"\n}\n").Syntax[0]
	return hashFileStatements(file)[file.Decls[0].(*ast.FuncDecl).Body]
}

func TestHashFileStatements_Different(t *testing.T) {
	tests := []struct{ name, a, b string }{
		// What is nested in a statement belongs to it.
		{"if body", "if a { b() }", "if a { b = 1 }"},
		{"if condition", "if a == b { c() }", "if a != b { c() }"},
		{"if init", "if a := b(); a { c() }", "if a { c() }"},
		{"else branch", "if a { b() } else { c() }", "if a { b() } else { c(1) }"},
		{"else or not", "if a { b() } else { c() }", "if a { b() }; { c() }"},
		{"else if", "if a { b() } else if c { d() }", "if a { b() } else { d() }"},
		{"for body", "for a { b() }", "for a { b(1) }"},
		{"range body", "for a := range b { c(a) }", "for a := range b { c() }"},
		{"switch case", "switch a { case 1: b() }", "switch a { case 2: b() }"},
		{"case body", "switch a { case 1: b() }", "switch a { case 1: b(1) }"},
		{"switch tag", "switch a { case b: }", "switch { case b: }"},
		{"switch init", "switch a := b(); a { case c: }", "switch a { case c: }"},
		{"type switch body", "switch a.(type) { case b: c() }", "switch a.(type) { case b: c(1) }"},
		{"type switch value", "switch a := b.(type) { case c: d(a) }", "switch b.(type) { case c: d(a) }"},
		{"type switch init", "switch a := b; c.(type) { case d: }", "switch c.(type) { case d: }"},
		{"select case", "select { case <-a: b() }", "select { case a <- b: b() }"},
		{"select body", "select { case <-a: b() }", "select { case <-a: b(1) }"},
		{"block", "{ a() }", "{ a(1) }"},
		{"label", "a: for { b() }", "a: for { b(1) }"},
		{"return", "return a", "return 1"},
		{"return values", "return a, b", "return a, b()"},
		{"defer", "defer a()", "defer a(1)"},
		{"go", "go a.b()", "go a.c()"},
		{"send", "a <- 1", "a <- 2"},
		{"increment", "a++", "a--"},
		{"break", "for { break }", "for { continue }"},
		{"break with label", "a: for { break a }", "a: for { break }"},
		{"declaration", "var a = 1", "var a = 2"},
		{"kind of declaration", "var a = 1", "const a = 1"},
		{"deeply nested", "if a { if a { if a { if a { if a { if a { if a { b() } } } } } } }",
			"if a { if a { if a { if a { if a { if a { if a { b(1) } } } } } } }"},

		// Expressions
		{"function literal", "a(func() { b() })", "a(func() { b(1) })"},
		{"parameters of a function literal", "a(func(b c) {})", "a(func(b, c d) {})"},
		{"composite literal", "a = b{1, 2}", "a = b{1, 3}"},
		{"eleventh element", "a = b{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}", "a = b{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11}"},
		{"keys", "a = b{c: 1}", "a = b{1: 1}"},
		{"index", "a = b[0]", "a = b[1]"},
		{"slice", "a = b[1:]", "a = b[2:]"},
		{"pointer", "a = *b.c", "a = *b.d"},
		{"type assertion", "a = b.(c)", "a = b.(*c)"},
		{"parentheses", "a = (b + c) * d", "a = (b - c) * d"},
		{"target of an assignment", "a.b = c", "a = c"},
		{"name after a dot", "a.b()", "a.c()"},
		{"operator", "a = b + c", "a = b - c"},
		{"sign", "a = -b", "a = +b"},
		{"assignment operator", "a = b", "a += b"},
		{"literal", "a = 1", "a = 2"},
		{"kind of literal", "a = 1", "a = 1.0"},

		// Both sides have the same parts in the same order, only in other places.
		{"statement behind the if", "if a { b(); c() }", "if a { b() }; c()"},
		{"argument of the outer call", "a(b(c), d)", "a(b(c, d))"},
		{"call or argument", "a(b(c))", "a(b, c)"},
		{"order of operations", "a = b - (c - d)", "a = b - c - d"},
		{"bounds of a slice", "a = b[c:]", "a = b[:c]"},
		{"bounds with a capacity", "a = b[c:d]", "a = b[:c:d]"},
		{"init or post", "for a = 1; ; { b() }", "for ; ; a = 1 { b() }"},
		{"key and value", "for a := range b { c() }", "for range b { c() }"},
		{"value or key", "for a, b := range c { d() }", "for a := range c { d() }"},
		{"range with and without a new variable", "for a = range b { c() }", "for a := range b { c() }"},
		{"default of a switch", "switch { case a: b() }", "switch { default: a = b() }"},
		{"default of a select", "select { case <-a: b() }", "select { default: <-a; b() }"},
		{"target or value", "a, b, c = d()", "a, b = c, d()"},
		{"spread argument", "a(b...)", "a(b)"},
		{"type or element", "a = []b{{c, d}}", "a = []b{c{d}}"},
		{"type or value", "var a b", "var a = b"},
		{"two names or a value", "var a, b c", "var a c = b"},
		{"two fields or a type", "var a struct { b, c d }", "var a struct { b d; c d }"},
		{"results or parameters", "var a func(b) c", "var a func(b, c)"},
		{"alias", "type a = b", "type a b"},
		{"direction of a channel", "var a <-chan b", "var a chan<- b"},
		{"where a string ends", `a("b", "cd")`, `a("bc", "d")`},
		{"where a name ends", "a.bc.d()", "a.b.cd()"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if hashBody(t, tt.a) == hashBody(t, tt.b) {
				t.Errorf("%q and %q have the same hash", tt.a, tt.b)
			}
		})
	}
}

func TestHashFileStatements_Same(t *testing.T) {
	tests := []struct{ name, a, b string }{
		{"names of variables", "for i := range a { if i > b { c(i) } }", "for j := range x { if j > y { z(j) } }"},
		{"names in a function literal", "a(func(b c) d { return b })", "e(func(f g) h { return f })"},
		{"names of labels", "a: for { break a }", "b: for { break b }"},
		{"comments", "if a { b() }", "// one\nif a { // two\nb() /* three */ }"},
		{"comments of a declaration", "var ( a = 1 )", "var (\n// one\na = 1 // two\n)"},
		{"line breaks", "a(b, c)", "a(\nb,\nc,\n)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if hashBody(t, tt.a) != hashBody(t, tt.b) {
				t.Errorf("%q and %q have different hashes", tt.a, tt.b)
			}
		})
	}
}

// writeTree writes everything that counts in a syntax tree, field by field. It is slow,
// but it cannot forget a field: whatever is not left out here is compared.
func writeTree(out *strings.Builder, v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			out.WriteString("nil")
			return
		}
		writeTree(out, v.Elem())
	case reflect.Slice:
		out.WriteString("[")
		for i := range v.Len() {
			writeTree(out, v.Index(i))
			out.WriteString(",")
		}
		out.WriteString("]")
	case reflect.Struct:
		out.WriteString(v.Type().Name() + "{")
		for i := range v.NumField() {
			writeField(out, v, i)
		}
		out.WriteString("}")
	default:
		fmt.Fprintf(out, "%#v", v.Interface())
	}
}

func writeField(out *strings.Builder, v reflect.Value, i int) {
	field := v.Type().Field(i)
	switch field.Type {
	case reflect.TypeFor[*ast.CommentGroup](), reflect.TypeFor[*ast.Object]():
		return
	case reflect.TypeFor[token.Pos]():
		// Two positions tell something that is nowhere else in the tree.
		if field.Name == "Ellipsis" && v.Type().Name() == "CallExpr" || field.Name == "Assign" && v.Type().Name() == "TypeSpec" {
			fmt.Fprint(out, v.Field(i).Interface().(token.Pos).IsValid(), ";")
		}
		return
	}
	switch v.Type().Name() + "." + field.Name {
	case "Ident.Name", "EmptyStmt.Implicit":
		return
	case "SelectorExpr.Sel":
		fmt.Fprintf(out, "%q;", v.Field(i).Interface().(*ast.Ident).Name)
		return
	}
	writeTree(out, v.Field(i))
	out.WriteString(";")
}

// All statements of ARS itself: two of them have the same hash if and only if their trees
// are the same.
func TestHashFileStatements_SameAsTree(t *testing.T) {
	hashOfTree := make(map[string]uint64)
	treeOfHash := make(map[uint64]string)
	statements := 0

	root := filepath.Join(testdataDir(), "..", "internal")
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for stmt, hash := range hashFileStatements(file) {
			statements++
			var out strings.Builder
			writeTree(&out, reflect.ValueOf(stmt))
			tree := out.String()
			if known, seen := hashOfTree[tree]; seen && known != hash {
				t.Errorf("%s: one tree with two hashes: %s", path, tree)
			}
			if known, seen := treeOfHash[hash]; seen && known != tree {
				t.Errorf("%s: two trees with one hash:\n%s\n%s", path, known, tree)
			}
			hashOfTree[tree], treeOfHash[hash] = hash, tree
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if statements < 10_000 || len(hashOfTree) < 2_000 || len(hashOfTree) > statements*9/10 {
		t.Errorf("%d statements with %d different trees say too little", statements, len(hashOfTree))
	}
}
