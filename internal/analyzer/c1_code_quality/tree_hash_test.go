package c1

import (
	"slices"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// parseTreeSource returns source as a file. The name decides about the language.
func parseTreeSource(t *testing.T, name, source string) *parser.ParsedTreeSitterFile {
	t.Helper()
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tsParser.Close)
	lang := types.LangTypeScript
	if strings.HasSuffix(name, ".py") {
		lang = types.LangPython
	}
	tree, err := tsParser.ParseFile(lang, name[strings.LastIndex(name, "."):], []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tree.Close)
	return &parser.ParsedTreeSitterFile{RelPath: name, Tree: tree, Content: []byte(source), Language: lang}
}

func treeConfig(file *parser.ParsedTreeSitterFile) langDupConfig {
	if file.Language == types.LangPython {
		return pyDupConfig
	}
	return tsDupConfig
}

// hashSource returns the hashes of the statements at the top level of a file.
func hashSource(t *testing.T, name, source string) []uint64 {
	t.Helper()
	file := parseTreeSource(t, name, source)
	var hashes []uint64
	for _, stmt := range hashTree(file.Tree.RootNode(), name, file.Content, treeConfig(file))[0] {
		hashes = append(hashes, stmt.hash)
	}
	return hashes
}

type codePair struct{ name, a, b string }

// Code that is no copy of the other. Most pairs have their counterpart in
// TestHashFileStatements_Different.
var differentPython = []codePair{
	{"if body", "if a:\n  b()", "if a:\n  b = 1"},
	{"if condition", "if a == b:\n  c()", "if a != b:\n  c()"},
	{"else branch", "if a:\n  b()\nelse:\n  c()", "if a:\n  b()\nelse:\n  c(1)"},
	{"else or not", "if a:\n  b()\nelse:\n  c()", "if a:\n  b()\nc()"},
	{"elif", "if a:\n  b()\nelif c:\n  d()", "if a:\n  b()\nelse:\n  d()"},
	{"for body", "for a in b:\n  c(a)", "for a in b:\n  c()"},
	{"match case", "match a:\n  case 1: b()", "match a:\n  case 2: b()"},
	{"name after a dot in a case", "match a:\n  case B.C: d()", "match a:\n  case B.D: d()"},
	{"except", "try:\n  a()\nexcept b.C:\n  pass", "try:\n  a()\nexcept b.D:\n  pass"},
	{"return", "return a", "return 1"},
	{"is or is not", "a = b is c", "a = b is not c"},
	{"and or or", "a = b and c", "a = b or c"},
	{"operator", "a = b + c", "a = b - c"},
	{"order of operations", "a = b - (c - d)", "a = b - c - d"},
	{"assignment operator", "a = b", "a += b"},
	{"name after a dot", "a.b()", "a.c()"},
	{"where a name ends", "a.bc.d()", "a.b.cd()"},
	{"literal", "a = 1", "a = 2"},
	{"kind of literal", "a = 1", "a = 1.0"},
	{"constants", "a = True", "a = False"},
	{"string", "a = 'b'", "a = 'c'"},
	{"where a string ends", "a('b', 'cd')", "a('bc', 'd')"},
	{"text around an escape", `a = "b\nc"`, `a = "b\nd"`},
	{"space between escapes", `a = "\n\n"`, `a = "\n \n"`},
	{"text around a brace", `a = f"b{{c"`, `a = f"b{{d"`},
	{"prefix of a string", "a = b'c'", "a = r'c'"},
	{"text in an f-string", "a = f'b {c}'", "a = f'd {c}'"},
	{"value in an f-string", "a = f'{b.c}'", "a = f'{b.d}'"},
	{"format in an f-string", "a = f'{b:>3}'", "a = f'{b:<3}'"},
	{"width in an f-string", "a = f'{b:{c}d}'", "a = f'{b:{c.e}d}'"},
	{"conversion in an f-string", "a = f'{b!r}'", "a = f'{b!s}'"},
	{"docstring", "def a():\n  'b'\n  return c", "def a():\n  'd'\n  return c"},
	{"bounds of a slice", "a = b[c:]", "a = b[:c]"},
	{"key of a dict", "a = {'b': 1}", "a = {'c': 1}"},
	{"keyword argument or not", "a(b=c)", "a(c)"},
	{"value of a keyword argument", "a(b=1)", "a(b=2)"},
	{"spread argument", "a(*b)", "a(**b)"},
	{"type after a dot", "a: b.C = d", "a: b.D = d"},
	{"type or not", "a: b = c", "a = c"},
	{"decorator", "@a.b\ndef c(): pass", "@a.d\ndef c(): pass"},
	{"async", "async def a(): pass", "def a(): pass"},
	{"imported module", "import a", "import b"},
	{"module with another name", "import a as b", "import c as b"},
	{"module of imported names", "from a import b", "from c import b"},
	{"relative module", "from .a import b", "from .c import b"},
	{"folder of a module", "from .a import b", "from ..a import b"},
	{"argument of the outer call", "a(b(c), d)", "a(b(c, d))"},
	{"eleventh element", "a = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10]", "a = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11]"},
	{"deeply nested", nestedCode("if a:\n", "b()"), nestedCode("if a:\n", "b(1)")},
}

// nestedCode puts code into twelve levels of Python blocks.
func nestedCode(block, code string) string {
	var out strings.Builder
	for depth := range 12 {
		out.WriteString(strings.Repeat(" ", depth) + block)
	}
	return out.String() + strings.Repeat(" ", 12) + code
}

var differentTypeScript = []codePair{
	{"if body", "if (a) { b() }", "if (a) { b = 1 }"},
	{"if condition", "if (a == b) { c() }", "if (a === b) { c() }"},
	{"else branch", "if (a) { b() } else { c() }", "if (a) { b() } else { c(1) }"},
	{"else or not", "if (a) { b() } else { c() }", "if (a) { b() } { c() }"},
	{"for body", "for (const a of b) { c(a) }", "for (const a of b) { c() }"},
	{"of or in", "for (const a of b) { c(a) }", "for (const a in b) { c(a) }"},
	{"init or post", "for (a = 1;;) { b() }", "for (;;a = 1) { b() }"},
	{"switch case", "switch (a) { case 1: b() }", "switch (a) { case 2: b() }"},
	{"const or let", "const a = b", "let a = b"},
	{"operator", "a = b + c", "a = b - c"},
	{"optional chain", "a.b()", "a?.b()"},
	{"name after an optional chain", "a?.b()", "a?.c()"},
	{"name after a dot", "a.b()", "a.c()"},
	{"comment before the name", "a. /* b */ c()", "a. /* b */ d()"},
	{"private name after a dot", "this.#a()", "this.#b()"},
	{"non-null", "a = b!", "a = b"},
	{"literal", "a = 1", "a = 2"},
	{"constants", "a = null", "a = undefined"},
	{"string", "a = 'b'", "a = 'c'"},
	{"where a string ends", "a('b', 'cd')", "a('bc', 'd')"},
	{"text around an escape", `a = "b\nc"`, `a = "b\nd"`},
	{"template", "a = `b ${c}`", "a = `d ${c}`"},
	{"space in a template", "a = `${b} ${c}`", "a = `${b}${c}`"},
	{"value in a template", "a = `${b.c}`", "a = `${b.d}`"},
	{"tag of a template", "a = b.c`d`", "a = b.e`d`"},
	{"regular expression", "a = /b/g", "a = /c/g"},
	{"flags of a regular expression", "a = /b/g", "a = /b/i"},
	{"function literal", "a(() => b())", "a(() => b(1))"},
	{"await", "a = await b()", "a = b()"},
	{"quoted key", "a = {'b': 1}", "a = {'c': 1}"},
	{"value of a key", "a = {b: 1}", "a = {b: 2}"},
	{"short form of a key", "a = {b}", "a = {b: b}"},
	{"computed key", "a = {[b.c]: 1}", "a = {[b.d]: 1}"},
	{"spread", "a = {...b}", "a = {b}"},
	{"built-in type", "let a: string", "let a: number"},
	{"type after a dot", "let a: b.C", "let a: b.D"},
	{"optional field", "interface a { b: c }", "interface a { b?: c }"},
	{"union or intersection", "type a = b | c", "type a = b & c"},
	{"type argument", "a<b.C>()", "a<b.D>()"},
	{"cast", "a = b as c.D", "a = b as c.E"},
	{"imported module", "import { a } from 'b'", "import { a } from 'c'"},
	{"accessibility", "class a { private b = 1 }", "class a { public b = 1 }"},
	{"eleventh element", "a = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10]", "a = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11]"},
	{"deeply nested", strings.Repeat("if (a) { ", 12) + "b()" + strings.Repeat(" }", 12),
		strings.Repeat("if (a) { ", 12) + "b(1)" + strings.Repeat(" }", 12)},
	{"missing bracket", "a(b", "a(b)"},
}

var differentTSX = []codePair{
	{"tag", "a = <div/>", "a = <span/>"},
	{"component after a dot", "a = <B.C/>", "a = <B.D/>"},
	{"tag or component", "a = <div/>", "a = <Div/>"},
	{"value of an attribute", `a = <b c="d"/>`, `a = <b c="e"/>`},
	{"attribute or not", "a = <b c/>", "a = <b/>"},
	{"text", "a = <b>c</b>", "a = <b>d</b>"},
	{"expression in text", "a = <b>{c.d}</b>", "a = <b>{c.e}</b>"},
	{"character reference", "a = <b>&lt;</b>", "a = <b>&gt;</b>"},
}

// Code that is a copy of the other.
var samePython = []codePair{
	{"names of variables", "for a in b:\n  if a > c:\n    d(a)", "for x in y:\n  if x > z:\n    w(x)"},
	{"names of functions and parameters", "def a(b, *c, d=1, **e): return b", "def f(g, *h, i=1, **j): return g"},
	{"names of classes", "class A(B):\n  c = 1", "class D(E):\n  f = 1"},
	{"names of types", "a: B[C] = d", "a: E[F] = d"},
	{"keyword arguments", "a(b=1, c=d)", "a(e=1, f=g)"},
	{"decorators", "@a\ndef b(): pass", "@c\ndef d(): pass"},
	{"names of imports", "from a import b, c as d", "from a import e, f as g"},
	{"other name for a module", "import a as b", "import a as c"},
	{"captured name", "match a:\n  case [b, c]: d(b)", "match e:\n  case [f, g]: h(f)"},
	{"comments", "if a:\n  b()\n  c()", "if a:  # one\n  # two\n  b()\n  # three\n  c()  # four"},
	{"comment before the body", "def a():\n  return 1", "def a():\n  # one\n  return 1"},
	{"comment in a call", "a(\n  b,\n  c,\n)", "a(\n  b,  # one\n  # two\n  c,\n)"},
	{"line breaks", "a(b, c)", "a(\n  b,\n  c)"},
	{"indentation", "if a:\n  b()", "if a:\n    b()"},
}

var sameTypeScript = []codePair{
	{"names of variables", "for (const a of b) { if (a > c) { d(a) } }", "for (const x of y) { if (x > z) { w(x) } }"},
	{"names of functions and parameters", "function a(b, ...c) { return b }", "function d(e, ...f) { return e }"},
	{"names of classes and members", "class A extends B { c = 1; #d; e() {} }", "class F extends G { h = 1; #i; j() {} }"},
	{"names of types", "let a: B<C>", "let a: D<E>"},
	{"names of fields", "interface A { b: C; d(): E }", "interface F { g: H; i(): J }"},
	{"members of an enum", "enum A { B = 1 }", "enum C { D = 1 }"},
	{"keys of an object", "a = {b: 1, c: d, e}", "a = {f: 1, g: h, i}"},
	{"keys of a pattern", "const {a, b: c} = d", "const {e, f: g} = h"},
	{"labels", "a: for (;;) { break a }", "b: for (;;) { break b }"},
	{"names of imports", "import a, { b as c } from 'd'", "import e, { f as g } from 'd'"},
	{"comments", "if (a) { b(); c() }", "if (a) { // one\n  /* two */ b() /* three */;\n  /** four */\n  c()\n}"},
	{"comment in an expression", "a = b + c", "a = b /* one */ + // two\n  c"},
	{"comment after a dot", "a.b()", "a.\n  // one\n  b()"},
	{"line breaks", "a(b, c)", "a(\n  b,\n  c)"},
}

var sameTSX = []codePair{
	{"component", "a = <B/>", "a = <C/>"},
	{"names of attributes", "a = <B c={d} e-f=\"1\"/>", "a = <B g={h} i-j=\"1\"/>"},
	{"comments", "a = <b>c<d/></b>", "a = <b>\n  c\n  {/* one */}\n  <d/>\n  {\n    // two\n  }\n</b>"},
	{"indentation of text", "a = <b>c d</b>", "a = <b>\n    c\n    d\n</b>"},
}

func TestHashTree(t *testing.T) {
	for _, tt := range []struct {
		file            string
		different, same []codePair
	}{
		{"a.py", differentPython, samePython},
		{"a.ts", differentTypeScript, sameTypeScript},
		{"a.tsx", differentTSX, sameTSX},
	} {
		for _, pair := range tt.different {
			t.Run(tt.file+" different/"+pair.name, func(t *testing.T) {
				if slices.Equal(hashSource(t, tt.file, pair.a), hashSource(t, tt.file, pair.b)) {
					t.Errorf("%q and %q have the same hash", pair.a, pair.b)
				}
			})
		}
		for _, pair := range tt.same {
			t.Run(tt.file+" same/"+pair.name, func(t *testing.T) {
				if !slices.Equal(hashSource(t, tt.file, pair.a), hashSource(t, tt.file, pair.b)) {
					t.Errorf("%q and %q have different hashes", pair.a, pair.b)
				}
			})
		}
	}
}

// .ts and .tsx have two grammars, with other numbers for the same kinds.
func TestHashTree_SameInTSAndTSX(t *testing.T) {
	for _, pair := range append(slices.Clone(differentTypeScript), sameTypeScript...) {
		if pair.name == "missing bracket" {
			continue // each parser repairs the code in its own way
		}
		if !slices.Equal(hashSource(t, "a.ts", pair.a), hashSource(t, "a.tsx", pair.a)) {
			t.Errorf("%q has another hash in .tsx", pair.a)
		}
	}
}

// The author of the scanned code decides how deep it is nested.
func TestHashTree_DeeplyNested(t *testing.T) {
	const depth = 50_000
	for _, name := range []string{"a.py", "a.ts"} {
		nested := func(value string) string {
			return "a = " + strings.Repeat("(", depth) + value + strings.Repeat(")", depth)
		}
		if slices.Equal(hashSource(t, name, nested("1")), hashSource(t, name, nested("2"))) {
			t.Errorf("%s: a difference below %d brackets is not seen", name, depth)
		}
	}
}

// Three statements with the same shape are a duplicate only if their content is the same.
func TestTreeAnalyzeDuplication_Content(t *testing.T) {
	const python = `
    if user.valid():
        log.info("valid")
    for item in items:
        total += item.price
    send(
        lambda: total.close(), retry=3)
`
	const typescript = `
	if (user.valid()) {
		log.info("valid")
	}
	for (const item of items) {
		total += item.price
	}
	send(() => total.close(), { retry: 3 })
`
	files := []struct{ name, original, before, between, after string }{
		{"a.py", python, "def a():", "\ndef b():", ""},
		{"a.ts", typescript, "function a() {", "}\n\nfunction b() {", "}\n"},
	}
	changes := []struct {
		name, old, new string
		want           bool
	}{
		{"same", "", "", true},
		{"other variables", "item", "entry", true},
		{"other name for the option", "retry", "attempts", true},
		{"other call", "log.info", "log.warn", false},
		{"other text", `"valid"`, `"known"`, false},
		{"other field", "item.price", "item.count", false},
		{"other operator", "+=", "-=", false},
		{"other number", "3", "4", false},
		{"other function literal", "total.close()", "total.flush()", false},
	}
	for _, file := range files {
		for _, tt := range changes {
			t.Run(file.name+"/"+tt.name, func(t *testing.T) {
				other := file.original
				if tt.old != "" {
					other = strings.ReplaceAll(other, tt.old, tt.new)
				}
				parsed := parseTreeSource(t, file.name, file.before+file.original+file.between+other+file.after)
				blocks, duplicated := treeAnalyzeDuplication([]*parser.ParsedTreeSitterFile{parsed}, treeConfig(parsed))
				if got := len(blocks) == 1 && duplicated.Sum > 0; got != tt.want {
					t.Errorf("found = %v, want %v: %v, %d lines", got, tt.want, blocks, duplicated.Sum)
				}
			})
		}
	}
}

// A block gives all windows of 3 to 30 statements that span at least 6 lines. A comment is no
// statement, but its line counts.
func TestTreeCollectAllDupSequences_Windows(t *testing.T) {
	const statements = 40
	lines := strings.Repeat("b()\n", statements)
	inner := strings.Repeat("  c()\n  # d\n", 3)
	for _, source := range []struct{ name, code string }{
		{"a.py", lines + "if d:\n" + inner},
		{"a.ts", lines + "if (d) {\n" + strings.ReplaceAll(inner, "#", "//") + "}\n"},
	} {
		t.Run(source.name, func(t *testing.T) {
			file := parseTreeSource(t, source.name, source.code)
			sequences, totalLines := treeCollectAllDupSequences([]*parser.ParsedTreeSitterFile{file}, treeConfig(file))
			if want := strings.Count(source.code, "\n") + 1; totalLines != want {
				t.Errorf("total lines = %d, want %d", totalLines, want)
			}

			ifEnd := strings.Count(source.code, "\n")
			type span struct{ start, end int }
			var want []span
			for start := 1; start <= statements+1; start++ {
				for size := dupMinStatements; size <= dupMaxWindowSize && start+size-1 <= statements+1; size++ {
					end := start + size - 1
					if end == statements+1 {
						end = ifEnd
					}
					if end-start+1 >= dupMinLines {
						want = append(want, span{start, end})
					}
				}
			}
			// Three calls with two comments between them are 5 lines, which is too short.
			var got []span
			for _, seq := range sequences {
				got = append(got, span{seq.startLine, seq.endLine})
			}
			if !slices.Equal(got, want) {
				t.Errorf("got %d windows, want %d. The last ones are %v, want %v",
					len(got), len(want), got[max(0, len(got)-3):], want[len(want)-3:])
			}
		})
	}
}

// The evidence depends on the order: blocks come in the order in which they begin.
func TestHashTree_OrderOfBlocks(t *testing.T) {
	file := parseTreeSource(t, "a.py", "if a:\n  if b:\n    c()\n  d()\ne()\nif f:\n  g()\n")
	var starts [][]int
	for _, stmts := range hashTree(file.Tree.RootNode(), "a.py", file.Content, pyDupConfig) {
		var lines []int
		for _, stmt := range stmts {
			lines = append(lines, stmt.startLine)
		}
		starts = append(starts, lines)
	}
	want := [][]int{{1, 5, 6}, {2, 4}, {3}, {7}}
	if !slices.EqualFunc(starts, want, slices.Equal) {
		t.Errorf("statements start in lines %v, want %v", starts, want)
	}
}
