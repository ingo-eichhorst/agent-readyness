package mmi

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Model is the intended architecture: which files belong to which layer, module and
// pattern, what these blocks may use, and what reviewers say. It comes from the
// `architecture` block of .arsrc.yml, which belongs to the scanned repository and is
// not trusted. A nil Model describes nothing.
type Model struct {
	layers, modules, patterns *view // nil if not described

	ignoreCycles  []string // as written
	acceptedFiles []pathPattern

	answers map[string]string // criterion -> yes, partial or no
	review  *types.MMIReview  // nil without answers

	placed *placements // where the files are; nil before Check
}

// patternKind is the kind of a block in the patterns view.
const patternKind = "pattern"

// view is one way to divide the code into blocks. A file belongs to one block at most.
type view struct {
	key     string // name in .arsrc.yml: layers, modules or patterns
	kind    string // name of one block: layer, module or pattern
	ordered bool   // a block may use those that come after it; otherwise what uses lists
	blocks  []block
}

// block is one layer, module or pattern.
type block struct {
	name   string
	files  []pathPattern
	uses   map[string]bool
	public []pathPattern // files that others may use; nil without an interface
}

// These types mirror the `architecture` block. Their names appear in error messages
// about unknown keys.
type (
	architecture struct {
		Layers       []layer  `yaml:"layers"` // top to bottom
		Modules      []module `yaml:"modules"`
		Patterns     []module `yaml:"patterns"`
		IgnoreCycles []string `yaml:"ignore_cycles"`
		Review       review   `yaml:"review"`
	}
	layer struct {
		Name      string   `yaml:"name"`
		Match     []string `yaml:"match"`
		Interface []string `yaml:"interface"`
	}
	module struct {
		Name      string   `yaml:"name"`
		Match     []string `yaml:"match"`
		Uses      []string `yaml:"uses"`
		Interface []string `yaml:"interface"`
	}
	// The answers are strings, so YAML does not turn yes and no into true and false.
	review struct {
		ClearResponsibilities      string   `yaml:"clear_responsibilities"`
		FoldersMirrorArchitecture  string   `yaml:"folders_mirror_architecture"`
		InterfacesVisible          string   `yaml:"interfaces_visible"`
		PatternsVisible            string   `yaml:"patterns_visible"`
		DomainAndTechnicalSeparate string   `yaml:"domain_and_technical_separate"`
		ReviewedBy                 []string `yaml:"reviewed_by"`
		ReviewedAt                 string   `yaml:"reviewed_at"`
	}
)

// ReadModel reads the `architecture` block from the content of an .arsrc.yml and checks
// everything that can be checked without the source files. It returns nil if there is no
// such block. Unknown keys are an error inside the block only: ARS has always accepted
// them in the rest of the file.
func ReadModel(config []byte) (*Model, error) {
	var found struct {
		Architecture yaml.Node `yaml:"architecture"`
	}
	if err := yaml.Unmarshal(config, &found); err != nil {
		return nil, err
	}
	if found.Architecture.IsZero() {
		return nil, nil
	}

	var file struct {
		Architecture *architecture        `yaml:"architecture"`
		Rest         map[string]yaml.Node `yaml:",inline"` // not checked here
	}
	decoder := yaml.NewDecoder(bytes.NewReader(config))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return nil, errors.New(strings.Map(visible, err.Error())) // it quotes unknown keys as they are
	}
	if file.Architecture == nil {
		return nil, nil
	}
	model, err := newModel(file.Architecture)
	if err != nil {
		return nil, fmt.Errorf("architecture: %w", err)
	}
	return model, nil
}

// newModel checks the blocks in the order of the file, so the same mistake is named first
// every time.
func newModel(arch *architecture) (*Model, error) {
	if err := checkPatternLength(arch); err != nil {
		return nil, err
	}

	layers := make([]module, len(arch.Layers))
	for i, l := range arch.Layers {
		layers[i] = module{Name: l.Name, Match: l.Match, Interface: l.Interface}
	}
	model := &Model{ignoreCycles: arch.IgnoreCycles}
	var err error
	if model.layers, err = newView(view{key: "layers", kind: "layer", ordered: true}, layers); err != nil {
		return nil, err
	}
	if model.modules, err = newView(view{key: "modules", kind: "module"}, arch.Modules); err != nil {
		return nil, err
	}
	if model.patterns, err = newView(view{key: "patterns", kind: patternKind}, arch.Patterns); err != nil {
		return nil, err
	}

	if model.acceptedFiles, err = compilePatterns(arch.IgnoreCycles); err != nil {
		return nil, fmt.Errorf("ignore_cycles: %w", err)
	}
	if err := model.addReview(arch.Review); err != nil {
		return nil, fmt.Errorf("review: %w", err)
	}
	return model, nil
}

// newView adds the blocks to a view. It returns nil if there are none.
func newView(v view, blocks []module) (*view, error) {
	if len(blocks) == 0 {
		return nil, nil
	}
	if err := v.add(blocks); err != nil {
		return nil, fmt.Errorf("%s: %w", v.key, err)
	}
	return &v, nil
}

// add checks the blocks and compiles their patterns.
func (v *view) add(blocks []module) error {
	known := make(map[string]bool, len(blocks))
	for i, b := range blocks {
		switch {
		case b.Name == "":
			return fmt.Errorf("%s %d has no name", v.kind, i+1)
		case !printable(b.Name):
			return fmt.Errorf("the name %q has characters that cannot be printed", b.Name)
		case known[b.Name]:
			return fmt.Errorf("two entries have the name %q", b.Name)
		case len(b.Match) == 0:
			return fmt.Errorf("%q has no match patterns", b.Name)
		}
		known[b.Name] = true
	}
	for _, b := range blocks {
		added := block{name: b.Name, uses: make(map[string]bool, len(b.Uses))}
		for _, used := range b.Uses {
			if !known[used] {
				return fmt.Errorf("%q uses %q, but there is no %s with this name", b.Name, used, v.kind)
			}
			added.uses[used] = true
		}
		var err error
		if added.files, err = compilePatterns(b.Match); err != nil {
			return fmt.Errorf("%q: %w", b.Name, err)
		}
		if added.public, err = compilePatterns(b.Interface); err != nil {
			return fmt.Errorf("interface of %q: %w", b.Name, err)
		}
		v.blocks = append(v.blocks, added)
	}
	return nil
}

// addReview takes over the answers. A question without an answer stays open.
func (m *Model) addReview(given review) error {
	m.answers = make(map[string]string)
	for _, question := range []struct{ criterion, key, answer string }{
		{"1.1.5", "clear_responsibilities", given.ClearResponsibilities},
		{"1.1.6", "folders_mirror_architecture", given.FoldersMirrorArchitecture},
		{"1.2.2", "interfaces_visible", given.InterfacesVisible},
		{"3.3", "patterns_visible", given.PatternsVisible},
		{"3.4", "domain_and_technical_separate", given.DomainAndTechnicalSeparate},
	} {
		if question.answer == "" {
			continue
		}
		if _, ok := Rating[question.answer]; !ok {
			return fmt.Errorf("%s is %q, want yes, partial or no", question.key, question.answer)
		}
		m.answers[question.criterion] = question.answer
	}
	if given.ReviewedAt != "" {
		if _, err := time.Parse(time.DateOnly, given.ReviewedAt); err != nil {
			return fmt.Errorf("reviewed_at is %q, want a date such as 2026-12-30", given.ReviewedAt)
		}
	}
	for _, name := range given.ReviewedBy {
		if !printable(name) {
			return fmt.Errorf("the name %q in reviewed_by has characters that cannot be printed", name)
		}
	}
	if len(m.answers) > 0 {
		m.review = &types.MMIReview{By: given.ReviewedBy, At: given.ReviewedAt}
	}
	return nil
}

// printable keeps control characters out of the output. They could move the cursor of a
// terminal and hide text.
func printable(name string) bool {
	return !strings.ContainsFunc(name, func(char rune) bool { return !unicode.IsPrint(char) })
}

// visible replaces the characters that printable refuses, except for line breaks.
func visible(char rune) rune {
	if char == '\n' || unicode.IsPrint(char) {
		return char
	}
	return unicode.ReplacementChar
}

// placement says where the files are in a view.
type placement struct {
	*view
	blockOf map[string]int  // file -> index of its block; files outside all blocks are missing
	public  map[string]bool // files in the interface of their block
}

// placements says where the files are in each view. Views that the model does not describe
// are nil.
type placements struct {
	layers, modules, patterns *placement

	accepted map[string]bool // files on the ignore_cycles list
}

// Check finds the block of each file in each view. It fails if a file is in two blocks of
// one view or a block has no files. The paths are relative to the scanned root and use
// slashes. They are those of all source files, also of files that the analyzers do not read
// on this platform: a model must not fit on one computer and fail on another.
func (m *Model) Check(files []string) error {
	if m == nil {
		return nil
	}
	sorted := slices.Compact(slices.Sorted(slices.Values(files)))
	paths := &matcher{}
	placed := placements{accepted: make(map[string]bool)}
	var err error
	if placed.layers, err = m.layers.place(sorted, paths); err != nil {
		return err
	}
	if placed.modules, err = m.modules.place(sorted, paths); err != nil {
		return err
	}
	if placed.patterns, err = m.patterns.place(sorted, paths); err != nil {
		return err
	}
	for _, file := range sorted {
		placed.accepted[file] = paths.covers(m.acceptedFiles, file)
		if err := paths.check(); err != nil {
			return fmt.Errorf("architecture: ignore_cycles: %w", err)
		}
	}
	m.placed = &placed
	return nil
}

// place finds the block of each file. It returns nil for a view that is not described.
func (v *view) place(files []string, paths *matcher) (*placement, error) {
	if v == nil {
		return nil, nil
	}
	placed := &placement{view: v, blockOf: make(map[string]int), public: make(map[string]bool)}
	if err := placed.add(files, paths); err != nil {
		return nil, fmt.Errorf("architecture: %s: %w", v.key, err)
	}
	return placed, nil
}

// add finds the block of each file. With several mistakes it names the first file, or the
// first block of .arsrc.yml.
func (p *placement) add(files []string, paths *matcher) error {
	size, public := make([]int, len(p.blocks)), make([]int, len(p.blocks))
	for _, file := range files {
		for i, b := range p.blocks {
			if !paths.covers(b.files, file) {
				continue
			}
			if first, taken := p.blockOf[file]; taken {
				return fmt.Errorf("%q is in two blocks, %q and %q", file, p.blocks[first].name, b.name)
			}
			p.blockOf[file] = i
			size[i]++
			if paths.covers(b.public, file) {
				p.public[file] = true
				public[i]++
			}
		}
		if err := paths.check(); err != nil {
			return err
		}
	}
	for i, b := range p.blocks {
		if size[i] == 0 {
			return fmt.Errorf("%q matches no source file (tests and generated files do not count)", b.name)
		}
		// A typo here would turn every use of the block into a violation.
		if b.public != nil && public[i] == 0 {
			return fmt.Errorf("the interface of %q matches none of its source files", b.name)
		}
	}
	return nil
}

// checkPatternLength runs before the patterns are compiled.
func checkPatternLength(arch *architecture) error {
	lists := [][]string{arch.IgnoreCycles}
	for _, l := range arch.Layers {
		lists = append(lists, l.Match, l.Interface)
	}
	for _, m := range slices.Concat(arch.Modules, arch.Patterns) {
		lists = append(lists, m.Match, m.Interface)
	}
	total := 0
	for _, list := range lists {
		for _, pattern := range list {
			total += len(pattern)
		}
	}
	if total > maxPatternLength {
		return fmt.Errorf("all patterns together have %d characters, the limit is %d", total, maxPatternLength)
	}
	return nil
}
