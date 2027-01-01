package testfile

import "testing"

func TestIsPython(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		// pytest
		{"test_app.py", true},
		{"tests/test_app.py", true},
		{"app_test.py", true},
		{"conftest.py", true},
		{"tests/conftest.py", true},
		// unittest discovery, Django
		{"test.py", true},
		{"polls/tests.py", true},
		{"tests/tests_asyncio.py", true},
		{"Test_App.PY", true},

		// Ordinary source that unittest's test*.py would match
		{"src/click/testing.py", false},
		{"starlette/testclient.py", false},
		{"app/testutils.py", false},
		{"tester.py", false},
		{"testament.py", false},
		// Ordinary source with "test" elsewhere in the name
		{"latest.py", false},
		{"contest.py", false},
		{"load_tests.py", false},
		{"fastest_path.py", false},
		// The "test" command of a command line tool
		{"django/core/management/commands/test.py", false},
		// Helpers that no test tool collects
		{"tests/__init__.py", false},
		{"tests/utils.py", false},
		{"app.py", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsPython(tt.path); got != tt.want {
				t.Errorf("IsPython(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsTypeScript(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		// jest and vitest
		{"src/app.test.ts", true},
		{"src/App.spec.tsx", true},
		{"src/app.test.js", true},
		{"src/app.test.mts", true},
		{"src/__tests__/app.ts", true},
		{"src/addDays/test.ts", true},
		{"src/App.TEST.ts", true},
		// Node.js and Bun
		{"src/test/push_test.ts", true},
		// NestJS and Cypress
		{"test/app.e2e-spec.ts", true},
		{"cypress/e2e/login.cy.ts", true},
		// Type-definition tests
		{"index.test-d.ts", true},
		{"types/order.tst.ts", true},

		// Names that some tool collects and ordinary source uses too
		{"src/openapi/spec.ts", false},
		{"src/openapi_spec.ts", false},
		{"src/ab-test.ts", false},
		{"src/test-utils.ts", false},
		{"test/helpers.ts", false},
		{"packages/test/src/index.ts", false},
		// The "test" command of a command line tool
		{"src/commands/test.ts", false},
		{"src/commands/apex/run/test.ts", false},
		// Ordinary source with "test" in the name
		{"src/testing.ts", false},
		{"src/latest.ts", false},
		{"src/contest.ts", false},
		{"src/app.tests.ts", false},
		{"vitest.config.ts", false},
		{"index.d.ts", false},
		{"src/index.ts", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsTypeScript(tt.path); got != tt.want {
				t.Errorf("IsTypeScript(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsTypeDefinition(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		// tsd
		{"index.test-d.ts", true},
		{"index.test-d.tsx", true},
		{"test-d/index.ts", true},
		// vitest type checks
		{"src/app.spec-d.ts", true},
		// TSTyche
		{"dtslint/Array.tst.ts", true},
		{"src/__typetests__/app.test.ts", true},
		{"typetests/app.test.ts", true},

		// These tests run
		{"src/app.test.ts", false},
		{"src/addDays/test.ts", false},
		{"src/__tests__/app.ts", false},
		// Ordinary source
		{"src/__typetests__/helpers.ts", false},
		{"index.d.ts", false},
		{"src/test-d.ts", false},
		{"src/latest-d.ts", false},
		{"src/tst.ts", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsTypeDefinition(tt.path); got != tt.want {
				t.Errorf("IsTypeDefinition(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}
