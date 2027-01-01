package c7

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
)

func TestCreateWorkspace_NonGitDir(t *testing.T) {
	// Create a temp directory without .git
	tmpDir, err := os.MkdirTemp("", "ars-test-nongit-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	workDir, cleanup, err := createWorkspace(tmpDir)
	if err != nil {
		t.Fatalf("createWorkspace failed: %v", err)
	}

	// Should return original dir in fallback mode
	if workDir != tmpDir {
		t.Errorf("expected workDir to be original dir %q, got %q", tmpDir, workDir)
	}

	// Cleanup should be callable (no-op)
	cleanup()
}

func TestCreateWorkspace_WithGitRepo(t *testing.T) {
	// Use the actual ARS repo for this test
	// Find repo root by looking for .git
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get cwd: %v", err)
	}

	// Walk up to find repo root
	repoRoot := cwd
	for {
		if _, err := os.Stat(filepath.Join(repoRoot, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(repoRoot)
		if parent == repoRoot {
			t.Skip("not running in a git repository")
		}
		repoRoot = parent
	}

	workDir, cleanup, err := createWorkspace(repoRoot)
	if err != nil {
		t.Fatalf("createWorkspace failed: %v", err)
	}

	// Worktree should be different from original
	if workDir == repoRoot {
		// This could happen if worktree creation failed silently
		t.Log("worktree creation fell back to read-only mode")
	} else {
		// Verify worktree directory exists
		if _, err := os.Stat(workDir); os.IsNotExist(err) {
			t.Errorf("worktree dir %q does not exist", workDir)
		}

		// Verify it looks like a git worktree (has .git file or dir)
		gitPath := filepath.Join(workDir, ".git")
		if _, err := os.Stat(gitPath); os.IsNotExist(err) {
			t.Errorf("worktree %q missing .git", workDir)
		}
	}

	// Cleanup
	cleanup()

	// Verify worktree was removed (if it was created)
	if workDir != repoRoot {
		if _, err := os.Stat(workDir); !os.IsNotExist(err) {
			t.Errorf("worktree dir %q still exists after cleanup", workDir)
		}
	}
}

// The path of the repository and the output of git are not trusted.
func TestCreateWorkspace_PrintableWarnings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a\x1b[2J\nb")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Skipf("this file system does not allow the name: %v", err)
	}
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)

	if _, _, err := createWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	// Now it looks like a repository, but this git fails with a message of two lines.
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'Preparing\\nfatal: c\\033[2J\\n'\nexit 128\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, _, err := createWorkspace(dir); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"/a\uFFFD[2J\uFFFDb is not a git repository", "Output: Preparing fatal: c\uFFFD[2J\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in:\n%q", want, out.String())
		}
	}
	if got := out.String(); termtext.Lines(got) != got || strings.Count(got, "\n") != 2 {
		t.Errorf("want two printable lines, got:\n%q", got)
	}
}
