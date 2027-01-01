package output

// IDs of the MMI that the reports treat in a special way.
const (
	mmiCycleSection = "2.2"
	mmiClassCycles  = "2.2.1"
)

// What a missing criterion needs. The names in brackets are keys of the architecture block.
const (
	needsModules    = "Modules in .arsrc.yml (architecture: modules)"
	needsLayers     = "Layers in .arsrc.yml (architecture: layers)"
	needsPatterns   = "Patterns in .arsrc.yml (architecture: patterns)"
	needsInterfaces = "Interfaces in .arsrc.yml: at least one, and one for every module or layer that others use"
	needsReview     = "Answers of reviewers in .arsrc.yml (architecture: review)"
	needsCode       = "The result of a code analysis that failed (see the warnings of the scan)"
	needsApplicable = "A score for these sections (none of their criteria applies to this code)"
)

// mmiSectionNames are short names of this tool for the sections of the index.
var mmiSectionNames = map[string]string{
	"1.1": "Modules and layers",
	"1.2": "Interfaces",
	"1.3": "Sizes and complexity",
	"2.1": "Layer order and module rules",
	"2.2": "Cycles",
	"3":   "Pattern consistency",
}

// mmiCriterionText says how a criterion is shown.
type mmiCriterionText struct {
	name   string
	format string // of the raw value; empty for the questions to reviewers
	unit   string // of the count
	needs  string // what it takes to rate the criterion
}

const (
	mmiShare = "%.1f%%"
	mmiRatio = "%.2f"
	mmiSize  = "%.0f"
)

// mmiCriteria has short names of this tool for the 22 criteria.
var mmiCriteria = map[string]mmiCriterionText{
	"1.1.1": {"Lines in a module", mmiShare, "lines", needsModules},
	"1.1.2": {"Lines in a layer", mmiShare, "lines", needsLayers},
	"1.1.3": {"Balance of module sizes", mmiRatio, "lines in the largest module", needsModules},
	"1.1.4": {"Balance of layer sizes", mmiRatio, "lines in the largest layer", needsLayers},
	"1.1.5": {"Clear responsibilities", "", "", needsReview},
	"1.1.6": {"Folders mirror the architecture", "", "", needsReview},
	"1.2.1": {"Relations past an interface", mmiShare, "relations", needsInterfaces},
	"1.2.2": {"Interfaces are visible", "", "", needsReview},
	"1.3.1": {"Lines in large classes", mmiShare, "lines", needsCode},
	"1.3.2": {"Lines in long methods", mmiShare, "lines", needsCode},
	"1.3.3": {"Classes in large packages", mmiShare, "classes", needsCode},
	"1.3.4": {"Methods with high complexity", mmiShare, "methods", needsCode},
	"2.1.1": {"Relations against the layers", mmiShare, "relations", needsLayers},
	"2.1.2": {"Relations against module rules", mmiShare, "relations", needsModules},
	"2.2.1": {"Classes in cycles", mmiShare, "classes", needsCode},
	"2.2.2": {"Packages in cycles", mmiShare, "packages", needsCode},
	"2.2.3": {"Classes in the largest cycle", mmiSize, "classes", needsCode},
	"2.2.4": {"Packages in the largest cycle", mmiSize, "packages", needsCode},
	"3.1":   {"Lines in a pattern", mmiShare, "lines", needsPatterns},
	"3.2":   {"Relations against pattern rules", mmiShare, "relations", needsPatterns},
	"3.3":   {"Patterns are visible", "", "", needsReview},
	"3.4":   {"Domain and technology separate", "", "", needsReview},
}
