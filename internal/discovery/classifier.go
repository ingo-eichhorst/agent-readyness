package discovery

import (
	"strings"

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

// classifyPythonFile classifies a Python file by its filename.
// A leading underscore marks a private module (_client.py) or a package file
// (__init__.py). Both are code; only the Go toolchain ignores such files.
// Test files match test_*.py or *_test.py patterns.
func classifyPythonFile(name string) types.FileClass {
	base := strings.TrimSuffix(name, ".py")
	if strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test") {
		return types.ClassTest
	}
	if strings.HasPrefix(name, ".") {
		return types.ClassExcluded
	}
	return types.ClassSource
}

// classifyTypeScriptFile classifies a TypeScript file by its filename.
// Test files match *.test.ts, *.spec.ts, *.test.tsx, *.spec.tsx patterns.
// A leading underscore has no meaning to TypeScript, so _app.tsx is source.
func classifyTypeScriptFile(name string) types.FileClass {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".test.ts") || strings.HasSuffix(lower, ".spec.ts") ||
		strings.HasSuffix(lower, ".test.tsx") || strings.HasSuffix(lower, ".spec.tsx") {
		return types.ClassTest
	}
	if strings.HasPrefix(name, ".") {
		return types.ClassExcluded
	}
	return types.ClassSource
}
