package c1

import (
	"regexp"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// treeKind is what the hash has to know about the nodes of one kind.
type treeKind struct {
	name         string
	named        bool   // false for a token such as "(" or "return", whose kind is its text
	block        bool   // its children are statements
	noStatement  bool   // as a child of a block it is no statement
	isName       bool   // a leaf with a name, which counts only in some places
	isDot        bool   // a name behind it counts
	isTag        bool   // has the tag of a JSX element as a child
	hasText      bool   // has text of a literal between its children
	pathField    string // the field that holds the path of an imported module, if any
	comment      bool
	maybeComment bool // the braces that a comment needs in JSX
}

// describeTreeKind knows the kinds of both languages. What means the same in both has to be
// treated the same here, and as in Go (see appendNodeProperties).
func describeTreeKind(name string, named bool, cfg langDupConfig) *treeKind {
	kind := &treeKind{
		name:        name,
		named:       named,
		block:       treeKindInList(name, cfg.blockKinds),
		noStatement: treeKindInList(name, cfg.skipKinds),
	}
	switch name {
	case "identifier", "type_identifier", "property_identifier", "private_property_identifier",
		"shorthand_property_identifier", "shorthand_property_identifier_pattern", "statement_identifier":
		kind.isName = true
	case ".", "optional_chain":
		kind.isDot = true
	case "jsx_opening_element", "jsx_closing_element", "jsx_self_closing_element":
		kind.isTag = true
	case "string_content", "format_specifier":
		kind.hasText = true
	case "import_statement": // only Python has this field here
		kind.pathField = "name"
	case "import_from_statement":
		kind.pathField = "module_name"
	case "comment":
		kind.comment = true
	case "jsx_expression":
		kind.maybeComment = true
	}
	return kind
}

// openTreeNode is a node whose children are still being visited.
type openTreeNode struct {
	kind         *treeKind
	hasChildren  bool // comments are not counted
	afterDot     bool // the last child was a dot
	isPath       bool // belongs to the path of an imported module
	block        int  // for a block, its index in treeWalk.blocks
	startLine    int  // for a statement of a block, otherwise 0
	endLine      int
	textFrom, to uint // for a kind with text, the part behind its last child
}

// treeWalk hashes the syntax tree of one file.
type treeWalk struct {
	cfg     langDupConfig
	file    string
	content []byte
	kinds   map[uint16]*treeKind // by the number that the grammar gives them
	hasher  *nodeHasher
	open    []openTreeNode
	blocks  [][]dupStmt
}

// hashTree returns the blocks of a Python or TypeScript file, in the order in which they
// begin, each with its statements. Two statements have the same hash if their syntax trees
// are equal all the way down. The rule is the one of hashFileStatements for Go:
//
//   - Names of identifiers do not count: variables, functions, classes, types, labels,
//     keyword arguments, attributes in JSX, and keys of objects without quotes, which are
//     what a field name is in a composite literal of Go.
//   - Names after a dot count. So do the paths of imported modules, which are strings in Go
//     and TypeScript, and tags of JSX that are no component, such as <div>.
//   - Operators, keywords and literals count, with strings as they are written. A docstring
//     is a string.
//   - Comments do not count.
//
// Trees can be nested as deep as the author of the scanned code wants, so this is a loop.
func hashTree(root *tree_sitter.Node, file string, content []byte, cfg langDupConfig) [][]dupStmt {
	w := &treeWalk{cfg: cfg, file: file, content: content, kinds: make(map[uint16]*treeKind), hasher: newNodeHasher()}
	cursor := root.Walk()
	defer cursor.Close()
	for {
		if w.enter(cursor) {
			if cursor.GotoFirstChild() {
				continue
			}
			w.addLeaf(cursor.Node())
			w.leave()
		}
		for !cursor.GotoNextSibling() {
			if !cursor.GotoParent() {
				return w.blocks
			}
			w.leave()
		}
	}
}

// What follows the kind in the bytes of a node. A node that has only comments has neither.
const (
	treeLeaf  = 0
	treeInner = 1
)

// enter opens the node at the cursor. It returns false for a comment, which is left out with
// all its children.
func (w *treeWalk) enter(cursor *tree_sitter.TreeCursor) bool {
	node := cursor.Node()
	kind := w.kindOf(node)
	if kind.comment || kind.maybeComment && hasOnlyComments(node) {
		return false
	}

	next := openTreeNode{kind: kind}
	if len(w.open) > 0 {
		parent := &w.open[len(w.open)-1]
		w.addBeforeChild(parent, node)
		if parent.kind.block && !kind.noStatement {
			next.startLine = int(node.StartPosition().Row) + 1
			next.endLine = int(node.EndPosition().Row) + 1
		}
		if parent.isPath || parent.kind.pathField != "" {
			field := cursor.FieldName()
			next.isPath = parent.isPath && field != "alias" || field != "" && field == parent.kind.pathField
		}
	}
	if kind.block {
		next.block = len(w.blocks)
		w.blocks = append(w.blocks, nil)
	}
	if kind.hasText {
		next.textFrom, next.to = node.ByteRange()
	}
	w.open = append(w.open, next)
	w.hasher.open()
	w.hasher.buf = appendFlags(appendString(w.hasher.buf, kind.name), kind.named)
	return true
}

func (w *treeWalk) kindOf(node *tree_sitter.Node) *treeKind {
	id := node.KindId()
	kind, known := w.kinds[id]
	if !known {
		kind = describeTreeKind(node.Kind(), node.IsNamed(), w.cfg)
		w.kinds[id] = kind
	}
	return kind
}

// addBeforeChild appends what stands between the last child of a node and the next one.
func (w *treeWalk) addBeforeChild(parent *openTreeNode, child *tree_sitter.Node) {
	if !parent.hasChildren {
		parent.hasChildren = true
		w.hasher.buf = append(w.hasher.buf, treeInner)
	}
	if parent.kind.hasText {
		start, end := child.ByteRange()
		w.hasher.buf = appendString(w.hasher.buf, w.content[parent.textFrom:start])
		parent.textFrom = end
	}
}

// addLeaf appends the text of a node without children, if it counts.
func (w *treeWalk) addLeaf(node *tree_sitter.Node) {
	kind := w.open[len(w.open)-1].kind
	// The parser adds a token that is missing in the source, for example a bracket.
	w.hasher.buf = appendFlags(append(w.hasher.buf, treeLeaf), node.IsMissing())
	if !kind.named {
		return
	}
	text := w.content[node.StartByte():node.EndByte()]
	if kind.isName && !w.nameCounts(text) {
		return
	}
	if kind.name == "jsx_text" {
		w.hasher.buf = appendString(w.hasher.buf, trimJSXText(string(text)))
		return
	}
	w.hasher.buf = appendString(w.hasher.buf, text)
}

// nameCounts decides about the name in the innermost open node.
func (w *treeWalk) nameCounts(name []byte) bool {
	last := len(w.open) - 1
	if last == 0 || len(name) == 0 {
		return false
	}
	parent := w.open[last-1]
	// A tag in JSX that begins with a lowercase letter is no component.
	isTag := parent.kind.isTag && name[0] >= 'a' && name[0] <= 'z'
	return w.open[last].isPath || parent.afterDot || isTag
}

// leave closes the innermost open node. If it is a statement, its block gets it.
func (w *treeWalk) leave() {
	last := len(w.open) - 1
	node := w.open[last]
	w.open = w.open[:last]
	if node.kind.hasText && node.hasChildren {
		w.hasher.buf = appendString(w.hasher.buf, w.content[node.textFrom:node.to])
	}
	hash := w.hasher.close()
	if last == 0 {
		return
	}
	parent := &w.open[last-1]
	parent.afterDot = node.kind.isDot
	if node.startLine > 0 {
		w.blocks[parent.block] = append(w.blocks[parent.block], dupStmt{hash, w.file, node.startLine, node.endLine})
	}
}

// hasOnlyComments tells if there is nothing but comments between the braces of a node.
func hasOnlyComments(node *tree_sitter.Node) bool {
	count := node.NamedChildCount()
	if count == 0 {
		return false
	}
	cursor := node.Walk()
	defer cursor.Close()
	for _, child := range node.NamedChildren(cursor) {
		if child.Kind() != "comment" {
			return false
		}
	}
	return true
}

var lineBreakInJSX = regexp.MustCompile(`\s*\n\s*`)

// trimJSXText removes the line breaks and the indentation that JSX ignores.
func trimJSXText(text string) string {
	return strings.ReplaceAll(strings.Trim(lineBreakInJSX.ReplaceAllString(text, "\n"), "\n"), "\n", " ")
}
