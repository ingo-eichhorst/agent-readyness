//go:build unix

package c4

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Opening a pipe that nobody writes to blocks forever.
func TestDocumentationFiles_Pipes(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"README.md", "CHANGELOG.md", "CONTRIBUTING", "docs"} {
		if err := syscall.Mkfifo(filepath.Join(dir, name), 0o644); err != nil {
			t.Skipf("no named pipes here: %v", err)
		}
	}
	found := make(chan bool, 1)
	go func() {
		present, _ := analyzeReadme(dir)
		found <- present || analyzeChangelog(dir) || analyzeContributing(dir) || analyzeExamples(dir)
	}()
	select {
	case got := <-found:
		if got {
			t.Error("a pipe is no documentation file")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for a pipe after ten seconds")
	}
}
