package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

func TestRenderC6_OnlyTypeDefinitionTests(t *testing.T) {
	var buf bytes.Buffer
	renderC6(&buf, &types.AnalysisResult{
		Metrics: map[string]types.CategoryMetrics{"c6": &types.C6Metrics{
			TestFileCount:               1,
			TypeDefinitionTestFileCount: 1,
			SourceFileCount:             1,
			CoveragePercent:             -1,
		}},
	}, false)

	for _, want := range []string{
		"Test isolation:      n/a (only type-definition tests)",
		"Assertion density:   n/a (only type-definition tests)",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output does not contain %q:\n%s", want, buf.String())
		}
	}
}
