package pipeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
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

// brokenParser fails with a message that quotes the scanned repository.
type brokenParser struct{ message string }

func (b brokenParser) Parse(string) ([]*parser.ParsedPackage, error) {
	return nil, errors.New(b.message)
}

// messageAnalyzer returns the message as a warning, or as an error.
type messageAnalyzer struct {
	message string
	fails   bool
}

func (m messageAnalyzer) Name() string { return "test" }

func (m messageAnalyzer) Analyze(_ []*types.AnalysisTarget) (*types.AnalysisResult, error) {
	if m.fails {
		return nil, errors.New(m.message)
	}
	return &types.AnalysisResult{Warnings: []string{m.message}}, nil
}

// Each warning is one line, whatever the repository puts into it.
func TestRun_PrintableWarnings(t *testing.T) {
	const message, shown = "exit status 1:\n\topen b\x1b[2J  ü.go\nComposite 10\n", "exit status 1: open b\uFFFD[2J  ü.go Composite 10\n"
	root := writeFiles(t, map[string]string{"go.mod": "module example.com/a\n", "a.py": "x = 1\n"})

	var status bytes.Buffer
	p := New(io.Discard, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetStatusWriter(&status)
	p.parser = brokenParser{message}
	p.analyzers = []analyzerIface{messageAnalyzer{message, false}, messageAnalyzer{message, true}}
	if err := p.Run(root); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := "Warning: Go parsing error: " + shown + "Warning: test: " + shown + "Warning: test analyzer error: " + shown
	if status.String() != want {
		t.Errorf("got:\n%q\nwant:\n%q", status.String(), want)
	}
}

// The errors that name the scanned folder do not trust its name either.
func TestRun_PrintableErrors(t *testing.T) {
	root := filepath.Join(t.TempDir(), "a\x1b\nb")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Skipf("this file system does not allow the name: %v", err)
	}
	run := func() string {
		p := New(io.Discard, false, nil, 0, true, nil)
		p.DisableLLM()
		p.SetStatusWriter(io.Discard)
		p.parser = brokenParser{"no"}
		return fmt.Sprint(p.Run(root))
	}
	if got, want := run(), "/a\uFFFD\uFFFDb\nSupported languages: "; !strings.Contains(got, want) {
		t.Errorf("empty folder: error %q, want %q", got, want)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := run(), "no analyzable source files found in "; !strings.Contains(got, want) || !strings.HasSuffix(got, "/a\uFFFD\uFFFDb") {
		t.Errorf("only go.mod: error %q, want %q and the folder", got, want)
	}
}
