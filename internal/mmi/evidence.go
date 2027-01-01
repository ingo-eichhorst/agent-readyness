package mmi

import (
	"fmt"
	"path"
	"strings"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Limits for the evidence. Count and Of of a criterion hold the full numbers.
const (
	evidenceItems      = 5  // worst offenders listed for a criterion
	cycleMembersListed = 10 // members named of one cycle
)

// sizeEvidence lists the largest files or folders. format describes the size.
func sizeEvidence(names []string, sizes map[string]int, format string) []types.EvidenceItem {
	var evidence []types.EvidenceItem
	for _, name := range names[:min(len(names), evidenceItems)] {
		evidence = append(evidence, types.EvidenceItem{
			FilePath:    name,
			Value:       float64(sizes[name]),
			Description: fmt.Sprintf(format, sizes[name]),
		})
	}
	return evidence
}

// functionEvidence lists the first functions with the value that describe returns.
func functionEvidence(functions []types.FunctionMetric, describe func(types.FunctionMetric) (int, string)) []types.EvidenceItem {
	var evidence []types.EvidenceItem
	for _, function := range functions[:min(len(functions), evidenceItems)] {
		value, description := describe(function)
		evidence = append(evidence, types.EvidenceItem{
			FilePath:    function.File,
			Line:        function.Line,
			Value:       float64(value),
			Description: description,
		})
	}
	return evidence
}

// cycleEvidence lists the largest cycles and names the first members of each.
func cycleEvidence(cycles [][]string, unit string, fileOf map[string]string) []types.EvidenceItem {
	var evidence []types.EvidenceItem
	for _, cycle := range cycles[:min(len(cycles), evidenceItems)] {
		var names []string
		for _, member := range cycle[:min(len(cycle), cycleMembersListed)] {
			names = append(names, shortName(member, fileOf))
		}
		description := fmt.Sprintf("%d %s depend on each other: %s", len(cycle), unit, strings.Join(names, ", "))
		if more := len(cycle) - len(names); more > 0 {
			description += fmt.Sprintf(" and %d more", more)
		}
		evidence = append(evidence, types.EvidenceItem{
			FilePath:    fileOf[cycle[0]],
			Value:       float64(len(cycle)),
			Description: description,
		})
	}
	return evidence
}

// memberEvidence lists the first members of a cycle.
func memberEvidence(cycle []string, fileOf map[string]string) []types.EvidenceItem {
	var evidence []types.EvidenceItem
	for _, member := range cycle[:min(len(cycle), cycleMembersListed)] {
		evidence = append(evidence, types.EvidenceItem{
			FilePath:    fileOf[member],
			Value:       float64(len(cycle)),
			Description: fmt.Sprintf("%s is in the largest cycle", shortName(member, fileOf)),
		})
	}
	return evidence
}

// shortName returns the name of a node for people. Files and folders keep their path.
// Go types lose the front of the import path: example.com/app/store.Item is store.Item.
func shortName(node string, fileOf map[string]string) string {
	if fileOf[node] == node {
		return node
	}
	return path.Base(node)
}

// relationEvidence lists the first relations, each with what describe says about the use.
func relationEvidence(relations []relation, describe func(relation) string) []types.EvidenceItem {
	var evidence []types.EvidenceItem
	for _, rel := range relations[:min(len(relations), evidenceItems)] {
		evidence = append(evidence, types.EvidenceItem{
			FilePath:    rel.from,
			Value:       1,
			Description: fmt.Sprintf("uses %s: %s", rel.to, describe(rel)),
		})
	}
	return evidence
}

// blockEvidence names a block and its size. A block has no path of its own.
func blockEvidence(kind, name, what string, lines int) types.EvidenceItem {
	return types.EvidenceItem{
		Value:       float64(lines),
		Description: fmt.Sprintf("%s %q is the %s with %d lines", kind, name, what, lines),
	}
}
