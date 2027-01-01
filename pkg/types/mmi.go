package types

// MMIReport is the outcome of the Modularity Maturity Index (MMI), a score from 0 to
// 10 for the architecture. It is separate from ScoredResult and does not count towards
// the composite score.
type MMIReport struct {
	Low, High     float64 // bounds of the MMI; equal when Complete
	WeightCovered float64 // weight of the complete sections, 0 to 1
	Complete      bool    // true when Low is the MMI, false when there is only a range
	Sections      []MMISection
	IgnoredCycles *MMIIgnoredCycles // nil without an ignore_cycles list
	Review        *MMIReview        // nil if no reviewer answered
}

// MMIIgnoredCycles says which cycles the reviewers accept, so that they do not disappear
// from the result without a trace.
type MMIIgnoredCycles struct {
	Patterns []string       // the ignore_cycles list of .arsrc.yml
	Classes  int            // class cycles left out of 2.2.1 and 2.2.3
	Packages int            // package cycles left out of 2.2.2 and 2.2.4
	Evidence []EvidenceItem // the largest of them
}

// MMIReview says who answered the criteria that a tool cannot measure.
type MMIReview struct {
	By []string
	At string // date such as 2026-12-30; empty if .arsrc.yml has none
}

// MMISection is one weighted group of criteria.
type MMISection struct {
	ID       string
	Weight   float64
	Low      float64 // average if every missing criterion scored 0
	High     float64 // average if every missing criterion scored 10
	Complete bool    // true when Low is the score of the section
	Criteria []MMICriterion
}

// MMIStatus says where the score of a criterion comes from, or why there is none.
type MMIStatus string

const (
	MMIMeasured      MMIStatus = "measured"       // calculated from the code
	MMIReviewed      MMIStatus = "reviewed"       // answered by a reviewer
	MMINotApplicable MMIStatus = "not_applicable" // nothing to rate; leaves the average of its section
	MMIMissing       MMIStatus = "missing"        // nobody measured or answered it yet
)

// MMICriterion is the outcome of one of the 22 criteria.
type MMICriterion struct {
	ID       string
	Status   MMIStatus
	Raw      float64        // percentage, size ratio or cycle size; only when measured
	Score    float64        // 0 to 10; only when measured or reviewed
	Count    int            // the part that Raw is about, e.g. lines in large classes
	Of       int            // the whole, e.g. all lines; 0 when not applicable
	Evidence []EvidenceItem // the worst offenders
}
