package mmi

import (
	"cmp"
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
	maxMatchingWork  = 1_000_000_000 // pattern length * path length, added up; 10 seconds at worst
)

// pathPattern is a pattern of .arsrc.yml such as "/internal/analyzer/c1_*/**". It is
// relative to the scanned root. * and ? stay inside one name, and ** stands for any
// number of folders, as in .gitignore.
type pathPattern struct {
	prefix string // the start of every path that matches
	needle string // the longest text that every path that matches contains
	length int
	line   *ignore.GitIgnore
}

// compilePatterns returns nil for an empty list.
func compilePatterns(patterns []string) ([]pathPattern, error) {
	var compiled []pathPattern
	for _, pattern := range patterns {
		next, err := compilePattern(pattern)
		if err != nil {
			return nil, fmt.Errorf("the pattern %q %w", pattern, err)
		}
		compiled = append(compiled, next)
	}
	return compiled, nil
}

// compilePattern turns a pattern into a line for go-gitignore. The library reads several
// patterns in another way than git, or drops them without a word. So only patterns that it
// reads the right way are handed on, and the others are an error.
func compilePattern(pattern string) (pathPattern, error) {
	rooted, ok := strings.CutPrefix(strings.TrimRight(pattern, " "), "/")
	if !ok {
		return pathPattern{}, errors.New(`must start with "/"`)
	}
	names := slices.CompactFunc(strings.Split(rooted, "/"), func(a, b string) bool {
		return a == "**" && b == "**" // the same as one of them
	})
	last := len(names) - 1
	var lines []string
	var texts []string // the text between the wildcards; the first one starts the path
	text := ""
	for i, name := range names {
		switch {
		case name == "..":
			return pathPattern{}, errors.New(`must not contain ".."`)
		case name == "" && (i < last || i == 0):
			return pathPattern{}, errors.New(`has an empty name; "/**" stands for all files`)
		case name == "**":
			texts, text = append(texts, text), ""
			if i == last-1 && names[last] == "" {
				name = "*" // "/a/**/" means all folders in a
			}
			lines = append(lines, name)
		default:
			line, parts, err := compileName(name)
			if err != nil {
				return pathPattern{}, err
			}
			lines = append(lines, line)
			text += parts[0]
			for _, part := range parts[1:] {
				texts, text = append(texts, text), part
			}
			if i < last {
				text += "/"
			}
		}
	}
	texts = append(texts, text)

	line := "/" + strings.Join(lines, "/")
	// "/a/**" means everything inside a. Given that line, the library also matches a file
	// called a, and it matches nothing for "/**". It reads "/a/" and "/" the right way.
	if folder, ok := strings.CutSuffix(line, "/**"); ok {
		line = folder + "/"
	}
	return pathPattern{
		prefix: texts[0],
		needle: slices.MaxFunc(texts, func(a, b string) int { return cmp.Compare(len(a), len(b)) }),
		length: len(line),
		line:   ignore.CompileIgnoreLines(line),
	}, nil
}

// compileName turns the name of a file or folder into its part of the line and returns the
// texts between its wildcards. Every character other than * and ? stands for itself. The
// library would hand most special ones on to a regular expression.
func compileName(name string) (line string, texts []string, err error) {
	var out, text strings.Builder
	escaped, previous := false, rune(0)
	for _, char := range name {
		switch {
		case !escaped && char == '\\':
			escaped = true
			continue
		case !escaped && char == '[':
			return "", nil, errors.New(`has a "[": ranges such as [a-z] are not supported, write "\[" for the character`)
		case !escaped && char == '*' && previous == '*':
			return "", nil, errors.New(`has a "**" that is not a whole name, as in "/a/**/b"`)
		case !escaped && (char == '*' || char == '?'):
			out.WriteString(map[rune]string{'*': "*", '?': "[^/]"}[char])
			texts = append(texts, text.String())
			text.Reset()
			previous = char
			continue
		default:
			out.WriteString(literal(char))
			text.WriteRune(char)
		}
		escaped, previous = false, 0
	}
	if escaped {
		return "", nil, errors.New(`has a "\" with nothing after it`)
	}
	return out.String(), append(texts, text.String()), nil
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
// Most patterns are ruled out by their text, which costs next to nothing.
func (m *matcher) covers(patterns []pathPattern, file string) bool {
	m.work += len(patterns)
	for _, pattern := range patterns {
		if !strings.HasPrefix(file, pattern.prefix) || !strings.Contains(file, pattern.needle) {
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
		return errors.New("the patterns take too long for this number of files; use fewer or shorter ones with wildcards")
	}
	return nil
}
