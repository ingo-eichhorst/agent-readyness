package c3

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// tsAliases is what a tsconfig.json says about imports that do not start with a dot.
// Folders are absolute, because a config may extend one outside the scanned root.
type tsAliases struct {
	baseURL  string              // folder of compilerOptions.baseUrl, "" if not set
	paths    map[string][]string // compilerOptions.paths: pattern -> targets
	pathsDir string              // folder of the config that declares paths
}

// tsConfigs finds and reads the tsconfig.json files of a project.
//
// Supported: the nearest tsconfig.json in the folder of a file or above it, up to the
// scanned root; baseUrl; paths with and without "*"; extends with one or several
// relative or absolute paths; comments and trailing commas.
//
// Not supported: extends from a package in node_modules, references, include and
// exclude, rootDirs, ${configDir}, and files with another name (tsconfig.app.json)
// unless a tsconfig.json extends them.
type tsConfigs struct {
	rootDir string
	byDir   map[string]tsAliases // folder relative to the root -> aliases that apply there
	byFile  map[string]tsAliases // config file -> its aliases, with extends applied
}

func newTSConfigs(rootDir string) *tsConfigs {
	if abs, err := filepath.Abs(rootDir); err == nil {
		rootDir = abs
	}
	return &tsConfigs{
		rootDir: rootDir,
		byDir:   make(map[string]tsAliases),
		byFile:  make(map[string]tsAliases),
	}
}

// candidates returns the paths, relative to the scanned root, that a non-relative
// import in a file of the given folder may mean, in the order TypeScript tries them.
func (c *tsConfigs) candidates(dir, importPath string) []string {
	aliases := c.forDir(dir)

	var found []string
	if targets, wildcard, ok := matchTSPaths(aliases.paths, importPath); ok {
		// A matching pattern is final: TypeScript does not try baseUrl after it.
		base := aliases.baseURL
		if base == "" {
			base = aliases.pathsDir
		}
		for _, target := range targets {
			found = append(found, resolveFrom(base, strings.Replace(target, "*", wildcard, 1)))
		}
	} else if aliases.baseURL != "" {
		found = append(found, resolveFrom(aliases.baseURL, importPath))
	}

	var relative []string
	for _, file := range found {
		if rel, err := filepath.Rel(c.rootDir, file); err == nil {
			relative = append(relative, filepath.ToSlash(rel))
		}
	}
	return relative
}

// forDir returns the aliases for files in a folder: those of the nearest tsconfig.json.
func (c *tsConfigs) forDir(dir string) tsAliases {
	if aliases, seen := c.byDir[dir]; seen {
		return aliases
	}
	aliases, ok := c.load(filepath.Join(c.rootDir, dir, "tsconfig.json"))
	if parent := path.Dir(dir); !ok && parent != dir {
		aliases = c.forDir(parent)
	}
	c.byDir[dir] = aliases
	return aliases
}

// load reads a config file and everything it extends. ok is false if there is no such
// file. A file that cannot be parsed still counts as the config of its folder.
func (c *tsConfigs) load(file string) (aliases tsAliases, ok bool) {
	if aliases, seen := c.byFile[file]; seen {
		return aliases, true
	}
	// Only regular files: a repository can hold a symlink to an endless device.
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return tsAliases{}, false
	}
	c.byFile[file] = tsAliases{} // ends the recursion if configs extend each other

	data, err := os.ReadFile(file)
	if err != nil {
		return tsAliases{}, true
	}
	var config struct {
		Extends         stringOrList `json:"extends"`
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if err := json.Unmarshal(jsonWithoutComments(data), &config); err != nil {
		return tsAliases{}, true
	}

	dir := filepath.Dir(file)
	for _, reference := range config.Extends {
		if base, ok := c.load(extendedTSConfig(dir, reference)); ok {
			aliases.override(base)
		}
	}
	own := tsAliases{paths: config.CompilerOptions.Paths, pathsDir: dir}
	if config.CompilerOptions.BaseURL != "" {
		own.baseURL = resolveFrom(dir, config.CompilerOptions.BaseURL)
	}
	aliases.override(own)

	c.byFile[file] = aliases
	return aliases, true
}

// override applies the settings of a config that comes later. TypeScript replaces
// paths as a whole and does not merge them.
func (a *tsAliases) override(later tsAliases) {
	if later.baseURL != "" {
		a.baseURL = later.baseURL
	}
	if later.paths != nil {
		a.paths, a.pathsDir = later.paths, later.pathsDir
	}
}

// extendedTSConfig returns the file that an extends entry names, or "" for a package.
func extendedTSConfig(dir, reference string) string {
	isPath := strings.HasPrefix(reference, "./") || strings.HasPrefix(reference, "../") || filepath.IsAbs(reference)
	if !isPath {
		return ""
	}
	if !strings.HasSuffix(reference, ".json") {
		reference += ".json"
	}
	return resolveFrom(dir, reference)
}

// resolveFrom joins a path from a config with a folder, unless it is absolute already.
func resolveFrom(dir, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, name)
}

// matchTSPaths finds the targets for an import: an exact entry first, then the pattern
// with the longest text before the "*". wildcard is the part that the "*" stands for.
func matchTSPaths(paths map[string][]string, importPath string) (targets []string, wildcard string, ok bool) {
	if targets, ok := paths[importPath]; ok {
		return targets, "", true
	}
	longest := -1
	for _, pattern := range slices.Sorted(maps.Keys(paths)) {
		prefix, suffix, isPattern := strings.Cut(pattern, "*")
		if !isPattern || len(prefix) <= longest || len(importPath) < len(prefix)+len(suffix) ||
			!strings.HasPrefix(importPath, prefix) || !strings.HasSuffix(importPath, suffix) {
			continue
		}
		longest = len(prefix)
		targets, ok = paths[pattern], true
		wildcard = importPath[len(prefix) : len(importPath)-len(suffix)]
	}
	return targets, wildcard, ok
}

// stringOrList accepts "a" and ["a", "b"], the two forms of extends.
type stringOrList []string

func (s *stringOrList) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*s = stringOrList{single}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(s))
}

// jsonWithoutComments turns the JSON dialect of tsconfig.json into plain JSON: it drops
// comments, trailing commas and a byte order mark. Strings stay as they are, which
// matters because aliases like "@/*" contain the start of a comment.
func jsonWithoutComments(source []byte) []byte {
	source = bytes.TrimPrefix(source, []byte("\xef\xbb\xbf"))
	plain := make([]byte, 0, len(source))
	for pos := 0; pos < len(source); {
		rest := source[pos:]
		switch {
		case rest[0] == '"':
			end := jsonStringLength(rest)
			plain = append(plain, rest[:end]...)
			pos += end
		case bytes.HasPrefix(rest, []byte("//")):
			pos += lengthUntil(rest, "\n")
		case bytes.HasPrefix(rest, []byte("/*")):
			pos += 2 + lengthUntil(rest[2:], "*/") + 2
		case rest[0] == '}' || rest[0] == ']':
			plain = bytes.TrimRight(plain, " \t\r\n")
			plain = append(bytes.TrimSuffix(plain, []byte(",")), rest[0])
			pos++
		default:
			plain = append(plain, rest[0])
			pos++
		}
	}
	return plain
}

// jsonStringLength returns the length of the string literal at the start of source,
// quotes included, or the length of source if the literal does not end.
func jsonStringLength(source []byte) int {
	for pos := 1; pos < len(source); pos++ {
		switch source[pos] {
		case '\\':
			pos++
		case '"':
			return pos + 1
		}
	}
	return len(source)
}

// lengthUntil returns the number of bytes before marker, or all if there is none.
func lengthUntil(source []byte, marker string) int {
	if end := bytes.Index(source, []byte(marker)); end >= 0 {
		return end
	}
	return len(source)
}
