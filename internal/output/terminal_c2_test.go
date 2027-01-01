package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// A metric that is not measured is no 0: that would read as the worst value.
func TestRenderC2_NotAvailable(t *testing.T) {
	render := func(unavailable map[string]bool) string {
		lang := &types.C2LanguageMetrics{NamingConsistency: 0, NullSafety: 0, LOC: 10, Unavailable: unavailable}
		var buf bytes.Buffer
		renderC2(&buf, &types.AnalysisResult{Metrics: map[string]types.CategoryMetrics{"c2": &types.C2Metrics{
			PerLanguage: map[types.Language]*types.C2LanguageMetrics{types.LangPython: lang},
			Aggregate:   lang,
		}}}, true)
		return buf.String()
	}

	tests := []struct {
		name        string
		unavailable map[string]bool
		want        []string
	}{
		{"measured", nil, []string{"Naming consistency:  0.0%", "Null safety:         0%", "naming=0%", "null=0%"}},
		{"not measured", map[string]bool{"naming_consistency": true, "null_safety": true},
			[]string{"Naming consistency:  n/a", "Null safety:         n/a", "naming=n/a", "null=n/a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(tt.unavailable)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in\n%s", want, got)
				}
			}
		})
	}
}
