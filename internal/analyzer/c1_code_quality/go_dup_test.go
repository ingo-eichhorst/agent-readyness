package c1

import (
	"go/ast"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
)

// Three statements with the same keyword are a duplicate only if their content is the same.
func TestAnalyzeDuplication_NestedStatements(t *testing.T) {
	const original = `
	if user.Valid() {
		log.Print("valid")
	}
	for _, item := range items {
		total += item.Price
	}
	switch kind {
	case 1:
		send(func() error { return total.Close() })
	}
`
	tests := []struct {
		name, other string
		want        bool
	}{
		{"same", original, true},
		{"other variables", strings.NewReplacer("user", "u", "item", "x", "total", "sum", "kind", "k", "send", "post").Replace(original), true},
		{"other if body", strings.Replace(original, `log.Print("valid")`, `log.Fatal("valid")`, 1), false},
		{"other loop body", strings.Replace(original, "item.Price", "item.Count", 1), false},
		{"other case", strings.Replace(original, "case 1", "case 2", 1), false},
		{"other function literal", strings.Replace(original, "total.Close()", "total.Flush()", 1), false},
		{"more statements", strings.Replace(original, "total += item.Price", "total += item.Price; count++", 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg := parseGoSource(t, "package p\n\nfunc a() {"+original+"}\n\nfunc b() {"+tt.other+"}\n")
			blocks, duplicated := analyzeDuplication([]*parser.ParsedPackage{pkg})
			if got := len(blocks) == 1 && duplicated.Sum > 0; got != tt.want {
				t.Errorf("found = %v, want %v: %v, %d lines", got, tt.want, blocks, duplicated.Sum)
			}
		})
	}
}

// A block gives all windows of 3 to 30 statements that span at least 6 lines.
func TestCollectStatementSequences_Windows(t *testing.T) {
	const statements = 40
	pkg := parseGoSource(t, "package p\nfunc a() {\n"+strings.Repeat("b()\n", statements)+"}\n")

	sequences, totalLines := collectStatementSequences([]*parser.ParsedPackage{pkg})

	if totalLines != statements+3 {
		t.Errorf("total lines = %d, want %d", totalLines, statements+3)
	}
	hashes := make(map[int]uint64) // by the number of statements, which is the number of lines here
	want := 0
	for size := dupMinLines; size <= dupMaxWindowSize; size++ {
		want += statements - size + 1
	}
	if len(sequences) != want {
		t.Errorf("got %d windows, want %d", len(sequences), want)
	}
	for _, seq := range sequences {
		size := seq.lineCount()
		if size < dupMinLines || size > dupMaxWindowSize || seq.startLine < 3 || seq.endLine > statements+2 {
			t.Errorf("unexpected window %+v", seq)
		}
		if known, seen := hashes[size]; seen && known != seq.hash {
			t.Errorf("equal windows of %d statements have different hashes", size)
		}
		hashes[size] = seq.hash
	}
	different := make(map[uint64]bool)
	for _, hash := range hashes {
		different[hash] = true
	}
	if len(different) != dupMaxWindowSize-dupMinLines+1 {
		t.Errorf("%d hashes for %d sizes of windows", len(different), len(hashes))
	}
}

// Statements directly below a case are content of the switch and no block of their own.
func TestCollectStatementSequences_NoWindowsInCases(t *testing.T) {
	body := strings.Repeat("b()\n", dupMinLines)
	pkg := parseGoSource(t, "package p\nfunc a() {\nswitch {\ncase c:\n"+body+"case d:\n"+body+"}\n}\n")

	if sequences, _ := collectStatementSequences([]*parser.ParsedPackage{pkg}); len(sequences) != 0 {
		t.Errorf("got windows %+v, want none", sequences)
	}
}

// Every statement of a block needs a hash, otherwise it would match any other without one.
func TestHashFileStatements_Complete(t *testing.T) {
	for _, pkg := range loadTestPackages(t, "complexity") {
		for _, file := range pkg.Syntax {
			hashes := hashFileStatements(file)
			ast.Inspect(file, func(n ast.Node) bool {
				if stmt, ok := n.(ast.Stmt); ok && hashes[stmt] == 0 {
					t.Errorf("no hash for the statement at %s", pkg.Fset.Position(stmt.Pos()))
				}
				return true
			})
		}
	}
}
