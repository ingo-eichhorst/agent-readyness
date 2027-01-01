package mmi

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// minBlocks is the number of modules or layers from which their sizes can be balanced.
// The formula gives a single block 7 or 9 points for nothing.
const minBlocks = 2

// measureModel rates the criteria that compare the code with the intended architecture.
// Those of a view that the model does not describe stay missing.
func measureModel(measured map[string]types.MMICriterion, graph *types.CodeGraph, placed *placements) {
	if modules := placed.modules; modules != nil {
		measured["1.1.1"] = coverage("1.1.1", modules, graph)
		measured["1.1.3"] = balance("1.1.3", modules, graph)
		measured["2.1.2"] = ruleBreaks("2.1.2", modules, graph)
	}
	if layers := placed.layers; layers != nil {
		measured["1.1.2"] = coverage("1.1.2", layers, graph)
		measured["1.1.4"] = balance("1.1.4", layers, graph)
		measured["2.1.1"] = ruleBreaks("2.1.1", layers, graph)
	}
	if patterns := placed.patterns; patterns != nil {
		measured["3.1"] = coverage("3.1", patterns, graph)
		measured["3.2"] = ruleBreaks("3.2", patterns, graph)
	}
	measured["1.2.1"] = interfaceBypasses("1.2.1", graph, placed.modules, placed.layers)
}

// coverage rates the share of lines that belong to a block. Evidence names the largest
// files that belong to none.
func coverage(id string, placed *placement, graph *types.CodeGraph) types.MMICriterion {
	covered, outside := 0, make(map[string]int)
	for file, lines := range graph.Files {
		if _, ok := placed.blockOf[file]; ok {
			covered += lines
		} else {
			outside[file] = lines
		}
	}
	return share(id, covered, totalLines(graph), sizeEvidence(above(outside, 0), outside, "%d lines in no "+placed.kind))
}

// balance rates how even the sizes of the blocks are: (largest / smallest) / number of
// blocks. Count holds the lines of the largest block and Of those of all blocks. A block
// whose files are all for another platform or in another Go module has no known size, so it
// stays out.
func balance(id string, placed *placement, graph *types.CodeGraph) types.MMICriterion {
	total, sizes := 0, make(map[int]int)
	for file, lines := range graph.Files {
		if block, ok := placed.blockOf[file]; ok {
			sizes[block] += lines
			total += lines
		}
	}
	if len(sizes) < minBlocks || total == 0 {
		return types.MMICriterion{Status: types.MMINotApplicable}
	}
	blocks := slices.Sorted(maps.Keys(sizes)) // of several blocks with one size, the first counts
	bySize := func(a, b int) int { return cmp.Compare(sizes[a], sizes[b]) }
	largest, smallest := slices.MaxFunc(blocks, bySize), slices.MinFunc(blocks, bySize)
	evidence := []types.EvidenceItem{
		blockEvidence(placed.kind, placed.blocks[largest].name, "largest", sizes[largest]),
		blockEvidence(placed.kind, placed.blocks[smallest].name, "smallest", sizes[smallest]),
	}
	// A block of empty files counts as one line: nothing can be divided by zero.
	raw := float64(sizes[largest]) / float64(max(sizes[smallest], 1)*len(blocks))
	return rate(id, raw, sizes[largest], total, evidence)
}

// relation is a file that uses a file of another block.
type relation struct{ from, to string }

// relations lists the pairs of files across a block border, sorted by path. Files outside
// all blocks have no relations.
func (p *placement) relations(graph *types.CodeGraph) []relation {
	var found []relation
	for _, from := range slices.Sorted(maps.Keys(graph.FileDeps)) {
		source, ok := p.blockOf[from]
		if !ok {
			continue
		}
		for _, to := range graph.FileDeps[from] {
			if target, ok := p.blockOf[to]; ok && target != source {
				found = append(found, relation{from, to})
			}
		}
	}
	return found
}

// ruleBreaks rates the share of relations that break the rules of a view.
func ruleBreaks(id string, placed *placement, graph *types.CodeGraph) types.MMICriterion {
	relations := placed.relations(graph)
	var broken []relation
	for _, rel := range relations {
		if placed.brokenRule(rel) != "" {
			broken = append(broken, rel)
		}
	}
	return share(id, len(broken), len(relations), relationEvidence(broken, placed.brokenRule))
}

// brokenRule says which rule a relation breaks, or returns "". The interface of a pattern
// counts here. That of a module or layer has a criterion of its own (1.2.1).
func (p *placement) brokenRule(rel relation) string {
	source, target := p.blockOf[rel.from], p.blockOf[rel.to]
	from, to := p.blocks[source], p.blocks[target]
	switch {
	case p.ordered && target < source:
		return fmt.Sprintf("%s %q is above %q", p.kind, to.name, from.name)
	case !p.ordered && !from.uses[to.name]:
		return fmt.Sprintf("%s %q does not list %q under uses", p.kind, from.name, to.name)
	case p.kind == patternKind && to.public != nil && !p.public[rel.to]:
		return p.bypass(rel)
	}
	return ""
}

func (p *placement) bypass(rel relation) string {
	return fmt.Sprintf("the file is not in the interface of %s %q", p.kind, p.blocks[p.blockOf[rel.to]].name)
}

// interfaceBypasses rates the share of relations that go past the interface of a module or
// layer. A view takes part as soon as one of its blocks has an interface. Then every block
// that others use needs one. Otherwise the criterion is missing, because the known part
// must not pass for the whole, and the evidence names the blocks without an interface.
func interfaceBypasses(id string, graph *types.CodeGraph, views ...*placement) types.MMICriterion {
	all := make(map[relation]bool) // a pair of files counts once, also if it is in both views
	bypasses, unknown := make(map[relation]string), make(map[relation]string)
	takesPart := false
	for _, placed := range views {
		if placed == nil || !slices.ContainsFunc(placed.blocks, func(b block) bool { return b.public != nil }) {
			continue
		}
		takesPart = true
		reported := make(map[int]bool)
		for _, rel := range placed.relations(graph) {
			all[rel] = true
			target := placed.blockOf[rel.to]
			switch {
			case placed.blocks[target].public == nil && !reported[target]:
				reported[target] = true
				unknown[rel] = fmt.Sprintf("%s %q has no interface", placed.kind, placed.blocks[target].name)
			case placed.blocks[target].public != nil && !placed.public[rel.to] && bypasses[rel] == "":
				bypasses[rel] = placed.bypass(rel)
			}
		}
	}
	if !takesPart || len(unknown) > 0 {
		return types.MMICriterion{Status: types.MMIMissing, Evidence: describedRelations(unknown)}
	}
	return share(id, len(bypasses), len(all), describedRelations(bypasses))
}

// describedRelations lists the relations that have a description, sorted by path.
func describedRelations(descriptions map[relation]string) []types.EvidenceItem {
	sorted := slices.SortedFunc(maps.Keys(descriptions), func(a, b relation) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	return relationEvidence(sorted, func(rel relation) string { return descriptions[rel] })
}

// splitCycles separates the cycles that the reviewers accept from those that count. A
// cycle is accepted if ignore_cycles covers all files of all its members. One that reaches
// further counts in full.
func (p *placements) splitCycles(cycles [][]string, filesOf func(member string) []string) (counted, accepted [][]string) {
	counts := func(file string) bool { return !p.accepted[file] }
	for _, cycle := range cycles {
		if slices.ContainsFunc(cycle, func(member string) bool { return slices.ContainsFunc(filesOf(member), counts) }) {
			counted = append(counted, cycle)
		} else {
			accepted = append(accepted, cycle)
		}
	}
	return counted, accepted
}
