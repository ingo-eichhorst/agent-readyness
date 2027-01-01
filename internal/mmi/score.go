// Package mmi calculates the Modularity Maturity Index (MMI): a score from 0 to 10
// for how well a codebase can be understood and changed. It rates modularity (45%),
// hierarchy (30%) and pattern consistency (25%) with 22 criteria.
//
// The index, its criteria, weights and limits are the work of Carola Lilienthal:
//   - Langlebige Softwarearchitekturen, 4th edition, dpunkt.verlag, 2024, chapter 11.
//   - "Improve Your Architecture with the Modularity Maturity Index", chapter 4 in
//     Software Architecture Metrics, O'Reilly, 2022.
//
// The MMI is separate from the composite score and does not use package scoring: that
// package draws lines between breakpoints, while the MMI is a step table.
package mmi

// maxScore is the best score of a criterion, a section and the whole index.
const maxScore = 10

// Steps holds the ten limits for scores 1 to 10. A raw value earns one point
// per limit it passes. Limits are strict: a value equal to a limit does not pass.
type Steps struct {
	Limits     [maxScore]float64
	HigherWins bool
}

// Score returns 0 to 10. It must not interpolate: the published table is a step function.
//
// A share of nothing (0 divided by 0) is NaN, which passes no limit and scores 0.
// Callers must report such a criterion as NotApplicable instead.
func (s Steps) Score(raw float64) float64 {
	passed := 0
	for _, limit := range s.Limits {
		if (s.HigherWins && raw > limit) || (!s.HigherWins && raw < limit) {
			passed++
		}
	}
	return float64(passed)
}

// Limits that more than one criterion uses.
var (
	largeUnits = [maxScore]float64{23, 18, 13.5, 10.5, 8, 6, 4.75, 3.5, 2.75, 2}
	violations = [maxScore]float64{6.5, 4, 2.5, 1.5, 1, 0.65, 0.4, 0.25, 0.15, 0.1}
)

// Table maps the 17 criteria that can be measured to their steps. It is read-only.
// Raw values are percentages, except for the size ratios (1.1.3, 1.1.4) and the
// cycle sizes (2.2.3, 2.2.4). Source: Lilienthal 2024, table 11-1.
var Table = map[string]Steps{
	// Modularity
	"1.1.1": {[maxScore]float64{54, 58, 62, 66, 70, 74, 78, 82, 86, 90}, true},           // lines in a domain module
	"1.1.2": {[maxScore]float64{75, 77.5, 80, 82.5, 85, 87.5, 90, 92.5, 95, 97.5}, true}, // lines in a technical layer
	"1.1.3": {[maxScore]float64{7.5, 5, 3.5, 2.5, 2, 1.5, 1.1, 0.85, 0.65, 0.5}, false},  // module sizes: (largest / smallest) / count
	"1.1.4": {[maxScore]float64{16.5, 11, 7.5, 5, 3.5, 2.5, 2, 1.5, 1.1, 0.85}, false},   // layer sizes: (largest / smallest) / count
	"1.2.1": {violations, false},                                                         // relations that bypass an interface
	"1.3.1": {largeUnits, false},                                                         // lines in large classes
	"1.3.2": {largeUnits, false},                                                         // lines in long methods
	"1.3.3": {largeUnits, false},                                                         // classes in large packages
	"1.3.4": {[maxScore]float64{3.6, 2.6, 1.9, 1.4, 1, 0.75, 0.5, 0.4, 0.3, 0.2}, false}, // methods with high complexity
	// Hierarchy
	"2.1.1": {violations, false},                                                           // relations against the order of the layers
	"2.1.2": {[maxScore]float64{14, 9.6, 6.5, 4.5, 3.2, 2.25, 1.5, 1.1, 0.75, 0.5}, false}, // relations against the rules between modules
	"2.2.1": {[maxScore]float64{25, 22.5, 20, 17.5, 15, 12.5, 10, 7.5, 5, 2.5}, false},     // classes in cycles
	"2.2.2": {[maxScore]float64{50, 45, 40, 35, 30, 25, 20, 15, 10, 5}, false},             // packages in cycles
	"2.2.3": {[maxScore]float64{106, 82, 62, 48, 37, 29, 22, 17, 13, 10}, false},           // classes per cycle
	"2.2.4": {[maxScore]float64{37, 30, 24, 19, 15, 12, 10, 8, 6, 5}, false},               // packages per cycle
	// Pattern consistency
	"3.1": {[maxScore]float64{54.5, 59, 63.5, 68, 72.5, 77, 81.5, 86, 90.5, 95}, true}, // lines in a named pattern
	"3.2": {[maxScore]float64{7.5, 5, 3.5, 2.5, 2, 1.5, 1.1, 0.85, 0.65, 0.5}, false},  // relations against the rules between patterns
}

// Rating is a reviewer's answer for the five criteria a tool cannot measure:
// 1.1.5, 1.1.6, 1.2.2, 3.3 and 3.4. It is read-only.
var Rating = map[string]float64{"no": 0, "partial": 5, "yes": maxScore}

// Section is one weighted group of criteria. The weights add up to 1.
type Section struct {
	ID       string
	Weight   float64
	Criteria []string
}

// Sections lists all 22 criteria in the order of the book. It is read-only.
var Sections = []Section{
	{"1.1", 0.25, []string{"1.1.1", "1.1.2", "1.1.3", "1.1.4", "1.1.5", "1.1.6"}},
	{"1.2", 0.10, []string{"1.2.1", "1.2.2"}},
	{"1.3", 0.10, []string{"1.3.1", "1.3.2", "1.3.3", "1.3.4"}},
	{"2.1", 0.15, []string{"2.1.1", "2.1.2"}},
	{"2.2", 0.15, []string{"2.2.1", "2.2.2", "2.2.3", "2.2.4"}},
	{"3", 0.25, []string{"3.1", "3.2", "3.3", "3.4"}},
}

// Status says whether a criterion has a score. The zero value is Missing, so a
// criterion that nobody reports widens the range and is never skipped silently.
type Status int

const (
	Missing       Status = iota // nobody measured or answered it yet
	Scored                      // measured or reviewed
	NotApplicable               // leaves the average of its section
)

// Result is the outcome of one criterion. Score counts only when Status is Scored.
type Result struct {
	Status Status
	Score  float64
}

// Index is the outcome of the evaluation. Low and High bound the MMI while criteria
// are missing. Low == High only when every applicable criterion has a score.
type Index struct {
	Low, High     float64
	WeightCovered float64        // weight of the sections with a known average, 0 to 1
	Complete      bool           // true when Low is the MMI, false when there is only a range
	Sections      []SectionScore // one for each entry of Sections, in the same order
}

// SectionScore is the average of one section. Low and High bound it in the same way.
type SectionScore struct {
	Low, High float64
	Complete  bool // true when Low is the average
}

// Evaluate averages the scores of each section and adds up the weighted sections.
// Results are keyed by criterion ID. A missing criterion counts as 0 in Low and as
// 10 in High. So does a section where nothing applies.
func Evaluate(results map[string]Result) Index {
	idx := Index{Complete: true}
	for _, section := range Sections {
		sum, missing, count := tally(section, results)
		score := SectionScore{
			Low:      sum / count,
			High:     (sum + maxScore*missing) / count,
			Complete: missing == 0,
		}
		idx.Sections = append(idx.Sections, score)

		// Weighting the sum before the division keeps a perfect system at exactly 10.
		idx.Low += section.Weight * sum / count
		idx.High += section.Weight * (sum + maxScore*missing) / count
		if !score.Complete {
			idx.Complete = false
			continue
		}
		idx.WeightCovered += section.Weight
	}
	return idx
}

// tally adds up the scores of a section and counts its criteria: those without a score
// and all that apply.
func tally(section Section, results map[string]Result) (sum, missing, applicable float64) {
	for _, id := range section.Criteria {
		switch result := results[id]; result.Status {
		case Scored:
			sum += result.Score
			applicable++
		case Missing:
			missing++
			applicable++
		}
	}
	if applicable == 0 {
		// The book has no rule for dropping a whole section: treat it as unknown.
		return 0, 1, 1
	}
	return sum, missing, applicable
}
