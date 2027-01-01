package mmi

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	ignore "github.com/sabhiram/go-gitignore"
)

// Limits for the patterns of a model. An .arsrc.yml is not trusted, and without them it
// could stall a scan: go-gitignore needs time in proportion to the length of the pattern
// and of the path, for each pair of them.
const (
	maxPatternLength = 100_000       // characters of all patterns together, about 2,500 patterns
	maxMatchingWork  = 2_000_000_000 // pattern length * path length, added up; 10 seconds at worst
)

// pathPattern is a pattern of .arsrc.yml such as "/internal/analyzer/c1_*/**". It is
// relative to the scanned root and follows the rules of .gitignore.
type pathPattern struct {
	prefix string // the start of every path that matches
	length int
	line   *ignore.GitIgnore
}

// compilePatterns returns nil for an empty list.
func compilePatterns(patterns []string) ([]pathPattern, error) {
	var compiled []pathPattern
	for _, pattern := range patterns {
		line, prefix, err := ignoreLine(pattern)
		if err != nil {
			return nil, fmt.Errorf("the pattern %q %w", pattern, err)
		}
		compiled = append(compiled, pathPattern{prefix, len(line), ignore.CompileIgnoreLines(line)})
	}
	return compiled, nil
}

// ignoreLine turns a pattern into a line for go-gitignore and returns the part before the
// first wildcard. The library hands most special characters on to a regular expression and
// drops a line that does not compile, so "/app/(auth)/**" would match nothing without a
// word. Here every character other than * and ? stands for itself.
func ignoreLine(pattern string) (line, prefix string, err error) {
	if !strings.HasPrefix(pattern, "/") {
		return "", "", errors.New(`must start with "/"`)
	}
	if slices.Contains(strings.Split(pattern, "/"), "..") {
		return "", "", errors.New(`must not contain ".."`)
	}
	var out, start strings.Builder
	escaped, wildcard := false, false
	for _, char := range strings.TrimRight(pattern, " ") { // as in .gitignore
		switch {
		case !escaped && char == '\\':
			escaped = true
			continue
		case !escaped && char == '[':
			return "", "", errors.New(`has a "[": ranges such as [a-z] are not supported, write "\[" for the character`)
		case !escaped && char == '*':
			wildcard = true
			out.WriteRune(char)
		case !escaped && char == '?':
			wildcard = true
			out.WriteString("[^/]")
		default:
			out.WriteString(literal(char))
			if !wildcard {
				start.WriteRune(char)
			}
		}
		escaped = false
	}
	if escaped {
		return "", "", errors.New(`must not end with "\"`)
	}
	line, prefix = out.String(), strings.TrimPrefix(start.String(), "/")
	// "/a/**" means everything inside a. Given that line, the library also matches a file
	// called a, and it matches nothing for "/**". It reads "/a/" and "/" the right way.
	if folder, ok := strings.CutSuffix(line, "/**"); ok {
		line = folder + "/"
	}
	return line, prefix, nil
}

// literal returns a character that stands for itself. The library takes care of . and ?.
func literal(char rune) string {
	if strings.ContainsRune(`\*+()|[]{}^$`, char) {
		return `\` + string(char)
	}
	return string(char)
}

// matcher tests paths against patterns and adds up the work.
type matcher struct{ work int }

// covers reports whether one of the patterns matches a path relative to the scanned root.
func (m *matcher) covers(patterns []pathPattern, file string) bool {
	for _, pattern := range patterns {
		if !strings.HasPrefix(file, pattern.prefix) {
			continue
		}
		m.work += pattern.length * len(file)
		if pattern.line.MatchesPath(file) {
			return true
		}
	}
	return false
}

// check fails when the limit is passed. It counts work and not time, so the same files
// give the same result in every run.
func (m *matcher) check() error {
	if m.work > maxMatchingWork {
		return errors.New("the patterns take too long for this number of files; use fewer that start with a wildcard")
	}
	return nil
}
