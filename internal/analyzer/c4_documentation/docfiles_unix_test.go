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
	for _, name := range []string{"README.md", "CHANGELOG.md", "CONTRIBUTING", ".github"} {
		if err := syscall.Mkfifo(filepath.Join(dir, name), 0o644); err != nil {
			t.Skipf("no named pipes here: %v", err)
		}
	}
	// The search for diagrams passes over pipes, but it follows symlinks.
	symlink(t, "CONTRIBUTING", dir, "guide.md")
	found := make(chan bool, 1)
	go func() {
		present, _ := analyzeReadme(dir)
		found <- present || analyzeChangelog(dir) || analyzeContributing(dir) || analyzeExamples(dir) || analyzeDiagrams(dir)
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

// A pipe is passed over as an example file and as the folder itself.
func TestCollectExampleContent_Pipes(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"example/b.go": "b"})
	for _, name := range []string{"examples", filepath.Join("example", "a.go")} {
		if err := syscall.Mkfifo(filepath.Join(dir, name), 0o644); err != nil {
			t.Skipf("no named pipes here: %v", err)
		}
	}
	read := make(chan string, 1)
	go func() {
		countSampledFiles(dir)
		read <- collectExampleContent(dir)
	}()
	select {
	case got := <-read:
		if want := "=== b.go ===\nb\n\n"; got != want {
			t.Errorf("examples = %q, want %q", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for a pipe after ten seconds")
	}
}
