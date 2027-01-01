package termtext

import (
	"errors"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestName(t *testing.T) {
	for text, want := range map[string]string{
		// Nothing to replace: umlauts in both Unicode forms, other scripts, several spaces.
		"":                          "",
		"src/über  zwei.go":         "src/über  zwei.go",
		"u\u0308ber.go":             "u\u0308ber.go",
		" 日本語/файл (1) <a>&'\".ts ": " 日本語/файл (1) <a>&'\".ts ",
		"a\uFFFDb":                  "a\uFFFDb",

		"b\x1b[2Jx.go":     "b\uFFFD[2Jx.go",
		"c\nComposite 10":  "c\uFFFDComposite 10",
		"c\r\n\tx":         "c\uFFFD\uFFFD\uFFFDx",
		"d\u202egpj.go":    "d\uFFFDgpj.go",
		"\u2066a\u2069":    "\uFFFDa\uFFFD", // direction isolates
		"a\u2028b\u2029c":  "a\uFFFDb\uFFFDc",
		"\x00\a\b\x7f":     "\uFFFD\uFFFD\uFFFD\uFFFD",
		"\u009b2J":         "\uFFFD2J",        // the same as ESC [ in one character
		"\x9b2J":           "\uFFFD2J",        // the same as one byte, which is not valid UTF-8
		"a\u00a0b\u3000c":  "a\uFFFDb\uFFFDc", // spaces that are not the normal one
		"zero\u200bwidth":  "zero\uFFFDwidth",
		"\U000e0041hidden": "\uFFFDhidden", // tag character
	} {
		if got := Name(text); got != want {
			t.Errorf("Name(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestMessage(t *testing.T) {
	for text, want := range map[string]string{
		"exit status 1":    "exit status 1",
		"open a  b.go: no": "open a  b.go: no", // spaces in a path stay
		"x does not implement I\n\t\thave M()\n\t\twant M(int)\n": "x does not implement I have M() want M(int)",
		"first \r\n\r\n  second\tthird":                           "first second third",
		"open c\nComposite 10\x1b[2J":                             "open c Composite 10\uFFFD[2J",
	} {
		if got := Message(text); got != want {
			t.Errorf("Message(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestLines(t *testing.T) {
	const text = "a\x1b[2J\r\nb\tc\rd\n\n  e  f\u202e\n"
	const want = "a\uFFFD[2J\nb    c\uFFFDd\n\n  e  f\uFFFD\n"
	if got := Lines(text); got != want {
		t.Errorf("Lines(%q) = %q, want %q", text, got, want)
	}
}

func TestYAMLError(t *testing.T) {
	var into struct {
		A, B int
	}
	err := yaml.Unmarshal([]byte("a: \"\\e[2J\\nx\"\nb: \"\u00fc  y\"\n"), &into)
	if err == nil {
		t.Fatal("want an error about two values that are no numbers")
	}
	want := "yaml: unmarshal errors:\n" +
		"  line 1: cannot unmarshal !!str `\uFFFD[2J\uFFFDx` into int\n" +
		"  line 2: cannot unmarshal !!str `\u00fc  y` into int"
	if got := YAMLError(err).Error(); got != want {
		t.Errorf("YAMLError = %q, want %q", got, want)
	}
	if got := YAMLError(errors.New("a\x1b\n b")).Error(); got != "a\uFFFD b" {
		t.Errorf("YAMLError of another error = %q", got)
	}
}
