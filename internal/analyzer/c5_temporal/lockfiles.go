package c5

import (
	"path"
	"strings"
)

// lockFileNames are the files in which a package manager records resolved versions and
// checksums. A tool writes them, so they say nothing about how a team works on its code.
// Files that people edit, such as go.mod, package.json or requirements.txt, are not here.
var lockFileNames = map[string]bool{
	// Go
	"go.sum":      true,
	"go.work.sum": true,
	// JavaScript and TypeScript
	"package-lock.json":   true,
	"npm-shrinkwrap.json": true,
	"yarn.lock":           true,
	"pnpm-lock.yaml":      true,
	"bun.lock":            true,
	"bun.lockb":           true,
	"deno.lock":           true,
	// Python
	"poetry.lock":  true,
	"uv.lock":      true,
	"Pipfile.lock": true,
	"pdm.lock":     true,
	// Rust, PHP and Ruby
	"Cargo.lock":    true,
	"composer.lock": true,
	"Gemfile.lock":  true,
}

// isLockFile tells whether a path from git log is a lock file, in any folder. Git puts a
// path with special characters in quotes, so the file name can end with one.
func isLockFile(filePath string) bool {
	return lockFileNames[path.Base(strings.TrimSuffix(filePath, `"`))]
}
