package cmd

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ingo-eichhorst/agent-readyness/internal/termtext"
)

func TestValidateProject_NonExistentDir(t *testing.T) {
	err := validateProject("/nonexistent/path/to/dir")
	if err == nil {
		t.Fatal("expected error for non-existent directory")
	}
	if got := err.Error(); got != "directory not found: /nonexistent/path/to/dir" {
		t.Errorf("unexpected error message: %s", got)
	}
}

func TestValidateProject_NotADirectory(t *testing.T) {
	f, err := os.CreateTemp("", "ars-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.Close()

	err = validateProject(f.Name())
	if err == nil {
		t.Fatal("expected error for a file path")
	}
	if got := err.Error(); got != "not a directory: "+f.Name() {
		t.Errorf("unexpected error: %s", got)
	}
}

func TestValidateProject_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	err := validateProject(dir)
	if err == nil {
		t.Fatal("expected error for empty directory")
	}
	if got := err.Error(); got == "" {
		t.Error("error message should not be empty")
	}
}

func TestValidateProject_WithGoMod(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with go.mod, got: %v", err)
	}
}

func TestValidateProject_WithPyprojectToml(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[tool]"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with pyproject.toml, got: %v", err)
	}
}

func TestValidateProject_WithSetupPy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "setup.py"), []byte(""), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with setup.py, got: %v", err)
	}
}

func TestValidateProject_WithRequirementsTxt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("flask"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with requirements.txt, got: %v", err)
	}
}

func TestValidateProject_WithTsconfigJson(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with tsconfig.json, got: %v", err)
	}
}

func TestValidateProject_WithPackageJson(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with package.json, got: %v", err)
	}
}

func TestValidateProject_WithGoSourceFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with .go file, got: %v", err)
	}
}

func TestValidateProject_WithPySourceFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.py"), []byte("print('hi')"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with .py file, got: %v", err)
	}
}

func TestValidateProject_WithTsSourceFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.ts"), []byte("const x = 1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with .ts file, got: %v", err)
	}
}

func TestValidateProject_WithTsxSourceFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "App.tsx"), []byte("<div/>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject(dir); err != nil {
		t.Errorf("expected no error for dir with .tsx file, got: %v", err)
	}
}

func TestValidateProject_UnrecognizedFilesOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "readme.md"), []byte("# hi"), 0644); err != nil {
		t.Fatal(err)
	}
	err := validateProject(dir)
	if err == nil {
		t.Fatal("expected error for dir with only unrecognized files")
	}
}

func TestScanCmdFlags(t *testing.T) {
	flags := []struct {
		name     string
		defValue string
	}{
		{"config", ""},
		{"threshold", "0"},
		{"json", "false"},
		{"no-llm", "false"},
		{"debug", "false"},
		{"output-html", ""},
		{"baseline", ""},
		{"badge", "false"},
		{"debug-dir", ""},
	}

	for _, tt := range flags {
		f := scanCmd.Flags().Lookup(tt.name)
		if f == nil {
			t.Errorf("flag %q not registered on scan command", tt.name)
			continue
		}
		if f.DefValue != tt.defValue {
			t.Errorf("flag %q: expected default %q, got %q", tt.name, tt.defValue, f.DefValue)
		}
	}
}

func TestScanCmdRequiresExactlyOneArg(t *testing.T) {
	// Reset state to avoid interference
	cmd := scanCmd
	err := cmd.Args(cmd, []string{})
	if err == nil {
		t.Error("scan should require exactly 1 argument, got no error for 0 args")
	}

	err = cmd.Args(cmd, []string{"a", "b"})
	if err == nil {
		t.Error("scan should require exactly 1 argument, got no error for 2 args")
	}

	err = cmd.Args(cmd, []string{"a"})
	if err != nil {
		t.Errorf("scan should accept exactly 1 argument, got error: %v", err)
	}
}

func TestScanCmdMetadata(t *testing.T) {
	if scanCmd.Use != "scan <directory>" {
		t.Errorf("expected Use='scan <directory>', got %q", scanCmd.Use)
	}
	if scanCmd.Short == "" {
		t.Error("scan command should have a short description")
	}
	if !scanCmd.SilenceUsage {
		t.Error("scan command should have SilenceUsage=true")
	}
}

func TestDebugDirImpliesDebug(t *testing.T) {
	f := scanCmd.Flags().Lookup("debug-dir")
	if f == nil {
		t.Fatal("debug-dir flag not found")
	}
	if f.Usage == "" {
		t.Error("debug-dir flag should have usage text")
	}
}

// resetScanFlags resets package-level flags to defaults before each integration test.
func resetScanFlags() {
	configPath = ""
	threshold = 0
	jsonOutput = false
	noLLM = false
	debug = false
	outputHTML = ""
	baselinePath = ""
	badgeOutput = false
	debugDir = ""
	verbose = false
}

// makeMinimalGoProject creates a temp dir with a minimal Go module for scanning.
func makeMinimalGoProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0644)
	return dir
}

func TestScanRunE_InvalidDir(t *testing.T) {
	resetScanFlags()
	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "/nonexistent/path/xyz"})
	err := rootCmd.Execute()
	if err == nil {
		t.Fatal("expected error for non-existent directory")
	}
	if !strings.Contains(err.Error(), "directory not found") {
		t.Errorf("expected 'directory not found' error, got: %v", err)
	}
}

func TestScanRunE_NoArgs(t *testing.T) {
	resetScanFlags()
	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan"})
	err := rootCmd.Execute()
	if err == nil {
		t.Fatal("expected error for missing argument")
	}
}

func TestScanRunE_ValidProject_NoLLM(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --no-llm should succeed, got: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "LLM features disabled") {
		t.Errorf("expected 'LLM features disabled' in output, got: %s", output)
	}
}

func TestScanRunE_JSONOutput(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "--json", dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --json should succeed, got: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "{") {
		t.Errorf("expected JSON output containing '{', got: %s", output)
	}
}

func TestScanRunE_WithDebugFlag(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "--debug", dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --debug should succeed, got: %v", err)
	}
}

func TestScanRunE_WithDebugDir(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)
	dbgDir := t.TempDir()

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "--debug-dir", dbgDir, dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --debug-dir should succeed, got: %v", err)
	}
}

func TestScanRunE_WithThreshold_Pass(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "--threshold", "0", dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --threshold 0 should succeed, got: %v", err)
	}
}

func TestScanRunE_WithBadge(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "--badge", dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --badge should succeed, got: %v", err)
	}
}

func TestScanRunE_WithHTMLOutput(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)
	htmlFile := filepath.Join(t.TempDir(), "report.html")

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "--output-html", htmlFile, dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with --output-html should succeed, got: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "HTML report generated") {
		t.Errorf("expected HTML report message, got: %s", output)
	}
}

func TestScanRunE_VerboseNoCliAvailable(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)
	rootCmd.SetArgs([]string{"scan", "--no-llm", "-v", dir})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("scan with -v should succeed, got: %v", err)
	}
}

// ars scan --json > results.json is the documented way to save a baseline, so
// stdout must parse as it is.
func TestScanJSON_StdoutIsValidJSON(t *testing.T) {
	resetScanFlags()
	dir := makeMinimalGoProject(t)

	var stdout, stderr bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(&stderr)
	htmlPath := filepath.Join(t.TempDir(), "report.html")
	rootCmd.SetArgs([]string{"scan", dir, "--json", "--no-llm", "--output-html", htmlPath})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !json.Valid(stdout.Bytes()) {
		t.Errorf("stdout is not valid JSON, starts with %.80q", stdout.String())
	}
	if !strings.Contains(stderr.String(), htmlPath) {
		t.Errorf("stderr should still say where the HTML report went, got %q", stderr.String())
	}
}

// The architecture block of .arsrc.yml reaches the mmi object, and a mistake in it ends the
// scan with an error that says where it is.
func TestScanJSON_Architecture(t *testing.T) {
	scan := func(architecture string) (string, error) {
		resetScanFlags()
		dir := makeMinimalGoProject(t)
		if err := os.WriteFile(filepath.Join(dir, ".arsrc.yml"), []byte(architecture), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		rootCmd.SetOut(&stdout)
		rootCmd.SetErr(&stderr)
		rootCmd.SetArgs([]string{"scan", dir, "--json", "--no-llm"})
		err := rootCmd.Execute()
		return stdout.String(), err
	}

	out, err := scan("architecture: {layers: [{name: all, match: [/**]}], review: {patterns_visible: no, reviewed_by: [Ada]}}\n")
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	var report struct {
		MMI struct {
			Review struct {
				ReviewedBy []string `json:"reviewed_by"`
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if by := report.MMI.Review.ReviewedBy; len(by) != 1 || by[0] != "Ada" {
		t.Errorf("reviewed_by = %v, want Ada", by)
	}

	for config, want := range map[string]string{
		"architecture: {layer: []}\n":                              "line 1: field layer not found in type mmi.architecture",
		"architecture: {layers: [{name: a, match: [/gone/**]}]}\n": `architecture: layers: "a" matches no source file`,
	} {
		if out, err := scan(config); err == nil || !strings.Contains(err.Error(), want) || out != "" {
			t.Errorf("%q: error %v with output %q, want %q and no output", config, err, out, want)
		}
	}
}

// The folder that is scanned can have a name that someone else chose.
func TestValidateProject_PrintableErrors(t *testing.T) {
	const name, shown = "a\x1b[2J\nb", "/a\uFFFD[2J\uFFFDb"
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Skipf("this file system does not allow the name: %v", err)
	}
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		dir:                       "no recognized project found in: |" + shown + "\nSupported: ",
		file:                      "not a directory: |" + shown + shown,
		filepath.Join(dir, "x"):   "directory not found: |" + shown + "/x",
		filepath.Join(file, name): "cannot access directory: stat |" + shown + shown + shown + ": not a directory",
	} {
		want = strings.Replace(want, "|", filepath.Dir(dir), 1)
		if err := validateProject(path); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("error = %q, want %q", err, want)
		}
	}

	if os.Getuid() == 0 {
		return // root can read every folder
	}
	if err := os.Chmod(dir, 0o300); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	want := "cannot read directory: open " + filepath.Dir(dir) + shown + ": permission denied"
	if err := validateProject(dir); err == nil || err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

// TestScan_HostileFileNames scans a repository of a stranger from end to end. The names must
// not reach the terminal as they are, neither on stdout nor on stderr. The JSON output has
// the real names.
func TestScan_HostileFileNames(t *testing.T) {
	const plain = "über  zwei.py"
	hostile := []string{"b\x1b[2Jx.py", "c\nComposite 10.py", "d\u202eyp.exe.py"}
	shown := []string{"b\uFFFD[2Jx.py", "c\uFFFDComposite 10.py", "d\uFFFDyp.exe.py"}
	dir := t.TempDir()
	for _, name := range append([]string{plain}, hostile...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("def f(a):\n    return a\n"), 0o644); err != nil {
			t.Skipf("this file system does not allow the name: %v", err)
		}
	}
	if err := os.Symlink("gone", filepath.Join(dir, "link"+hostile[1])); err != nil {
		t.Fatal(err)
	}

	stdout, stderr := scanOutput(t, dir, "--verbose")
	for _, name := range append([]string{plain}, shown...) {
		if got := strings.Count(stdout, name); got < 3 {
			t.Errorf("%q appears %d times, want it in the list of files and the two lists of functions", name, got)
		}
	}
	if want := "link" + shown[1]; !strings.Contains(stderr, want) {
		t.Errorf("stderr does not name the link %q:\n%q", want, stderr)
	}
	for _, text := range []string{stdout, stderr} {
		if termtext.Lines(text) != text || strings.Contains(text, "\nComposite 10") {
			t.Errorf("a name got through as it is:\n%q", text)
		}
	}

	report, _ := scanOutput(t, dir, "--verbose", "--json")
	for _, name := range hostile {
		quoted, err := json.Marshal(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(report, string(quoted)) {
			t.Errorf("the JSON output does not have the real name %s", quoted)
		}
	}
}

// The paths of the HTML report and of the baseline can lie in a folder of a stranger.
func TestScan_HostileReportPath(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "a\x1b[2J\nComposite 10")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Skipf("this file system does not allow the name: %v", err)
	}
	stdout, _ := scanOutput(t, makeMinimalGoProject(t),
		"--output-html", filepath.Join(folder, "r.html"), "--baseline", filepath.Join(folder, "gone.json"))
	for _, want := range []string{"HTML report generated: ", "HTML report: ", "Warning: could not load baseline: "} {
		if !strings.Contains(stdout, want) {
			t.Errorf("want %q in:\n%s", want, stdout)
		}
	}
	if termtext.Lines(stdout) != stdout || strings.Contains(stdout, "\nComposite 10") {
		t.Errorf("a path got through as it is:\n%q", stdout)
	}

	resetScanFlags()
	defer resetScanFlags()
	rootCmd.SetOut(&bytes.Buffer{})
	rootCmd.SetArgs([]string{"scan", makeMinimalGoProject(t), "--no-llm", "--output-html", filepath.Join(folder, "gone", "r.html")})
	if err := rootCmd.Execute(); err == nil || !strings.Contains(err.Error(), "/a\uFFFD[2J\uFFFDComposite 10/gone/r.html") {
		t.Errorf("error = %q, want the path in it printable", err)
	}
}

// scanOutput returns what a scan writes to stdout and to stderr. Some warnings go to
// os.Stderr directly, so a file takes its place.
func scanOutput(t *testing.T, dir string, flags ...string) (string, string) {
	t.Helper()
	resetScanFlags()
	defer resetScanFlags()
	capture, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()
	realStderr := os.Stderr
	os.Stderr = capture
	log.SetOutput(capture)
	defer func() {
		os.Stderr = realStderr
		log.SetOutput(realStderr)
	}()
	var stdout bytes.Buffer
	rootCmd.SetOut(&stdout)
	rootCmd.SetErr(capture)
	rootCmd.SetArgs(append([]string{"scan", dir, "--no-llm"}, flags...))
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	stderr, err := os.ReadFile(capture.Name())
	if err != nil {
		t.Fatal(err)
	}
	return stdout.String(), string(stderr)
}

// The metrics block gets one warning on stderr, also for an entry with an old name. The
// report stays the same, and with it every score.
func TestScan_MetricsBlockHasNoEffect(t *testing.T) {
	dir := makeMinimalGoProject(t)
	const warning = "Warning: project config: "
	wantJSON, stderr := scanOutput(t, dir, "--json")
	if strings.Contains(stderr, warning) {
		t.Errorf("stderr has a warning without a config:\n%s", stderr)
	}
	wantText, _ := scanOutput(t, dir)

	for _, entry := range []string{
		"complexity_avg: {enabled: false, threshold: 1}",
		"circular_deps: {enabled: false}",
	} {
		if err := os.WriteFile(filepath.Join(dir, ".arsrc.yml"), []byte("metrics:\n  "+entry+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for flag, want := range map[string]string{"--json": wantJSON, "--json=false": wantText} {
			stdout, stderr := scanOutput(t, dir, flag)
			if strings.Count(stderr, warning) != 1 || !strings.Contains(stderr, `does not apply the block "metrics"`) {
				t.Errorf("%s, %s: want one warning on stderr, got:\n%s", entry, flag, stderr)
			}
			if stdout != want {
				t.Errorf("%s, %s: stdout = %s\nwant the same as without the block: %s", entry, flag, stdout, want)
			}
		}
	}
}
