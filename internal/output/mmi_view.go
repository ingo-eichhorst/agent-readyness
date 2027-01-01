package output

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// Bands of the MMI: from the first one on there is little technical debt, from the second
// one on refactoring is needed, and below it replacing the system becomes an option. The
// book gives them for the whole index. The colors of sections and criteria use them too,
// as a help to find the weak ones.
const (
	mmiGoodMin = 8.0
	mmiFairMin = 4.0
)

// Limits for text from the scanned repository.
const (
	mmiListLimit = 10   // reviewers or path patterns that are shown
	mmiTextLimit = 1000 // characters of one text, enough for the ten members of a cycle
)

// mmiView holds what the terminal and the HTML report show of the MMI, so that both say
// the same. Text from the scanned repository is not trusted: it has gone through
// printableText, but the HTML template still has to escape it.
type mmiView struct {
	Score    string // "6.3 / 10" or "between 3.9 and 8.2"
	Class    string // color class of a single value; empty for a range
	Basis    string // what the score rests on; can be empty
	Sections []mmiSectionView
	Missing  []mmiGap
	Accepted *mmiAcceptedView // nil without an ignore_cycles list
	Review   string           // who answered and when; empty if nobody did
	Sources  []citation
}

// mmiSectionView is one weighted group of criteria. It lists those that are not missing.
type mmiSectionView struct {
	ID, Name string
	Weight   string
	Score    string
	Class    string // empty without a score
	Note     string // says if accepted cycles are left out
	Criteria []mmiCriterionView
}

// mmiCriterionView is a criterion that is measured, reviewed or not applicable.
type mmiCriterionView struct {
	ID, Name string
	Value    string // "57.8%", "reviewed" or "n/a"
	Points   string // empty if not applicable
	Class    string
	Count    string // "4 of 4 relations", or why there is no value
	Evidence []mmiEvidenceView
}

// mmiGap names the criteria that are missing for one reason.
type mmiGap struct {
	Needs    string
	Criteria []string
	Evidence []mmiEvidenceView
}

// mmiAcceptedView is about the cycles that the reviewers accept.
type mmiAcceptedView struct {
	Summary  string
	Evidence []mmiEvidenceView
}

type mmiEvidenceView struct {
	Place       string // "pkg/a.go:12"; empty if the evidence has no file
	Description string
}

// buildMMIView returns nil without a report.
func buildMMIView(report *types.MMIReport) *mmiView {
	if report == nil {
		return nil
	}
	leftOut := leftOutCycles(report.IgnoredCycles)
	view := &mmiView{
		Score:    mmiRange(report.Low, report.High),
		Basis:    fmt.Sprintf("%.0f%% of the weight measured", report.WeightCovered*weightToPercent),
		Missing:  findMMIGaps(report),
		Accepted: viewAcceptedCycles(report.IgnoredCycles),
		Review:   describeReview(report),
		Sources:  filterCitationsByCategory(researchCitations, mmiCitations),
	}
	if report.Complete {
		view.Score, view.Class, view.Basis = mmiValue(report.Low), mmiClass(report.Low), leftOut
	} else if leftOut != "" {
		view.Basis += ", " + leftOut
	}
	for _, section := range report.Sections {
		sectionView := viewMMISection(section)
		if section.ID == mmiCycleSection {
			sectionView.Note = leftOut
		}
		view.Sections = append(view.Sections, sectionView)
	}
	return view
}

func viewMMISection(section types.MMISection) mmiSectionView {
	view := mmiSectionView{
		ID:     section.ID,
		Name:   mmiSectionNames[section.ID],
		Weight: fmt.Sprintf("%.0f%%", section.Weight*weightToPercent),
		Score:  "missing", // better than a range from 0 to 10, which says nothing
	}
	scored := false
	for _, criterion := range section.Criteria {
		if criterion.Status == types.MMIMissing {
			continue
		}
		scored = scored || criterion.Status != types.MMINotApplicable
		view.Criteria = append(view.Criteria, viewMMICriterion(criterion))
	}
	if section.Complete {
		view.Score, view.Class = mmiValue(section.Low), mmiClass(section.Low)
	} else if scored {
		view.Score = mmiRange(section.Low, section.High)
	}
	return view
}

func viewMMICriterion(criterion types.MMICriterion) mmiCriterionView {
	text := mmiCriteria[criterion.ID]
	view := mmiCriterionView{ID: criterion.ID, Name: text.name, Evidence: viewMMIEvidence(criterion.Evidence)}
	switch criterion.Status {
	case types.MMIMeasured:
		view.Value = fmt.Sprintf(text.format, criterion.Raw)
		view.Count = fmt.Sprintf("%d of %d %s", criterion.Count, criterion.Of, text.unit)
	case types.MMIReviewed:
		view.Value = "reviewed"
	default:
		view.Value, view.Count = "n/a", "does not apply to this code"
		return view
	}
	view.Points, view.Class = fmt.Sprintf("%.0f", criterion.Score), mmiClass(criterion.Score)
	return view
}

// findMMIGaps groups the missing criteria by what they need, in the order of the index.
func findMMIGaps(report *types.MMIReport) []mmiGap {
	unread := codeUnread(report)
	var gaps []mmiGap
	add := func(needs, criterion string, evidence []types.EvidenceItem) {
		i := 0
		for i < len(gaps) && gaps[i].Needs != needs {
			i++
		}
		if i == len(gaps) {
			gaps = append(gaps, mmiGap{Needs: needs})
		}
		gaps[i].Criteria = append(gaps[i].Criteria, criterion)
		gaps[i].Evidence = append(gaps[i].Evidence, viewMMIEvidence(evidence)...)
	}
	for _, section := range report.Sections {
		applicable := false
		for _, criterion := range section.Criteria {
			applicable = applicable || criterion.Status != types.MMINotApplicable
			if criterion.Status != types.MMIMissing {
				continue
			}
			text := mmiCriteria[criterion.ID]
			needs := text.needs
			if unread && needs != needsReview {
				needs = needsCode // the model may be there, but there is nothing to compare it with
			}
			add(needs, criterion.ID+" "+text.name, criterion.Evidence)
		}
		if !section.Complete && !applicable {
			add(needsApplicable, section.ID+" "+mmiSectionNames[section.ID], nil)
		}
	}
	return gaps
}

// codeUnread says whether the code graph is missing. Class cycles need nothing else.
func codeUnread(report *types.MMIReport) bool {
	for _, section := range report.Sections {
		for _, criterion := range section.Criteria {
			if criterion.ID == mmiClassCycles {
				return criterion.Status == types.MMIMissing
			}
		}
	}
	return true
}

// leftOutCycles returns "" if the score does not rest on accepted cycles.
func leftOutCycles(ignored *types.MMIIgnoredCycles) string {
	if ignored == nil || ignored.Classes+ignored.Packages == 0 {
		return ""
	}
	return countOf(ignored.Classes+ignored.Packages, "accepted cycle") + " left out"
}

func viewAcceptedCycles(ignored *types.MMIIgnoredCycles) *mmiAcceptedView {
	if ignored == nil {
		return nil
	}
	return &mmiAcceptedView{
		Summary: fmt.Sprintf("%s and %s left out by ignore_cycles (%s)", countOf(ignored.Classes, "class cycle"),
			countOf(ignored.Packages, "package cycle"), listSome(ignored.Patterns)),
		Evidence: viewMMIEvidence(ignored.Evidence),
	}
}

// describeReview says how many of the five questions have an answer, from whom and when.
func describeReview(report *types.MMIReport) string {
	if report.Review == nil {
		return ""
	}
	answers, questions := 0, 0
	for _, section := range report.Sections {
		for _, criterion := range section.Criteria {
			if mmiCriteria[criterion.ID].needs == needsReview {
				questions++
			}
			if criterion.Status == types.MMIReviewed {
				answers++
			}
		}
	}
	by, at := listSome(report.Review.By), printableText(report.Review.At)
	if by == "" {
		by = "unnamed reviewers"
	}
	if at == "" {
		at = "an unknown date"
	}
	return fmt.Sprintf("%d of %d questions answered by %s on %s", answers, questions, by, at)
}

func viewMMIEvidence(items []types.EvidenceItem) []mmiEvidenceView {
	views := make([]mmiEvidenceView, 0, len(items))
	for _, item := range items {
		place := printableText(item.FilePath)
		if item.Line > 0 {
			place = fmt.Sprintf("%s:%d", place, item.Line)
		}
		views = append(views, mmiEvidenceView{Place: place, Description: printableText(item.Description)})
	}
	return views
}

// printableText replaces everything that is not a visible character or a space. In a
// terminal such a character could move the cursor, hide text or fake a line. In both
// reports it could turn the direction of the text around. Several spaces become one,
// because they could push the rest to the start of the next line, and a long text is cut.
func printableText(text string) string {
	visible := strings.Map(func(char rune) rune {
		if unicode.IsPrint(char) {
			return char
		}
		return unicode.ReplacementChar
	}, text)
	visible = strings.Join(strings.Fields(visible), " ")
	if chars := []rune(visible); len(chars) > mmiTextLimit {
		return string(chars[:mmiTextLimit]) + "..."
	}
	return visible
}

// listSome joins the first items that are not blank and says how many more there are.
func listSome(items []string) string {
	var shown []string
	more := 0
	for _, item := range items {
		switch text := printableText(item); {
		case text == "":
		case len(shown) == mmiListLimit:
			more++
		default:
			shown = append(shown, text)
		}
	}
	list := strings.Join(shown, ", ")
	if more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return list
}

// countOf returns "1 cycle" or "2 cycles".
func countOf(count int, unit string) string {
	if count != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", count, unit)
}

func mmiValue(score float64) string {
	return fmt.Sprintf("%.1f / 10", score)
}

func mmiRange(low, high float64) string {
	return fmt.Sprintf("between %.1f and %.1f", low, high)
}

// mmiClass returns the name of a color class of the HTML report. It goes by the score as it
// is shown, with one decimal, so that 7.96 is not an 8.0 in the color of a 7.
func mmiClass(score float64) string {
	score, _ = strconv.ParseFloat(fmt.Sprintf("%.1f", score), 64)
	switch {
	case score >= mmiGoodMin:
		return "ready"
	case score >= mmiFairMin:
		return "assisted"
	default:
		return "limited"
	}
}
