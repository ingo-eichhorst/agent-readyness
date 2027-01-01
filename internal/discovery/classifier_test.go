package discovery

import (
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

func TestClassifyGoFile(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     types.FileClass
	}{
		{"regular source main.go", "main.go", types.ClassSource},
		{"regular source handler.go", "handler.go", types.ClassSource},
		{"test file main_test.go", "main_test.go", types.ClassTest},
		{"test file handler_test.go", "handler_test.go", types.ClassTest},
		{"underscore prefix ignored", "_ignored.go", types.ClassExcluded},
		{"dot prefix hidden", ".hidden.go", types.ClassExcluded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyGoFile(tt.filename)
			if got != tt.want {
				t.Errorf("classifyGoFile(%q) = %v, want %v", tt.filename, got, tt.want)
			}
		})
	}
}

func TestClassifyPythonFile(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     types.FileClass
	}{
		{"regular source app.py", "app.py", types.ClassSource},
		{"regular source utils.py", "utils.py", types.ClassSource},
		{"test prefix test_app.py", "test_app.py", types.ClassTest},
		{"test suffix app_test.py", "app_test.py", types.ClassTest},
		{"test prefix test_utils.py", "test_utils.py", types.ClassTest},
		{"conftest is test", "conftest.py", types.ClassTest},
		{"unittest name is test", "tests/tests_app.py", types.ClassTest},
		{"testing module is source", "src/testing.py", types.ClassSource},
		{"private module is source", "_client.py", types.ClassSource},
		{"package init is source", "__init__.py", types.ClassSource},
		{"package main is source", "__main__.py", types.ClassSource},
		{"dot prefix", ".hidden.py", types.ClassExcluded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyPythonFile(tt.filename)
			if got != tt.want {
				t.Errorf("classifyPythonFile(%q) = %v, want %v", tt.filename, got, tt.want)
			}
		})
	}
}

func TestClassifyTypeScriptFile(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     types.FileClass
	}{
		{"regular source index.ts", "index.ts", types.ClassSource},
		{"regular source app.tsx", "app.tsx", types.ClassSource},
		{"test file index.test.ts", "index.test.ts", types.ClassTest},
		{"spec file index.spec.ts", "index.spec.ts", types.ClassTest},
		{"test tsx file App.test.tsx", "App.test.tsx", types.ClassTest},
		{"spec tsx file App.spec.tsx", "App.spec.tsx", types.ClassTest},
		{"underscore prefix is source", "_internal.ts", types.ClassSource},
		{"Next.js app shell is source", "_app.tsx", types.ClassSource},
		{"underscore prefix test is test", "_internal.test.ts", types.ClassTest},
		{"jest directory is test", "src/__tests__/app.ts", types.ClassTest},
		{"type-definition test is test", "src/index.test-d.ts", types.ClassTest},
		{"declaration file is source", "src/index.d.ts", types.ClassSource},
		{"dot prefix", ".config.ts", types.ClassExcluded},
		{"dot prefix in a directory", "src/.config.ts", types.ClassExcluded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyTypeScriptFile(tt.filename)
			if got != tt.want {
				t.Errorf("classifyTypeScriptFile(%q) = %v, want %v", tt.filename, got, tt.want)
			}
		})
	}
}
