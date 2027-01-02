package pipeline

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// Git knows only a lock file of this project, so C5 has nothing to score. The report must stay
// valid JSON, with a list as evidence, and a warning names the reason.
func TestRun_JSONWithOnlyLockFilesInHistory(t *testing.T) {
	dir := writeFiles(t, map[string]string{"pyproject.toml": "[project]\n", "a.py": "LIMIT = 3\n", "uv.lock": "version = 1\n"})
	gitAt(t, dir, lastWeek, "init", "-q")
	gitAt(t, dir, lastWeek, "add", "-f", "uv.lock") // some people let git ignore lock files everywhere
	gitAt(t, dir, lastWeek, "commit", "-q", "-m", "first")

	metrics := []string{"churn_rate", "temporal_coupling_pct", "author_fragmentation", "commit_stability", "hotspot_concentration"}
	for _, metric := range metrics {
		got := jsonMetric(t, dir, "C5", metric)
		if got.Available {
			t.Errorf("%s = %+v, want it not available", metric, got)
		}
		if got.Evidence == nil {
			t.Errorf("%s: evidence is null, want a list", metric)
		}
	}

	var status bytes.Buffer
	p := New(io.Discard, false, nil, 0, true, nil)
	p.DisableLLM()
	p.SetStatusWriter(&status)
	p.SetGitLimit(gitLimit)
	if err := p.Run(dir); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if want := "no commit changes anything but lock files"; !strings.Contains(status.String(), want) {
		t.Errorf("missing %q in:\n%s", want, status.String())
	}
}
