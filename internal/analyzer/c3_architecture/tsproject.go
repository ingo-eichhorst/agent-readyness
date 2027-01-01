package c3

import (
	"encoding/json"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
)

// Limits for references and file patterns, for the same reason as those in tsconfig.go:
// a file is compared with every pattern of every config that its tsconfig.json leads to.
const (
	maxTSReferences = 100  // configs that one tsconfig.json leads to
	maxTSGlobs      = 1000 // patterns in all of them together, and entries of one list
	maxTSGlobBytes  = 300  // length of one pattern
)

// tsConfig is one config file, with extends applied.
type tsConfig struct {
	aliases    tsAliases
	files      tsFileRules
	references []string    // config files it references
	projects   []*tsConfig // cache of tsConfigs.projects
}

// tsFileRules says which files belong to a config. Paths are absolute, because a config
// may extend one in another folder. A list is nil if it is not set.
type tsFileRules struct {
	folder           string // folder of the config, whose files belong to it by default
	files            []string
	include, exclude []tsGlob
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

	// Like TypeScript, each list replaces the one of an extended config as a whole. An
	// empty list is set and stands for no files.
	c.files.folder = filepath.ToSlash(dir)
	if project.Files != nil {
		c.files.files = []string{}
		for _, name := range project.Files[:min(len(project.Files), maxTSGlobs)] {
			c.files.files = append(c.files.files, filepath.ToSlash(shared.ResolveFrom(dir, name)))
		}
	}
	if project.Include != nil {
		c.files.include = newTSGlobs(dir, project.Include, false)
	}
	if project.Exclude != nil {
		c.files.exclude = newTSGlobs(dir, project.Exclude, true)
	}
	for _, reference := range project.References[:min(len(project.References), maxTSReferences)] {
		file := shared.ResolveFrom(dir, reference.Path)
		if !strings.HasSuffix(file, ".json") {
			file = filepath.Join(file, "tsconfig.json")
		}
		c.references = append(c.references, file)
	}
}

// override takes over the lists of a config that comes later.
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
	if r.files == nil && r.include == nil {
		return strings.HasPrefix(file, r.folder+"/") && !anyGlobMatches(r.exclude, file)
	}
	return slices.Contains(r.files, file) || anyGlobMatches(r.include, file) && !anyGlobMatches(r.exclude, file)
}

// tsGlob is a pattern of include or exclude, split at the slashes. "**" stands for any
// number of folders. In the other parts, "*" and "?" stand for characters.
type tsGlob []string

// newTSGlobs reads the patterns of one list. A folder stands for everything below it. In
// include, a name is a folder if it has no dot and no wildcard; in exclude every name can
// be one.
func newTSGlobs(dir string, patterns []string, isExclude bool) []tsGlob {
	globs := []tsGlob{}
	for _, pattern := range patterns[:min(len(patterns), maxTSGlobs)] {
		if len(pattern) > maxTSGlobBytes {
			continue
		}
		last := path.Base(pattern)
		isFolder := isExclude || last == "." || last == ".." || !strings.ContainsAny(last, ".*?")

		// path.Match gives these two a meaning that they do not have here.
		literal := strings.NewReplacer(`\`, `\\`, `[`, `\[`).Replace(filepath.ToSlash(shared.ResolveFrom(dir, pattern)))
		glob := tsGlob(strings.Split(literal, "/"))
		if isFolder {
			glob = append(glob, "**")
		}
		globs = append(globs, glob)
	}
	return globs
}

func anyGlobMatches(globs []tsGlob, file string) bool {
	if len(globs) == 0 {
		return false
	}
	parts := strings.Split(file, "/")
	return slices.ContainsFunc(globs, func(glob tsGlob) bool { return glob.match(parts) })
}

// match compares the pattern with a path. If a part does not fit, the last "**" before it
// takes one more folder. Earlier ones never have to, so the time stays short.
func (g tsGlob) match(file []string) bool {
	part, next := 0, 0       // positions in the pattern and in the path
	wildcard, taken := -1, 0 // position of the last "**", and where the path goes on after it
	for next < len(file) {
		if part < len(g) && g[part] == "**" {
			wildcard, taken = part, next
			part++
			continue
		}
		if part < len(g) {
			if fits, _ := path.Match(g[part], file[next]); fits {
				part++
				next++
				continue
			}
		}
		if wildcard < 0 {
			return false
		}
		taken++
		part, next = wildcard+1, taken
	}
	for part < len(g) && g[part] == "**" {
		part++
	}
	return part == len(g)
}

// projects returns a config and all configs that its references lead to, the closest
// first. Each one counts once, which ends the search if references lead in a circle.
func (c *tsConfigs) projects(config *tsConfig) []*tsConfig {
	if config.projects != nil {
		return config.projects
	}
	projects := []*tsConfig{config}
	globs := len(config.files.include) + len(config.files.exclude)
	for next := 0; next < len(projects); next++ {
		for _, file := range projects[next].references {
			project := c.load(file) // the same pointer for the same file
			if project == nil || slices.Contains(projects, project) {
				continue
			}
			globs += len(project.files.include) + len(project.files.exclude)
			if len(projects) > maxTSReferences || globs > maxTSGlobs {
				config.projects = projects
				return projects
			}
			projects = append(projects, project)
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
	aliases, absolute := config.aliases, filepath.ToSlash(filepath.Join(c.rootDir, file))
	for _, project := range c.projects(config) {
		if project.aliases.any() && project.files.contain(absolute) {
			aliases = project.aliases
			break
		}
	}
	c.byPath[file] = aliases
	return aliases
}
