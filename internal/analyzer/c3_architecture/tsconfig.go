package c3

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Limits for config files. The scanned repository is not trusted, and every import
// is compared with every pattern. Real files stay far below both.
const (
	maxTSConfigBytes  = 1 << 20
	maxTargetsPerPath = 50
)

// tsAliases is what a tsconfig.json says about imports that do not start with a dot.
// Folders are absolute, because a config may extend one outside the scanned root.
type tsAliases struct {
	baseURL  string   // folder of compilerOptions.baseUrl, "" if not set
	paths    *tsPaths // compilerOptions.paths, nil if not set
	pathsDir string   // folder of the config that declares paths
}

// any reports whether the aliases can lead an import anywhere.
func (a *tsAliases) any() bool {
	return a.baseURL != "" || a.paths != nil
}

// tsConfigs finds and reads the tsconfig.json files of a project.
//
// Supported: the nearest tsconfig.json in the folder of a file or above it, up to the
// scanned root; baseUrl; paths with and without "*"; extends with one or several
// relative or absolute paths; references, with the files, include and exclude of the
// configs they lead to (see tsproject.go); comments and trailing commas.
//
// Not supported: extends from a package in node_modules, rootDirs, ${configDir}, and
// files with another name (tsconfig.app.json) unless a tsconfig.json extends or
// references them. A file belongs to a referenced config only if files or include name
// it, not if another file of that config imports it.
type tsConfigs struct {
	rootDir string
	byDir   map[string]*tsConfig // folder relative to the root -> nearest tsconfig.json
	byFile  map[string]*tsConfig // config file -> its content, nil if there is no such file
	byPath  map[string]tsAliases // source file relative to the root -> aliases, if its config has references
}

func newTSConfigs(rootDir string) *tsConfigs {
	if abs, err := filepath.Abs(rootDir); err == nil {
		rootDir = abs
	}
	return &tsConfigs{
		rootDir: rootDir,
		byDir:   make(map[string]*tsConfig),
		byFile:  make(map[string]*tsConfig),
		byPath:  make(map[string]tsAliases),
	}
}

// candidates returns the paths, relative to the scanned root, that a non-relative
// import in the given file may mean, in the order TypeScript tries them.
func (c *tsConfigs) candidates(file, importPath string) []string {
	aliases := c.forFile(file)

	var found []string
	if targets, wildcard, ok := aliases.paths.match(importPath); ok {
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

// nearest returns the tsconfig.json for files in a folder, or an empty one.
func (c *tsConfigs) nearest(dir string) *tsConfig {
	if config, seen := c.byDir[dir]; seen {
		return config
	}
	config := c.load(filepath.Join(c.rootDir, dir, "tsconfig.json"))
	if config == nil {
		config = &tsConfig{}
		if parent := path.Dir(dir); parent != dir {
			config = c.nearest(parent)
		}
	}
	c.byDir[dir] = config
	return config
}

// load reads a config file and everything it extends. It returns nil if there is no such
// file. A file that cannot be parsed still counts as the config of its folder.
func (c *tsConfigs) load(file string) *tsConfig {
	if loaded, seen := c.byFile[file]; seen {
		return loaded
	}
	// Only regular files: opening a symlink to a pipe or device could block forever.
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		c.byFile[file] = nil
		return nil
	}
	c.byFile[file] = &tsConfig{} // ends the recursion if configs extend each other

	data, err := readLimited(file, maxTSConfigBytes)
	if err != nil {
		return c.byFile[file]
	}
	var config struct {
		Extends         stringOrList `json:"extends"`
		CompilerOptions struct {
			BaseURL string   `json:"baseUrl"`
			Paths   *tsPaths `json:"paths"`
		} `json:"compilerOptions"`
	}
	data = jsonWithoutComments(data)
	if err := json.Unmarshal(data, &config); err != nil {
		return c.byFile[file]
	}

	dir := filepath.Dir(file)
	loaded := &tsConfig{}
	for _, reference := range config.Extends {
		if base := c.loadExtended(dir, reference); base != nil {
			loaded.aliases.override(base.aliases)
			loaded.files.override(base.files)
		}
	}
	own := tsAliases{paths: config.CompilerOptions.Paths, pathsDir: dir}
	if config.CompilerOptions.BaseURL != "" {
		own.baseURL = resolveFrom(dir, config.CompilerOptions.BaseURL)
	}
	loaded.aliases.override(own)
	loaded.readProject(dir, data)

	c.byFile[file] = loaded
	return loaded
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

// loadExtended reads the config that an extends entry names. Like TypeScript, it tries
// the name as it is before it adds ".json". Packages are not looked up. It returns nil
// if there is no such config.
func (c *tsConfigs) loadExtended(dir, reference string) *tsConfig {
	isPath := strings.HasPrefix(reference, "./") || strings.HasPrefix(reference, "../") || filepath.IsAbs(reference)
	if !isPath {
		return nil
	}
	file := resolveFrom(dir, reference)
	if base := c.load(file); base != nil || strings.HasSuffix(file, ".json") {
		return base
	}
	return c.load(file + ".json")
}

// readLimited reads a file, or fails if it is larger than limit. It does not trust
// the size that the file system reports, which is 0 for some special files.
func readLimited(file string, limit int64) ([]byte, error) {
	source, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	data, err := io.ReadAll(io.LimitReader(source, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("file too large")
	}
	return data, err
}

// resolveFrom joins a path from a config with a folder, unless it is absolute already.
func resolveFrom(dir, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, name)
}

// tsPaths is compilerOptions.paths, split into names and patterns with a "*".
// Patterns keep the order of the file, because TypeScript takes the first one if two
// fit equally well.
type tsPaths struct {
	exact    map[string][]string
	patterns []tsPattern
}

// tsPattern is an entry like "@/*": the text before and after the "*", and its targets.
type tsPattern struct {
	prefix, suffix string
	targets        []string
}

// UnmarshalJSON reads the object entry by entry, since a Go map loses their order.
func (p *tsPaths) UnmarshalJSON(data []byte) error {
	p.exact = make(map[string][]string)
	entries := json.NewDecoder(bytes.NewReader(data))
	if start, err := entries.Token(); err != nil || start != json.Delim('{') {
		return errors.New("paths is not an object")
	}
	for entries.More() {
		key, err := entries.Token()
		if err != nil {
			return err
		}
		var targets []string
		if err := entries.Decode(&targets); err != nil {
			return err
		}
		targets = targets[:min(len(targets), maxTargetsPerPath)]

		name, _ := key.(string)
		if prefix, suffix, isPattern := strings.Cut(name, "*"); isPattern {
			p.patterns = append(p.patterns, tsPattern{prefix, suffix, targets})
		} else {
			p.exact[name] = targets
		}
	}
	return nil
}

// match finds the targets for an import: an exact entry first, then the pattern with
// the longest text before the "*". wildcard is the part that the "*" stands for.
func (p *tsPaths) match(importPath string) (targets []string, wildcard string, ok bool) {
	if p == nil {
		return nil, "", false
	}
	if targets, ok := p.exact[importPath]; ok {
		return targets, "", true
	}
	longest := -1
	for _, pattern := range p.patterns {
		if len(pattern.prefix) <= longest || len(importPath) < len(pattern.prefix)+len(pattern.suffix) ||
			!strings.HasPrefix(importPath, pattern.prefix) || !strings.HasSuffix(importPath, pattern.suffix) {
			continue
		}
		longest = len(pattern.prefix)
		targets, ok = pattern.targets, true
		wildcard = importPath[len(pattern.prefix) : len(importPath)-len(pattern.suffix)]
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
