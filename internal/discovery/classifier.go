package discovery

import (
	"path/filepath"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/internal/testfile"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// classifyGoFile classifies a Go file by its filename.
// It checks for test files, underscore-prefixed files, and dot-prefixed files.
func classifyGoFile(name string) types.FileClass {
	if strings.HasSuffix(name, "_test.go") {
		return types.ClassTest
	}
	if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
		return types.ClassExcluded
	}
	return types.ClassSource
}

// classifyPythonFile classifies a Python file by its path relative to the root.
// A leading underscore marks a private module (_client.py) or a package file
// (__init__.py). Both are code; only the Go toolchain ignores such files.
func classifyPythonFile(relPath string) types.FileClass {
	if testfile.IsPython(relPath) {
		return types.ClassTest
	}
	if strings.HasPrefix(filepath.Base(relPath), ".") {
		return types.ClassExcluded
	}
	return types.ClassSource
}

// classifyTypeScriptFile classifies a TypeScript file by its path relative to
// the root. A leading underscore has no meaning to TypeScript, so _app.tsx is
// source.
func classifyTypeScriptFile(relPath string) types.FileClass {
	if testfile.IsTypeScript(relPath) {
		return types.ClassTest
	}
	if strings.HasPrefix(filepath.Base(relPath), ".") {
		return types.ClassExcluded
	}
	return types.ClassSource
}
