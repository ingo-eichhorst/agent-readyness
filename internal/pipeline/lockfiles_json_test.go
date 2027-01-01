package pipeline

import (
	"os"
	"path/filepath"
	"testing"
)

// Only a lock file changed in the period that C5 looks at. The metrics have nothing to
// count then, but the report must stay valid JSON, with a list as evidence.
func TestRun_JSONWithOnlyLockFilesChanged(t *testing.T) {
	dir := writeFiles(t, map[string]string{"pyproject.toml": "[project]\n", "a.py": "LIMIT = 3\n"})
	gitAt(t, dir, lastYear, "init", "-q")
	gitAt(t, dir, lastYear, "add", ".")
	gitAt(t, dir, lastYear, "commit", "-q", "-m", "first")
	if err := os.WriteFile(filepath.Join(dir, "uv.lock"), []byte("version = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitAt(t, dir, lastWeek, "add", "-f", ".") // some people let git ignore lock files everywhere
	gitAt(t, dir, lastWeek, "commit", "-q", "-m", "second")

	want := map[string]float64{
		"churn_rate":            0,
		"temporal_coupling_pct": 0,
		"author_fragmentation":  0,
		"commit_stability":      30,
		"hotspot_concentration": 0,
	}
	for metric, raw := range want {
		got := jsonMetric(t, dir, "C5", metric)
		if !got.Available || got.RawValue != raw {
			t.Errorf("%s = %+v, want %v and available", metric, got, raw)
		}
		if got.Evidence == nil {
			t.Errorf("%s: evidence is null, want a list", metric)
		}
	}
}
