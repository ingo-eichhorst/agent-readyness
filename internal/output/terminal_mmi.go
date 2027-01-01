package output

import (
	"fmt"
	"io"

	"github.com/fatih/color"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// RenderMMI prints the Modularity Maturity Index: the value or the range, the sections with
// their criteria, and what is missing for a single value. Evidence needs verbose, except
// for a missing criterion, where it says what is missing. It prints nothing without a report.
func RenderMMI(w io.Writer, report *types.MMIReport, verbose bool) {
	view := buildMMIView(report)
	if view == nil {
		return
	}
	bold := color.New(color.Bold)

	fmt.Fprintln(w)
	bold.Fprint(w, "Architecture (MMI): ")
	mmiColor(view.Class, color.Bold).Fprint(w, view.Score)
	if view.Basis != "" {
		bold.Fprintf(w, ", %s", view.Basis)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "────────────────────────────────────────")
	fmt.Fprintln(w, "  Not part of the composite score. Criteria, weights and limits by Carola Lilienthal.")

	for _, section := range view.Sections {
		renderMMISection(w, section, verbose)
	}
	if len(view.Missing) > 0 {
		fmt.Fprintln(w)
		bold.Fprintln(w, "  Missing for a single value:")
		for _, gap := range view.Missing {
			fmt.Fprintf(w, "    %s\n", gap.Needs)
			for _, criterion := range gap.Criteria {
				fmt.Fprintf(w, "      %s\n", criterion)
			}
			renderMMIEvidence(w, gap.Evidence)
		}
	}
	if view.Accepted != nil || view.Review != "" {
		fmt.Fprintln(w)
	}
	if view.Accepted != nil {
		fmt.Fprintf(w, "  Accepted cycles: %s\n", view.Accepted.Summary)
		if verbose {
			renderMMIEvidence(w, view.Accepted.Evidence)
		}
	}
	if view.Review != "" {
		fmt.Fprintf(w, "  Review: %s\n", view.Review)
	}
}

func renderMMISection(w io.Writer, section mmiSectionView, verbose bool) {
	fmt.Fprintln(w)
	label := fmt.Sprintf("%s %s (%s)", section.ID, section.Name, section.Weight)
	fmt.Fprintf(w, "  %-46s ", label)
	mmiColor(section.Class).Fprint(w, section.Score)
	if section.Note != "" {
		fmt.Fprintf(w, ", %s", section.Note)
	}
	fmt.Fprintln(w)

	for _, criterion := range section.Criteria {
		fmt.Fprintf(w, "    %-5s %-32s %8s", criterion.ID, criterion.Name, criterion.Value)
		if criterion.Points != "" {
			fmt.Fprint(w, "  ->  ")
			mmiColor(criterion.Class).Fprintf(w, "%2s", criterion.Points)
		}
		if criterion.Count != "" {
			fmt.Fprintf(w, "   %s", criterion.Count)
		}
		fmt.Fprintln(w)
		if verbose {
			renderMMIEvidence(w, criterion.Evidence)
		}
	}
}

func renderMMIEvidence(w io.Writer, evidence []mmiEvidenceView) {
	for _, item := range evidence {
		if item.Place == "" {
			fmt.Fprintf(w, "          - %s\n", item.Description)
			continue
		}
		fmt.Fprintf(w, "          - %s  %s\n", item.Place, item.Description)
	}
}

// mmiColor returns the color of a class of mmiClass. Without a class the text has none.
func mmiColor(class string, more ...color.Attribute) *color.Color {
	colored := color.New(more...)
	switch class {
	case "ready":
		colored.Add(color.FgGreen)
	case "assisted":
		colored.Add(color.FgYellow)
	case "limited":
		colored.Add(color.FgRed)
	}
	return colored
}
