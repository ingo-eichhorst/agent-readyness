// Package termtext makes text from a scanned repository safe to print in a terminal.
//
// ARS scans repositories of strangers, so file names, identifiers and messages that quote
// them are not trusted. A control character in them could clear the screen, move the cursor
// or hide text, a line break could fake a line of the report, and a direction mark could
// turn the text around. The JSON output does not use this package: it is for programs, and
// the real name belongs there.
package termtext

import (
	"errors"
	"regexp"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Name makes a name, a path or another text of one line printable. Everything that is not a
// visible character or a normal space becomes U+FFFD, one for one, and so do other spaces
// such as a no-break space. The rest stays as it is: nothing is cut, no spaces are joined.
func Name(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsPrint(char) {
			return char
		}
		return unicode.ReplacementChar
	}, text)
}

// lineBreak matches a line break with the white space around it, or a tab.
var lineBreak = regexp.MustCompile(`\s*\n\s*|\t`)

// Message makes the message of another program or library printable, such as git or the go
// command. It can have several lines and quote names with a line break, and nothing tells
// the two apart. So it becomes one line, with a space for each line break and its indent.
func Message(text string) string {
	return Name(lineBreak.ReplaceAllString(strings.TrimSpace(text), " "))
}

// Lines is like Name but keeps line breaks, and four spaces stand for a tab. It is for text
// whose own line breaks matter; names in it have to go through Name before.
func Lines(text string) string {
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\t", "    ").Replace(text), "\n")
	for i, line := range lines {
		lines[i] = Name(line)
	}
	return strings.Join(lines, "\n")
}

// YAMLError makes the text of an error of the yaml package printable. Such an error quotes
// keys and values as they are. If it lists several mistakes, each keeps its own line.
func YAMLError(err error) error {
	var mistakes *yaml.TypeError
	if !errors.As(err, &mistakes) {
		return errors.New(Message(err.Error()))
	}
	printable := &yaml.TypeError{}
	for _, mistake := range mistakes.Errors {
		printable.Errors = append(printable.Errors, Name(mistake))
	}
	return printable
}
