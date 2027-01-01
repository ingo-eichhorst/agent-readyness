package pipeline

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// warningAnalyzer returns a result together with a warning about it.
type warningAnalyzer struct{}

func (w *warningAnalyzer) Name() string { return "warning-test" }

func (w *warningAnalyzer) Analyze(_ []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	return &types.AnalysisResult{
		Name:     "warning-test",
		Metrics:  make(map[string]types.CategoryMetrics),
		Warnings: []string{"only half was read"},
	}, nil
}

// A warning about a result goes to the status writer. The result still counts, and with
// --json the report does not change.
func TestRun_AnalyzerWarnings(t *testing.T) {
	root, err := filepath.Abs("../../testdata/valid-go-project")
	if err != nil {
		t.Fatal(err)
	}

	var stdout, status bytes.Buffer
	p := New(&stdout, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetStatusWriter(&status)
	p.analyzers = []analyzerIface{&warningAnalyzer{}}

	if err := p.Run(root); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if want := "Warning: warning-test: only half was read\n"; !strings.Contains(status.String(), want) {
		t.Errorf("status output is missing %q, got:\n%s", want, status.String())
	}
	if len(p.results) != 1 {
		t.Errorf("got %d results, want 1", len(p.results))
	}
	if !json.Valid(stdout.Bytes()) {
		t.Errorf("stdout is not valid JSON:\n%s", stdout.String())
	}
	if strings.Contains(stdout.String(), "only half was read") {
		t.Errorf("the warning is in the report:\n%s", stdout.String())
	}
}
