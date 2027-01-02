package c3

import (
	"maps"
	"slices"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	arstypes "github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// fanoutTotal adds up how many modules of the project each module imports, over all languages.
type fanoutTotal struct {
	imports  shared.Average         // imports per module
	highest  arstypes.MetricSummary // the module with the most imports; has no average
	measured bool                   // at least one language has source files
}

// addPackages adds the packages of Go. Without a source file there is nothing to measure: a
// folder with nothing but tests is a package too, and its 0 would pass for no imports.
func (f *fanoutTotal) addPackages(pkgs []*parser.ParsedPackage, graph *shared.ImportGraph) {
	if shared.FirstGoFile(pkgs) == "" {
		return
	}
	names := make([]string, len(pkgs))
	for i, pkg := range pkgs {
		names[i] = pkg.PkgPath
	}
	f.add(names, graph)
}

// addFiles adds the files of Python or TypeScript. The average is over those that import
// other files of the project, because the graph has no others.
func (f *fanoutTotal) addFiles(graph *shared.ImportGraph, srcFileCount int) {
	if srcFileCount == 0 {
		return
	}
	f.add(slices.Sorted(maps.Keys(graph.Forward)), graph)
}

// add adds the modules of one language. Of several with the most imports, it keeps the first.
func (f *fanoutTotal) add(modules []string, graph *shared.ImportGraph) {
	f.measured = true
	f.imports.Count += len(modules)
	var highest arstypes.MetricSummary
	for _, module := range modules {
		fanout := len(graph.Forward[module])
		f.imports.Sum += fanout
		if fanout > highest.Max {
			highest.Max, highest.MaxEntity = fanout, module
		}
	}
	shared.RaiseMax(&f.highest, highest)
}

func (f *fanoutTotal) summary() arstypes.MetricSummary {
	summary := f.highest
	summary.Avg = f.imports.Value()
	return summary
}
