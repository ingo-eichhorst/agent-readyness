package output

import "github.com/ingo-eichhorst/agent-readyness/pkg/types"

// jsonMMI represents the Modularity Maturity Index in JSON output. Numbers that are not
// known are null and not 0, because 0 is the worst score.
type jsonMMI struct {
	Value         *float64         `json:"value"` // null while a criterion is missing
	Range         [2]float64       `json:"range"` // lowest and highest possible value
	WeightCovered float64          `json:"weight_covered"`
	Sections      []jsonMMISection `json:"sections"`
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
	return out
}

func buildMMICriterion(criterion types.MMICriterion) jsonMMICriterion {
	measured := criterion.Status == types.MMIMeasured
	counted := measured || criterion.Status == types.MMINotApplicable
	evidence := criterion.Evidence
	if evidence == nil {
		evidence = make([]types.EvidenceItem, 0)
	}
	return jsonMMICriterion{
		ID:       criterion.ID,
		Status:   criterion.Status,
		Raw:      knownIf(measured, criterion.Raw),
		Score:    knownIf(measured || criterion.Status == types.MMIReviewed, criterion.Score),
		Count:    knownIf(counted, criterion.Count),
		Of:       knownIf(counted, criterion.Of),
		Evidence: evidence,
	}
}

// knownIf returns value, or nil if it is not known.
func knownIf[T any](known bool, value T) *T {
	if !known {
		return nil
	}
	return &value
}
