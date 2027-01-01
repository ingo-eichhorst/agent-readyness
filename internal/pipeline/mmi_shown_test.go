package pipeline

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	mmipkg "github.com/ingo-eichhorst/agent-readyness/internal/mmi"
)

// scanReports scans a folder like "ars scan --no-llm --output-html" and returns the text
// for the terminal and the page.
func scanReports(t *testing.T, root, config string, verbose bool) (text, page string) {
	t.Helper()
	model, err := mmipkg.ReadModel([]byte(config))
	if err != nil {
		t.Fatalf("ReadModel: %v", err)
	}
	var out bytes.Buffer
	file := filepath.Join(t.TempDir(), "report.html")
	p := New(&out, verbose, nil, 0, false, nil)
	p.DisableLLM()
	p.SetArchitecture(model)
	p.SetHTMLOutput(file, "")
	if err := p.Run(root); err != nil {
		t.Fatalf("Run: %v", err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text, _, _ = strings.Cut(out.String(), "HTML report: ") // the path differs from run to run
	return text, string(data)
}

const (
	textMMI = "\nArchitecture (MMI): "
	pageMMI = `<section class="mmi">`
)

// TestRun_MMIShown checks when the reports have the MMI, and that it changes nothing else.
func TestRun_MMIShown(t *testing.T) {
	root := writeFiles(t, layeredApp)
	const layers = "architecture: {layers: [{name: ui, match: [/ui/**]}, {name: db, match: [/db/**]}]}"
	tests := []struct {
		name, config string
		verbose      bool
		shown        bool
	}{
		{"nothing", "", false, false},
		{"other settings", "version: 1", false, false},
		{"verbose", "", true, true},
		{"architecture", layers, false, true},
	}
	plain, _ := scanReports(t, root, "", false)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, page := scanReports(t, root, tt.config, tt.verbose)
			if strings.Contains(text, textMMI) != tt.shown || strings.Contains(page, pageMMI) != tt.shown {
				t.Fatalf("shown in the terminal: %v, in the page: %v, want both %v",
					strings.Contains(text, textMMI), strings.Contains(page, pageMMI), tt.shown)
			}
			if !tt.shown && text != plain {
				t.Errorf("the text differs:\n%s", firstDifference(plain, text))
			}
		})
	}

	// With a model, the MMI comes between the scores and the recommendations. The rest stays.
	text, _ := scanReports(t, root, layers, false)
	before, rest, _ := strings.Cut(text, textMMI)
	const next = "\nTop Recommendations\n"
	_, after, found := strings.Cut(rest, next)
	if without := before + next + after; !found || without != plain {
		t.Errorf("the model changes more than the MMI:\n%s", firstDifference(plain, without))
	}
}

// TestRun_MMIValueAndRange goes from .arsrc.yml to both reports. All 22 criteria have a
// score at first. Without one answer there is only a range.
func TestRun_MMIValueAndRange(t *testing.T) {
	const config = `
architecture:
  layers:
  - {name: ui, match: [/ui/**], interface: [/ui/page.*]}
  - {name: db, match: [/db/**], interface: [/db/row.*]}
  modules:
  - {name: rows, match: ["/**/row.*"], uses: [pages], interface: ["/**/row.*"]}
  - {name: pages, match: ["/**/page.*"], uses: [rows], interface: ["/**/page.*"]}
  patterns:
  - {name: python, match: ["/**/*.py"]}
  ignore_cycles: ["/**/*.ts"]
  review:
    clear_responsibilities: yes
    folders_mirror_architecture: partial
    interfaces_visible: no
    patterns_visible: yes
    domain_and_technical_separate: yes
    reviewed_by: [Ada]
    reviewed_at: 2026-12-30
`
	root := writeFiles(t, layeredApp)
	text, page := scanReports(t, root, config, false)
	value := regexp.MustCompile(`Architecture \(MMI\): \d\.\d / 10, 1 accepted cycle left out\n`)
	if !value.MatchString(text) || strings.Contains(text, "Missing") || !strings.Contains(page, "1 accepted cycle left out") {
		t.Errorf("want a single value that names the accepted cycle:\n%s", text)
	}
	if want := "Review: 5 of 5 questions answered by Ada on 2026-12-30\n"; !strings.Contains(text, want) {
		t.Errorf("want %q in:\n%s", want, text)
	}

	text, page = scanReports(t, root, strings.Replace(config, "interfaces_visible: no", "", 1), false)
	if !strings.Contains(text, "90% of the weight measured, 1 accepted cycle left out\n") || !strings.Contains(text, "      1.2.2 Interfaces are visible\n") {
		t.Errorf("want a range without 1.2.2:\n%s", text)
	}
	if !strings.Contains(page, "<dd>1.2.2 Interfaces are visible</dd>") {
		t.Error("the page does not say that 1.2.2 is missing")
	}
}

// TestRun_MMIHostileFileName scans a file whose name clears the screen and adds a line.
func TestRun_MMIHostileFileName(t *testing.T) {
	const name = "\x1b[2J\nArchitecture (MMI): 10.0 <img src=x>.py"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, name), []byte("x = 1\n"), 0o644); err != nil {
		t.Skipf("this file system does not allow the name: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.py"), []byte("y = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const config = "architecture: {layers: [{name: a, match: [/a.py]}]}"
	text, page := scanReports(t, root, config, true)
	// The list of files that --verbose prints first is not part of the MMI.
	_, text, _ = strings.Cut(text, "Agent Readiness Score\n")
	text, _, _ = strings.Cut(text, "Top Recommendations")
	_, page, _ = strings.Cut(page, pageMMI)
	page, _, _ = strings.Cut(page, "</section>")
	if !strings.Contains(text, "[2J\uFFFDArchitecture (MMI): 10.0 <img src=x>.py") || !strings.Contains(page, "&lt;img src=x&gt;.py") {
		t.Errorf("the evidence does not name the file:\n%s\n%s", text, page)
	}
	if strings.ContainsRune(text+page, '\x1b') || strings.Count(text, textMMI) != 1 || strings.Contains(page, "<img") {
		t.Errorf("the name got through as it is:\n%q\n%s", text, page)
	}
}
