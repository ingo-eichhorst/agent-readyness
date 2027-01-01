package c4

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// writeFiles creates files below dir, with their folders.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// symlink creates a symlink in dir, or skips the test where that is not allowed.
func symlink(t *testing.T, target, dir, name string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
}

func words(n int) string {
	return strings.TrimSpace(strings.Repeat("word ", n))
}

func TestDocumentationFiles_Names(t *testing.T) {
	tests := []struct {
		file                            string
		readme, changelog, contributing bool
	}{
		{file: "README.md", readme: true},
		{file: "README.markdown", readme: true},
		{file: "README.rst", readme: true},
		{file: "README.adoc", readme: true},
		{file: "README.txt", readme: true},
		{file: "README", readme: true},
		{file: "ReadMe.MD", readme: true},
		{file: "readme.rst", readme: true},
		{file: ".github/README.md", readme: true},
		{file: "docs/readme.md", readme: true},
		{file: "Docs/README.md", readme: true},

		{file: "CHANGELOG.md", changelog: true},
		{file: "CHANGES.rst", changelog: true},
		{file: "changes.txt", changelog: true},
		{file: "HISTORY.rst", changelog: true},
		{file: "NEWS", changelog: true},
		{file: "News.adoc", changelog: true},
		{file: "RELEASES.md", changelog: true},
		{file: "docs/changelog.rst", changelog: true},
		{file: ".github/CHANGELOG.md", changelog: true},

		{file: "CONTRIBUTING.rst", contributing: true},
		{file: "Contributing.markdown", contributing: true},
		{file: ".github/CONTRIBUTING.md", contributing: true},
		{file: "docs/contributing.md", contributing: true},

		// Similar names are something else.
		{file: "README.ru.md"},
		{file: "README_ZH.md"},
		{file: "README.py"},
		{file: "RELEASING.md"},
		{file: "changes.sh"},
		{file: "changelog.d/README.md"},
		{file: "src/README.md"},
		{file: "docs/guide/CONTRIBUTING.md"},
		{file: "NEWS/2024.md"},
		{file: "CHANGELOG.md/part.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{tt.file: "three short words"})

			present, count := analyzeReadme(dir)
			if present != tt.readme || present && count != 3 {
				t.Errorf("README = %v with %d words, want %v", present, count, tt.readme)
			}
			if got := analyzeChangelog(dir); got != tt.changelog {
				t.Errorf("changelog = %v, want %v", got, tt.changelog)
			}
			if got := analyzeContributing(dir); got != tt.contributing {
				t.Errorf("contributing = %v, want %v", got, tt.contributing)
			}
		})
	}
}

// A second README must not cost points, whichever of the two is the short one.
func TestFindReadmes_LongestCounts(t *testing.T) {
	names := []string{"README.md", "README.markdown", "README.rst", "README.adoc", "README.txt", "README", ".github/README.md", "docs/README.md"}
	for _, long := range names {
		for _, short := range names {
			if long == short {
				continue
			}
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{long: words(50), short: "See there"})
			if _, count := analyzeReadme(dir); count != 50 {
				t.Errorf("%s with 50 words and %s with 2: got %d words", long, short, count)
			}
			if got := readReadmeContent(dir); got != words(50) {
				t.Errorf("%s with 50 words and %s with 2: read %q", long, short, got)
			}
		}
	}
}

func TestFindReadmes_ExamplesInTheShorterOne(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"README.md":  words(50),
		"README.rst": "Usage::\n\n    pip install it\n",
	})
	if !analyzeExamples(dir) {
		t.Error("the example in README.rst must count next to a longer README.md")
	}
	if got := collectExampleContent(dir); !strings.Contains(got, "pip install it") {
		t.Errorf("collectExampleContent = %q, want the example of README.rst", got)
	}
}

func TestFindReadmes_FixedOrder(t *testing.T) {
	dir := t.TempDir()
	files := make(map[string]string)
	// The names differ in more than case, so they exist side by side everywhere.
	for _, name := range []string{"README", "README.txt", "README.adoc", "README.rst", "README.markdown", "README.md", "docs/README.md", ".github/README.md"} {
		files[name] = name // one word each
	}
	writeFiles(t, dir, files)
	want := "README.md README.markdown README.rst README.adoc README.txt README .github/README.md docs/README.md"
	for range 20 {
		var got []string
		for _, readme := range findReadmes(dir) {
			got = append(got, readme.content)
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("order = %v, want %s", got, want)
		}
	}
}

// In a folder of a larger repository, a short README must not hide the one of the
// repository, and a long one counts.
func TestAnalyzeStaticDocs_LongerReadmeCounts(t *testing.T) {
	for _, name := range []string{"README.md", "README.rst", "docs/README.md", ".github/README.md"} {
		for count, want := range map[int]int{2: 50, 80: 80} {
			repo := t.TempDir()
			writeFiles(t, repo, map[string]string{
				".git/HEAD":     "ref: refs/heads/main",
				"README.md":     words(50),
				"pkg/a/" + name: words(count),
			})
			metrics := &types.C4Metrics{}
			analyzeStaticDocs(filepath.Join(repo, "pkg", "a"), metrics)
			if !metrics.ReadmePresent || metrics.ReadmeWordCount != want {
				t.Errorf("%s with %d words below a README with 50: got %d words, want %d", name, count, metrics.ReadmeWordCount, want)
			}
		}
	}
}

func TestDocumentationFiles_Symlinks(t *testing.T) {
	outside := t.TempDir()
	writeFiles(t, outside, map[string]string{"secret.txt": "a secret\n```mermaid\n```\n", "docs/CHANGELOG.md": "x", "docs/README.md": "a secret"})

	t.Run("below the root", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"packages/core/README.md": words(7), ".github/x": "", "manual/CHANGELOG.md": "x"})
		symlink(t, filepath.Join("..", "packages", "core", "README.md"), dir, filepath.Join(".github", "README.md"))
		symlink(t, "manual", dir, "docs")
		if _, count := analyzeReadme(dir); count != 7 {
			t.Errorf("README through a symlink: %d words, want 7", count)
		}
		if !analyzeChangelog(dir) {
			t.Error("a changelog in a linked docs folder must count")
		}
	})
	t.Run("out of the root", func(t *testing.T) {
		dir := t.TempDir()
		symlink(t, filepath.Join(outside, "secret.txt"), dir, "README.md")
		symlink(t, filepath.Join(outside, "secret.txt"), dir, "CHANGELOG.md")
		symlink(t, filepath.Join("..", filepath.Base(outside), "secret.txt"), dir, "CONTRIBUTING.md")
		symlink(t, filepath.Join(outside, "docs"), dir, "docs")
		if got := readReadmeContent(dir); got != "" {
			t.Errorf("read %q from outside the root", got)
		}
		if analyzeChangelog(dir) || analyzeContributing(dir) {
			t.Error("files outside the root must not count")
		}
	})
	t.Run("diagram out of the root", func(t *testing.T) {
		dir := t.TempDir()
		symlink(t, filepath.Join(outside, "secret.txt"), dir, "README.md")
		if analyzeDiagrams(dir) {
			t.Error("a diagram outside the root must not count")
		}
	})
	t.Run("broken or circular", func(t *testing.T) {
		dir := t.TempDir()
		symlink(t, "nothing.md", dir, "README.md")
		symlink(t, "CHANGELOG.md", dir, "CHANGELOG.md")
		if present, _ := analyzeReadme(dir); present || analyzeChangelog(dir) {
			t.Error("links that lead nowhere must not count")
		}
	})
}

func TestFindReadmes_Limits(t *testing.T) {
	t.Run("size", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"README.md": strings.Repeat("word ", maxDocBytes/5+1000)})
		readmes := findReadmes(dir)
		if len(readmes) != 1 || len(readmes[0].content) != maxDocBytes {
			t.Fatalf("a large README must be read up to %d bytes", maxDocBytes)
		}
		if _, count := analyzeReadme(dir); count < maxDocBytes/5 {
			t.Errorf("a large README has %d words, want those within the limit", count)
		}
	})
	// Where the file system ignores case, this is only one file.
	t.Run("number", func(t *testing.T) {
		dir := t.TempDir()
		files := make(map[string]string)
		for bits := range 1 << len("readme") { // README, rEADME, ReADME, ...
			name := []byte("README")
			for i := range name {
				if bits>>i&1 == 1 {
					name[i] += 'a' - 'A'
				}
			}
			files[string(name)] = "x"
		}
		writeFiles(t, dir, files)
		if got := len(findReadmes(dir)); got > maxReadmes {
			t.Errorf("read %d READMEs, want at most %d", got, maxReadmes)
		}
	})
	// Where the file system ignores case, this is only one folder.
	t.Run("folders", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"docs", "Docs", "DOcs", "DOCs", "DOCS"} {
			writeFiles(t, dir, map[string]string{name + "/README.md": "x"})
		}
		if got := len(findReadmes(dir)); got > maxFolderSpellings {
			t.Errorf("read %d READMEs, want at most %d", got, maxFolderSpellings)
		}
	})
}

func TestCountSampledFiles_ReadmeInAnotherFormat(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"README.rst": "hello"})
	if got := countSampledFiles(dir); got != 1 {
		t.Errorf("countSampledFiles = %d, want 1", got)
	}
}
