package output

import "github.com/ingo-eichhorst/agent-readyness/pkg/types"

// jsonMMI represents the Modularity Maturity Index in JSON output. Numbers that are not
// known are null and not 0, because 0 is the worst score.
type jsonMMI struct {
	Value         *float64         `json:"value"` // null while a criterion is missing
	Range         [2]float64       `json:"range"` // lowest and highest possible value
	WeightCovered float64          `json:"weight_covered"`
	Sections      []jsonMMISection `json:"sections"`

	// Only with an architecture block that has an ignore_cycles list or answers
	IgnoredCycles *jsonMMIIgnoredCycles `json:"ignored_cycles,omitempty"`
	Review        *jsonMMIReview        `json:"review,omitempty"`
}

// jsonMMIIgnoredCycles represents the cycles that the reviewers accept. Classes and
// packages are numbers of cycles.
type jsonMMIIgnoredCycles struct {
	Patterns []string             `json:"patterns"`
	Classes  int                  `json:"classes"`
	Packages int                  `json:"packages"`
	Evidence []types.EvidenceItem `json:"evidence"`
}

// jsonMMIReview says who answered the reviewed criteria and when.
type jsonMMIReview struct {
	ReviewedBy []string `json:"reviewed_by"`
	ReviewedAt *string  `json:"reviewed_at"` // null if unknown
}

// jsonMMISection represents one weighted group of criteria.
type jsonMMISection struct {
	ID       string             `json:"id"`
	Weight   float64            `json:"weight"`
	Score    *float64           `json:"score"` // null while a criterion is missing
	Criteria []jsonMMICriterion `json:"criteria"`
}

// jsonMMICriterion represents one of the 22 criteria. Only a measured criterion has a raw
// value, and only a measured or reviewed one a score. One that is not applicable still has
// count and of, which show that there was nothing to rate.
type jsonMMICriterion struct {
	ID       string               `json:"id"`
	Status   types.MMIStatus      `json:"status"`
	Raw      *float64             `json:"raw"`
	Score    *float64             `json:"score"`
	Count    *int                 `json:"count"`
	Of       *int                 `json:"of"`
	Evidence []types.EvidenceItem `json:"evidence"`
}

// buildMMI converts the MMI for JSON output. It returns nil only without a report.
func buildMMI(report *types.MMIReport) *jsonMMI {
	if report == nil {
		return nil
	}
	out := &jsonMMI{
		Value:         knownIf(report.Complete, report.Low),
		Range:         [2]float64{report.Low, report.High},
		WeightCovered: report.WeightCovered,
		Sections:      make([]jsonMMISection, 0, len(report.Sections)),
	}
	for _, section := range report.Sections {
		criteria := make([]jsonMMICriterion, 0, len(section.Criteria))
		for _, criterion := range section.Criteria {
			criteria = append(criteria, buildMMICriterion(criterion))
		}
		out.Sections = append(out.Sections, jsonMMISection{
			ID:       section.ID,
			Weight:   section.Weight,
			Score:    knownIf(section.Complete, section.Low),
			Criteria: criteria,
		})
	}
	if ignored := report.IgnoredCycles; ignored != nil {
		out.IgnoredCycles = &jsonMMIIgnoredCycles{
			Patterns: listOf(ignored.Patterns),
			Classes:  ignored.Classes,
			Packages: ignored.Packages,
			Evidence: listOf(ignored.Evidence),
		}
	}
	if review := report.Review; review != nil {
		out.Review = &jsonMMIReview{
			ReviewedBy: listOf(review.By),
			ReviewedAt: knownIf(review.At != "", review.At),
		}
	}
	return out
}

func buildMMICriterion(criterion types.MMICriterion) jsonMMICriterion {
	measured := criterion.Status == types.MMIMeasured
	counted := measured || criterion.Status == types.MMINotApplicable
	return jsonMMICriterion{
		ID:       criterion.ID,
		Status:   criterion.Status,
		Raw:      knownIf(measured, criterion.Raw),
		Score:    knownIf(measured || criterion.Status == types.MMIReviewed, criterion.Score),
		Count:    knownIf(counted, criterion.Count),
		Of:       knownIf(counted, criterion.Of),
		Evidence: listOf(criterion.Evidence),
	}
}

// listOf returns an empty list for nil, which would be null in JSON.
func listOf[T any](items []T) []T {
	if items == nil {
		return make([]T, 0)
	}
	return items
}

// knownIf returns value, or nil if it is not known.
func knownIf[T any](known bool, value T) *T {
	if !known {
		return nil
	}
	return &value
}
