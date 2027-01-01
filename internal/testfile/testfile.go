// Package testfile holds the rules that tell test files from source files:
// one rule per language, used by file discovery and by every analyzer.
//
// The rules look at names only, and a name is listed only if a test tool
// collects it by default or documents it. Names that such a tool would collect
// but that ordinary code uses as well are left out on purpose, because a wrong
// match removes source code from all other categories. Examples are testing.py
// and testutils.py (unittest collects test*.py), spec.ts (jest), ab-test.ts and
// test-utils.ts (the Node.js runner), and helpers in a directory called test.
//
// Go needs no rule here. The go command decides, by the suffix _test.go.
package testfile

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// scriptExt matches the extensions that jest and vitest accept.
var scriptExt = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

// IsPython reports whether a Python file is a test file. relPath is relative to
// the root of the scanned project.
//
//   - test_*.py and *_test.py: the defaults of pytest
//   - conftest.py: the fixtures file of pytest
//   - test.py, tests.py and tests_*.py: part of test*.py, the default of
//     unittest discovery. Django creates a tests.py for each new app.
func IsPython(relPath string) bool {
	dirs, name := split(relPath)
	stem := strings.TrimSuffix(name, ".py")
	switch stem {
	case "conftest", "tests":
		return true
	case "test":
		return !isCommand(dirs)
	}
	return strings.HasPrefix(stem, "test_") ||
		strings.HasPrefix(stem, "tests_") ||
		strings.HasSuffix(stem, "_test")
}

// IsTypeScript reports whether a TypeScript (or JavaScript) file is a test file.
// relPath is relative to the root of the scanned project.
//
//   - *.test.ts and *.spec.ts: the defaults of jest and vitest
//   - files below __tests__ and files called test.ts: also defaults of jest
//   - *_test.ts: a default of the Node.js test runner and of Bun
//   - *.e2e-spec.ts: the end-to-end tests of NestJS
//   - *.cy.ts: the default of Cypress
//   - type-definition tests, see IsTypeDefinition
func IsTypeScript(relPath string) bool {
	if IsTypeDefinition(relPath) {
		return true
	}
	dirs, name := split(relPath)
	if slices.Contains(dirs, "__tests__") {
		return true
	}
	stem := scriptExt.ReplaceAllString(name, "")
	if stem == "test" {
		return !isCommand(dirs)
	}
	return hasAnySuffix(stem, ".test", ".spec", "_test", ".e2e-spec", ".cy")
}

// IsTypeDefinition reports whether a TypeScript file tests type definitions.
// The compiler checks such a file, but nothing ever runs it.
//
//   - *.test-d.ts: the default of tsd
//   - files below test-d: the test directory of tsd
//   - *.test-d.ts and *.spec-d.ts: the defaults of vitest for type checks
//   - *.tst.ts, and *.test.ts in __typetests__ or typetests: the defaults of
//     TSTyche
func IsTypeDefinition(relPath string) bool {
	dirs, name := split(relPath)
	if slices.Contains(dirs, "test-d") {
		return true
	}
	stem := scriptExt.ReplaceAllString(name, "")
	if len(dirs) > 0 && strings.HasSuffix(stem, ".test") {
		parent := dirs[len(dirs)-1]
		return parent == "__typetests__" || parent == "typetests"
	}
	return hasAnySuffix(stem, ".test-d", ".spec-d", ".tst")
}

// split returns the directories and the file name of a path, in lower case.
func split(relPath string) (dirs []string, name string) {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(relPath)), "/")
	last := len(parts) - 1
	return parts[:last], parts[last]
}

// isCommand reports whether a file called "test" lies below a directory of
// command line commands. There it is the source of a "test" command, as in
// management/commands/test.py (Django) or src/commands/run/test.ts (oclif, which
// nests the directories of its topics).
func isCommand(dirs []string) bool {
	return slices.Contains(dirs, "commands")
}

func hasAnySuffix(s string, suffixes ...string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool {
		return strings.HasSuffix(s, suffix)
	})
}
