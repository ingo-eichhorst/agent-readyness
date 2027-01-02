// Package scripts has only this test of badges.sh.
package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// run calls badges.sh in dir and returns its output and whether it succeeded.
func run(t *testing.T, dir string, args ...string) (string, bool) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("badges.sh needs bash")
	}
	script, err := filepath.Abs("badges.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err == nil
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// Functions with "total" in their names must not pass for the total. That broke the workflow.
func TestCoverage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/total\n\ngo 1.21\n")
	writeFile(t, filepath.Join(dir, "total.go"), "package total\n\nfunc total() int { return 1 }\n\nfunc totalLines() int { return 2 }\n\nfunc subtotal() int { return 3 }\n\nfunc other() int { return 4 }\n")
	writeFile(t, filepath.Join(dir, "total_test.go"), "package total\n\nimport \"testing\"\n\nfunc TestTotal(t *testing.T) { total(); totalLines(); subtotal() }\n")
	cmd := exec.Command("go", "test", "-coverprofile=cover.out", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if got, ok := run(t, dir, "coverage", "cover.out"); !ok || got != "75.0" {
		t.Errorf("coverage = %q, %t, want 75.0", got, ok)
	}
	if got, ok := run(t, dir, "coverage", "missing.out"); ok {
		t.Errorf("coverage of a missing profile = %q, want an error", got)
	}
}

const (
	oldReadme = "# Title\n\n[![Coverage](https://img.shields.io/badge/coverage-84.8%25-brightgreen)](https://example.com) text\n" +
		"[![ARS](https://img.shields.io/badge/ARS-Agent--Ready%208.2%2F10-green)](https://example.com)\n\nUse `https://img.shields.io/badge/ARS-...`\n"
	coverageURL = "https://img.shields.io/badge/coverage-9.1%25-red"
	arsURL      = "https://img.shields.io/badge/ARS-Agent--Assisted%207.5%2F10-yellow"
)

func TestWrite(t *testing.T) {
	want := strings.NewReplacer("coverage-84.8%25-brightgreen", "coverage-9.1%25-red", "Agent--Ready%208.2%2F10-green", "Agent--Assisted%207.5%2F10-yellow").Replace(oldReadme)
	tests := []struct {
		name, readme, urls, want string
		ok                       bool
	}{
		{"both", oldReadme, coverageURL + "\n" + arsURL + "\n", want, true},
		{"no ARS URL", oldReadme, coverageURL + "\n", "", false},
		{"text in place of a URL", oldReadme, coverageURL + "\n" + arsURL + ") and more\n", "", false},
		{"two URLs", oldReadme, coverageURL + "\n" + coverageURL + "\n" + arsURL + "\n", "", false},
		{"no badge in the README", "# Title\n", coverageURL + "\n" + arsURL + "\n", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			readme := filepath.Join(dir, "README.md")
			writeFile(t, readme, tt.readme)
			writeFile(t, filepath.Join(dir, "badges.txt"), tt.urls)
			out, ok := run(t, dir, "write", "badges.txt")
			if ok != tt.ok {
				t.Fatalf("succeeded = %t, want %t: %s", ok, tt.ok, out)
			}
			got, err := os.ReadFile(readme)
			if err != nil {
				t.Fatal(err)
			}
			if tt.ok && string(got) != tt.want {
				t.Errorf("README.md =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// The badges of this repository have to be where badges.sh looks for them.
func TestWrite_RealReadme(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	readme := filepath.Join(dir, "README.md")
	writeFile(t, readme, string(data))
	writeFile(t, filepath.Join(dir, "badges.txt"), coverageURL+"\n"+arsURL+"\n")
	if out, ok := run(t, dir, "write", "badges.txt"); !ok {
		t.Fatal(out)
	}
	got, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "("+coverageURL+")") || !strings.Contains(string(got), "("+arsURL+")") {
		t.Error("the new badges are not in README.md")
	}
}
