package c2

import (
	"cmp"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Constants for TypeScript C2 metrics computation.
const (
	toPerKLOCTS           = 1000.0
	toPercentTS           = 100.0
	strictNullCheckPoints = 50.0
	chainDensityScale     = 10.0
	maxChainScore         = 50.0
	// anyRateAnnotationScale converts any-usages-per-KLOC to a coverage penalty.
	// e.g. 5 any/KLOC → 100 - 15 = 85%; 33 any/KLOC → 0%.
	anyRateAnnotationScale = 3.0
)

// c2TypeScriptAnalyzer computes C2 (Semantic Explicitness) metrics for TypeScript code
// using Tree-sitter for parsing.
type c2TypeScriptAnalyzer struct {
	tsParser *parser.TreeSitterParser
}

// Newc2TypeScriptAnalyzer creates a TypeScript C2 analyzer with the given Tree-sitter parser.
func newC2TypeScriptAnalyzer(p *parser.TreeSitterParser) *c2TypeScriptAnalyzer {
	return &c2TypeScriptAnalyzer{tsParser: p}
}

// Analyze computes C2 metrics for a TypeScript AnalysisTarget.
type tsAccumulator struct {
	anyCount           int // total explicit `any` type usages (all contexts)
	magicNumberCount   int
	totalLOC           int
	optionalChainCount int
	totalFunctions     int
	consistentNames    int // identifiers following TS naming conventions
	totalNamingChecked int // total identifiers checked for naming conventions
}

func (a *c2TypeScriptAnalyzer) Analyze(target *types.AnalysisTarget) (*types.C2LanguageMetrics, error) {
	var sourceFiles []types.SourceFile
	for _, sf := range target.Files {
		if sf.Class == types.ClassSource {
			sourceFiles = append(sourceFiles, sf)
		}
	}
	if len(sourceFiles) == 0 {
		return &types.C2LanguageMetrics{}, nil
	}

	acc := a.accumulateTSMetrics(sourceFiles)
	return acc.buildMetrics(target.RootDir), nil
}

func (a *c2TypeScriptAnalyzer) accumulateTSMetrics(sourceFiles []types.SourceFile) tsAccumulator {
	var acc tsAccumulator
	for _, sf := range sourceFiles {
		content, err := os.ReadFile(sf.Path)
		if err != nil {
			continue
		}
		ext := strings.ToLower(filepath.Ext(sf.Path))
		tree, err := a.tsParser.ParseFile(types.LangTypeScript, ext, content)
		if err != nil {
			continue
		}
		root := tree.RootNode()
		acc.totalLOC += shared.CountLines(content)
		acc.anyCount += tsCountAnyUsages(root, content)
		acc.totalFunctions += tsCountFunctions(root)
		acc.magicNumberCount += tsMagicNumbers(root, content)
		acc.optionalChainCount += tsOptionalChaining(root)
		consistent, total := tsNamingConsistency(root, content, ext)
		acc.consistentNames += consistent
		acc.totalNamingChecked += total
		tree.Close()
	}
	return acc
}

func (acc *tsAccumulator) buildMetrics(rootDir string) *types.C2LanguageMetrics {
	metrics := &types.C2LanguageMetrics{}

	// TypeAnnotationCoverage: inverse of any-usage rate per KLOC.
	// TypeScript uses inference, so counting missing annotations is misleading.
	// High-quality TS code avoids explicit `any`; this metric is fair regardless
	// of whether inference is used.
	if acc.totalLOC > 0 {
		anyRatePerKLOC := float64(acc.anyCount) / float64(acc.totalLOC) * toPerKLOCTS
		coverage := toPercentTS - anyRatePerKLOC*anyRateAnnotationScale
		if coverage < 0 {
			coverage = 0
		}
		metrics.TypeAnnotationCoverage = coverage
	}

	metrics.MagicNumberCount = acc.magicNumberCount
	if acc.totalLOC > 0 {
		metrics.MagicNumberRatio = float64(acc.magicNumberCount) / float64(acc.totalLOC) * toPerKLOCTS
	}

	strictMode, strictNullChecks := tsDetectStrictMode(rootDir)
	if strictMode {
		metrics.TypeStrictness = 1
	}

	metrics.NullSafety = tsNullSafetyScore(strictNullChecks, acc.optionalChainCount, acc.totalLOC)
	if acc.totalNamingChecked > 0 {
		metrics.NamingConsistency = float64(acc.consistentNames) / float64(acc.totalNamingChecked) * toPercentTS
	} else {
		metrics.Unavailable = map[string]bool{"naming_consistency": true}
	}
	metrics.TotalFunctions = acc.totalFunctions
	metrics.TotalIdentifiers = acc.totalNamingChecked
	metrics.LOC = acc.totalLOC
	return metrics
}

func tsNullSafetyScore(strictNullChecks bool, optionalChainCount, totalLOC int) float64 {
	score := 0.0
	if strictNullChecks {
		score += strictNullCheckPoints
	}
	if totalLOC > 0 {
		chainDensity := float64(optionalChainCount) / float64(totalLOC) * toPerKLOCTS
		chainScore := chainDensity * chainDensityScale
		if chainScore > maxChainScore {
			chainScore = maxChainScore
		}
		score += chainScore
	}
	return score
}

// tsMagicNumbers counts magic numbers in TypeScript code.
func tsMagicNumbers(root *tree_sitter.Node, content []byte) int {
	count := 0

	shared.WalkTree(root, func(node *tree_sitter.Node) {
		if node.Kind() != "number" {
			return
		}

		value := shared.NodeText(node, content)

		// Exclude common values
		if isTSCommonNumeric(value) {
			return
		}

		// Check parents for const declaration or enum
		parent := node.Parent()
		for parent != nil {
			parentKind := parent.Kind()
			if parentKind == "lexical_declaration" {
				// Check if it's a const
				for i := uint(0); i < parent.ChildCount(); i++ {
					child := parent.Child(i)
					if child != nil && shared.NodeText(child, content) == "const" {
						return
					}
				}
			}
			if parentKind == "enum_body" || parentKind == "enum_declaration" {
				return
			}
			parent = parent.Parent()
		}

		count++
	})

	return count
}

// tsOptionalChaining counts optional chaining (?.) usage.
func tsOptionalChaining(root *tree_sitter.Node) int {
	count := 0

	shared.WalkTree(root, func(node *tree_sitter.Node) {
		nodeKind := node.Kind()
		// Tree-sitter represents optional chaining as member_expression with optional_chain
		if nodeKind == "optional_chain" {
			count++
		}
	})

	return count
}

// tsCountAnyUsages counts all explicit `any` type usages in a TypeScript file.
// It walks the entire AST looking for predefined_type nodes with text "any",
// covering variable declarations, function annotations, and other contexts.
func tsCountAnyUsages(root *tree_sitter.Node, content []byte) int {
	count := 0
	shared.WalkTree(root, func(node *tree_sitter.Node) {
		if node.Kind() == "predefined_type" && shared.NodeText(node, content) == "any" {
			count++
		}
	})
	return count
}

// tsCountFunctions counts function declarations, method definitions, and arrow functions.
func tsCountFunctions(root *tree_sitter.Node) int {
	count := 0
	shared.WalkTree(root, func(node *tree_sitter.Node) {
		switch node.Kind() {
		case "function_declaration", "method_definition", "arrow_function":
			count++
		}
	})
	return count
}

// tsDetectStrictMode scans all tsconfig*.json files under rootDir for strict mode settings,
// together with the configs they extend. This handles monorepos where strict: true may live
// in a nested config, and the layout of Vite, where tsconfig.json only references
// tsconfig.app.json. Returns (isStrict, hasStrictNullChecks).
//
// Not found: strict mode that comes from a package in node_modules, and a referenced config
// in a hidden folder or with a name that does not start with "tsconfig".
func tsDetectStrictMode(rootDir string) (bool, bool) {
	var foundStrict, foundNullChecks bool
	configs := make(tsStrictConfigs)

	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			// Skip node_modules and hidden directories to avoid false positives
			// and keep the walk fast.
			if name == "node_modules" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		base := filepath.Base(path)
		if !strings.HasPrefix(base, "tsconfig") || !strings.HasSuffix(base, ".json") {
			return nil
		}
		isStrict, hasNullChecks := configs.load(path).strictMode()
		if isStrict {
			foundStrict = true
			foundNullChecks = foundNullChecks || hasNullChecks
		}
		return nil
	})

	return foundStrict, foundNullChecks
}

// tsStrictOptions are the compilerOptions that decide about strict mode, nil if not set.
type tsStrictOptions struct {
	Strict              *bool `json:"strict"`
	StrictNullChecks    *bool `json:"strictNullChecks"`
	NoImplicitAny       *bool `json:"noImplicitAny"`
	StrictFunctionTypes *bool `json:"strictFunctionTypes"`
}

// override applies the options of a config that comes later. Each one counts on its own.
func (o *tsStrictOptions) override(later tsStrictOptions) {
	o.Strict = cmp.Or(later.Strict, o.Strict)
	o.StrictNullChecks = cmp.Or(later.StrictNullChecks, o.StrictNullChecks)
	o.NoImplicitAny = cmp.Or(later.NoImplicitAny, o.NoImplicitAny)
	o.StrictFunctionTypes = cmp.Or(later.StrictFunctionTypes, o.StrictFunctionTypes)
}

// strictMode returns the strict mode flags. strict turns on strictNullChecks too, unless
// that option is set by itself, as in a config that turns it off for an extended one.
func (o tsStrictOptions) strictMode() (isStrict bool, hasStrictNullChecks bool) {
	if boolTrue(o.Strict) {
		return true, o.StrictNullChecks == nil || *o.StrictNullChecks
	}

	// Check individual strict flags.
	allStrict := boolTrue(o.StrictNullChecks) &&
		boolTrue(o.NoImplicitAny) &&
		boolTrue(o.StrictFunctionTypes)

	return allStrict, boolTrue(o.StrictNullChecks)
}

// tsStrictConfigs holds the options of the config files read so far, with extends applied.
type tsStrictConfigs map[string]tsStrictOptions

// load reads a config file and everything it extends. A file that is missing or broken
// sets no options.
func (c tsStrictConfigs) load(file string) tsStrictOptions {
	left := shared.MaxExtendedTSConfigs
	return c.loadWithin(&left, file)
}

// loadWithin is load for a config that may read as many files as left says.
func (c tsStrictConfigs) loadWithin(left *int, file string) tsStrictOptions {
	if loaded, seen := c[file]; seen {
		return loaded
	}
	if *left == 0 {
		return tsStrictOptions{}
	}
	*left--
	c[file] = tsStrictOptions{} // ends the recursion if configs extend each other

	var config struct {
		Extends         shared.StringOrList `json:"extends"`
		CompilerOptions tsStrictOptions     `json:"compilerOptions"`
	}
	data, _ := shared.ReadTSConfig(file)
	if err := json.Unmarshal(data, &config); err != nil {
		return c[file]
	}

	var options tsStrictOptions
	for _, reference := range config.Extends {
		options.override(c.loadWithin(left, shared.ExtendedTSConfig(filepath.Dir(file), reference)))
	}
	options.override(config.CompilerOptions)
	c[file] = options
	return options
}

// boolTrue returns true if the bool pointer is non-nil and true.
func boolTrue(b *bool) bool {
	return b != nil && *b
}

// isTSCommonNumeric returns true for commonly excluded numeric literals in TypeScript.
func isTSCommonNumeric(value string) bool {
	switch value {
	case "0", "1", "-1", "0.0", "1.0":
		return true
	}
	return false
}

// nameVerdict is the result of the naming check for one declaration.
type nameVerdict int

const (
	nameNotChecked nameVerdict = iota // neither right nor wrong
	nameConsistent
	nameInconsistent
)

// tsNamingConsistency checks the names of functions, methods, classes, interfaces and type
// aliases (see tsCheckName), but not those of generator functions and abstract classes.
// ext is the extension of the file, such as ".tsx".
//
// Returns (consistent, total) counts. Names that are not checked are in neither.
func tsNamingConsistency(root *tree_sitter.Node, content []byte, ext string) (int, int) {
	var consistent, total int
	shared.WalkTree(root, func(node *tree_sitter.Node) {
		switch tsCheckName(node, content, ext) {
		case nameConsistent:
			consistent++
			total++
		case nameInconsistent:
			total++
		}
	})
	return consistent, total
}

// tsCheckName checks the name of a declaration against the TypeScript conventions: classes,
// interfaces and type aliases in PascalCase, functions and methods in camelCase. A prefix
// of #, _ or $ does not count.
//
// Not checked are names without upper and lower case, and names that the author cannot
// choose: constructor, computed and quoted keys, and uppercase methods of an object, which
// are mostly keys of an API, such as CallExpression in a rule for ESLint.
//
// An uppercase function in a .tsx file is a React component and right. In a .ts file it is
// not checked: it is nearly always a factory, a constructor function or a decorator such as
// Injectable, and the name does not tell those from a mistake.
func tsCheckName(node *tree_sitter.Node, content []byte, ext string) nameVerdict {
	kind := node.Kind()
	isType := kind == "class_declaration" || kind == "interface_declaration" || kind == "type_alias_declaration"
	isFunction := kind == "function_declaration"
	if !isType && !isFunction && kind != "method_definition" {
		return nameNotChecked
	}

	name := tsNameWithoutPrefix(node.ChildByFieldName("name"), content)
	first, size := utf8.DecodeRuneInString(name)
	isUpper := unicode.IsUpper(first)
	switch {
	case size == len(name): // empty or a single letter
		return nameNotChecked
	case !isUpper && !unicode.IsLower(first):
		return nameNotChecked
	case name == "constructor" && !isType && !isFunction:
		return nameNotChecked
	case strings.Contains(name, "_"): // wrong in camelCase and in PascalCase
		return nameInconsistent
	case isUpper == isType:
		return nameConsistent
	case isFunction && ext == ".tsx":
		return nameConsistent
	case isFunction || (!isType && node.Parent().Kind() == "object"):
		return nameNotChecked
	}
	return nameInconsistent
}

// tsNameWithoutPrefix returns a name without its leading #, _ and $, or "" for a key that
// is computed, quoted or a number.
func tsNameWithoutPrefix(nameNode *tree_sitter.Node, content []byte) string {
	if nameNode == nil {
		return ""
	}
	switch nameNode.Kind() {
	case "identifier", "type_identifier", "property_identifier", "private_property_identifier":
		return strings.TrimLeft(shared.NodeText(nameNode, content), "#_$")
	}
	return ""
}
