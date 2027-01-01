package c3

import (
	"encoding/json"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Limits for references and file patterns, for the same reason as those in tsconfig.go:
// a file is compared with the patterns of every referenced config.
const (
	maxTSReferences   = 100 // references of one config, and configs they all lead to
	maxPatternsPerKey = 100 // patterns in include, and in exclude
)

// tsConfig is one config file, with extends applied.
type tsConfig struct {
	aliases    tsAliases
	files      tsFileRules
	references []string    // config files it references
	projects   []*tsConfig // cache of tsConfigs.projects
}

// tsFileRules says which files belong to a config. Paths and patterns are absolute,
// because a config may extend one in another folder. A list is nil if it is not set.
type tsFileRules struct {
	folder                  string // folder of the config, whose files belong to it by default
	files, include, exclude []string
	compiled                *tsFileMatcher // cache of matcher
}

// tsFileMatcher is the form of tsFileRules that a file is compared with.
type tsFileMatcher struct {
	files            map[string]bool
	include, exclude *regexp.Regexp // nil matches nothing
}

// readProject reads the parts of a config that are about its files and references. A
// mistake in them does not make the aliases of the config unusable.
func (c *tsConfig) readProject(dir string, data []byte) {
	var project struct {
		Files      []string `json:"files"`
		Include    []string `json:"include"`
		Exclude    []string `json:"exclude"`
		References []struct {
			Path string `json:"path"`
		} `json:"references"`
	}
	_ = json.Unmarshal(data, &project)

	include := project.Include[:min(len(project.Include), maxPatternsPerKey)]
	for i, pattern := range include {
		if last := path.Base(pattern); last == "." || last == ".." {
			include[i] += "/**/*" // the name of that folder may have a dot
		}
	}
	c.files.folder = dir
	c.files.override(tsFileRules{
		files:   resolveAll(dir, project.Files),
		include: resolveAll(dir, include),
		exclude: resolveAll(dir, project.Exclude[:min(len(project.Exclude), maxPatternsPerKey)]),
	})
	for _, reference := range project.References[:min(len(project.References), maxTSReferences)] {
		file := resolveFrom(dir, reference.Path)
		if !strings.HasSuffix(file, ".json") {
			file = filepath.Join(file, "tsconfig.json")
		}
		c.references = append(c.references, file)
	}
}

// resolveAll applies resolveFrom to a list. It keeps the difference between a list that
// is empty, which stands for no files, and one that is not set.
func resolveAll(dir string, names []string) []string {
	if names == nil {
		return nil
	}
	resolved := make([]string, 0, len(names))
	for _, name := range names {
		resolved = append(resolved, resolveFrom(dir, name))
	}
	return resolved
}

// override applies the rules of a config that comes later. Like TypeScript it replaces
// each list as a whole.
func (r *tsFileRules) override(later tsFileRules) {
	if later.files != nil {
		r.files = later.files
	}
	if later.include != nil {
		r.include = later.include
	}
	if later.exclude != nil {
		r.exclude = later.exclude
	}
}

// contain reports whether a file, given by its absolute path, belongs to the config.
func (r *tsFileRules) contain(file string) bool {
	if r.compiled == nil {
		r.compiled = r.matcher()
	}
	rules, file := r.compiled, filepath.ToSlash(file)
	return rules.files[file] ||
		rules.include != nil && rules.include.MatchString(file) &&
			(rules.exclude == nil || !rules.exclude.MatchString(file))
}

func (r *tsFileRules) matcher() *tsFileMatcher {
	include := r.include
	if include == nil && r.files == nil {
		include = []string{filepath.Join(r.folder, "**/*")}
	}
	matcher := &tsFileMatcher{
		files:   make(map[string]bool, len(r.files)),
		include: tsPatternsToRegexp(include, false),
		exclude: tsPatternsToRegexp(r.exclude, true),
	}
	for _, file := range r.files {
		matcher.files[filepath.ToSlash(file)] = true
	}
	return matcher
}

// tsPatternsToRegexp turns the patterns of include or exclude into one expression, or
// nil if there are none. "**" stands for any number of folders, "*" and "?" for
// characters other than "/". A folder stands for everything below it. In include, a name
// is a folder if it has no dot and no wildcard; in exclude every name can be one.
func tsPatternsToRegexp(patterns []string, isExclude bool) *regexp.Regexp {
	var alternatives []string
	for _, pattern := range patterns {
		parts := strings.Split(filepath.ToSlash(pattern), "/")
		isFolder := isExclude || !strings.ContainsAny(parts[len(parts)-1], ".*?")

		expression := regexp.QuoteMeta(parts[0]) // empty, or the drive on Windows
		for _, part := range parts[1:] {
			if part == "**" {
				expression += `(?:/[^/]+)*`
				continue
			}
			part = strings.ReplaceAll(regexp.QuoteMeta(part), `\*`, `[^/]*`)
			expression += "/" + strings.ReplaceAll(part, `\?`, `[^/]`)
		}
		if isFolder {
			expression += `(?:/.*)?`
		}
		alternatives = append(alternatives, expression)
	}
	if len(alternatives) == 0 {
		return nil
	}
	expression, err := regexp.Compile(`^(?:` + strings.Join(alternatives, "|") + `)$`)
	if err != nil { // too large
		return nil
	}
	return expression
}

// projects returns a config and all configs that its references lead to, the closest
// first. Each one counts once, which ends the search if references lead in a circle.
func (c *tsConfigs) projects(config *tsConfig) []*tsConfig {
	if config.projects != nil {
		return config.projects
	}
	projects := []*tsConfig{config}
	for next := 0; next < len(projects); next++ {
		for _, file := range projects[next].references {
			if len(projects) > maxTSReferences {
				break
			}
			// load returns the same pointer for the same file.
			if project, ok := c.load(file); ok && !slices.Contains(projects, project) {
				projects = append(projects, project)
			}
		}
	}
	config.projects = projects
	return projects
}

// forFile returns the aliases that apply in a file, given by its path relative to the
// root. They come from the nearest tsconfig.json, or from a config it references if that
// one has aliases and the file belongs to it. This is the layout of Vite, where
// tsconfig.json has nothing but references to tsconfig.app.json and tsconfig.node.json.
func (c *tsConfigs) forFile(file string) tsAliases {
	config := c.nearest(filepath.ToSlash(filepath.Dir(file)))
	if len(config.references) == 0 {
		return config.aliases
	}
	if aliases, seen := c.byPath[file]; seen {
		return aliases
	}
	aliases := config.aliases
	for _, project := range c.projects(config) {
		if project.aliases.any() && project.files.contain(filepath.Join(c.rootDir, file)) {
			aliases = project.aliases
			break
		}
	}
	c.byPath[file] = aliases
	return aliases
}
