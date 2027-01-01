package c6

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// tsdTest has no test functions, as tsd does not need any.
const tsdTest = `import { expectType } from 'tsd'
import { add } from '.'

expectType<number>(add(1, 2))
`

// tstycheTest groups its checks as a test that runs would, and imports a module
// that would make such a test depend on the outside.
const tstycheTest = `import { expect, it } from "tstyche"
import * as fs from "fs"
import { add } from "."

it("adds", () => {
  expect(add(1, 2)).type.toBe<number>()
})
`

const runtimeTest = `import { expect, it } from "vitest"
import { add } from "."

it("adds", () => {
  expect(add(1, 2)).toBe(3)
  expect(add(2, 2)).toBe(4)
})
`

func analyzeTSFiles(t *testing.T, files map[string]string) *types.C6Metrics {
	t.Helper()
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("failed to create Tree-sitter parser: %v", err)
	}
	defer tsParser.Close()

	dir := t.TempDir()
	target := &types.AnalysisTarget{Language: types.LangTypeScript, RootDir: dir}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		target.Files = append(target.Files, types.SourceFile{
			Path: path, RelPath: name, Language: types.LangTypeScript, Class: types.ClassSource,
		})
	}

	result, err := NewC6Analyzer(tsParser).Analyze([]*types.AnalysisTarget{target})
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	return result.Metrics["c6"].(*types.C6Metrics)
}

func TestTypeDefinitionTests_CountInBothRatios(t *testing.T) {
	m := analyzeTSFiles(t, map[string]string{
		"index.ts":        "export const add = (a: number, b: number) => a + b\n", // 2 lines
		"index.test-d.ts": tsdTest,                                                // 5 lines
	})

	if m.TestFileCount != 1 || m.SourceFileCount != 1 {
		t.Errorf("test files = %d, source files = %d, want 1 and 1", m.TestFileCount, m.SourceFileCount)
	}
	if m.TestToCodeRatio != 2.5 {
		t.Errorf("TestToCodeRatio = %v, want 2.5", m.TestToCodeRatio)
	}
	if !m.OnlyTypeDefinitionTests() {
		t.Error("OnlyTypeDefinitionTests() = false, want true")
	}
}

func TestTypeDefinitionTests_LeaveIsolationAndDensityAlone(t *testing.T) {
	m := analyzeTSFiles(t, map[string]string{
		"index.ts":        "export const add = (a: number, b: number) => a + b\n",
		"index.test.ts":   runtimeTest,
		"index.test-d.ts": tsdTest,
		"index.tst.ts":    tstycheTest,
	})

	if m.TestFileCount != 3 || m.TypeDefinitionTestFileCount != 2 {
		t.Errorf("test files = %d, of them type definitions = %d, want 3 and 2",
			m.TestFileCount, m.TypeDefinitionTestFileCount)
	}
	if len(m.TestFunctions) != 1 {
		t.Errorf("got %d test functions, want only the one that runs", len(m.TestFunctions))
	}
	if m.AssertionDensity.Avg != 2 {
		t.Errorf("AssertionDensity.Avg = %v, want 2", m.AssertionDensity.Avg)
	}
	if m.TestIsolation != 100 {
		t.Errorf("TestIsolation = %v, want 100", m.TestIsolation)
	}
	if m.OnlyTypeDefinitionTests() {
		t.Error("OnlyTypeDefinitionTests() = true, want false")
	}
}
