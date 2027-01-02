package c4

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// countDocWords counts the words of a documentation file with the given ending.
//
// In .rst and .adoc the markup does not count: title underlines, bullets, table borders,
// comments, options, the addresses of named links, and images with their texts. Code
// counts, as it does in Markdown. In all other files every group of characters between
// spaces is a word.
func countDocWords(ending, content string) int {
	switch ending {
	case ".rst":
		text, _ := parseRST(content)
		return countTextWords(text)
	case ".adoc":
		text, _ := parseAsciiDoc(content)
		return countTextWords(text)
	default:
		return countWords(content)
	}
}

// docExamples returns the code examples in a documentation file with the given ending.
// Nothing says how a file without an ending or with .txt is written, so Markdown and
// reStructuredText both count there.
func docExamples(ending, content string) []string {
	var examples []string
	switch ending {
	case ".md", ".markdown":
		examples = extractCodeBlocks(content)
	case ".rst":
		_, examples = parseRST(content)
	case ".adoc":
		_, examples = parseAsciiDoc(content)
	default:
		if examples = extractCodeBlocks(content); len(examples) == 0 {
			_, examples = parseRST(content)
		}
	}
	return examples
}

// countTextWords counts the words that have at least one letter or digit.
func countTextWords(text string) int {
	words := 0
	for word := range strings.FieldsSeq(text) {
		if strings.ContainsFunc(word, isWordChar) {
			words++
		}
	}
	return words
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

var (
	// rstExplicit matches the start of everything that is not simply text: "..".
	rstExplicit = regexp.MustCompile(`^\.\.(\s|$)`)
	// rstDirective matches ".. name:: argument".
	rstDirective = regexp.MustCompile(`^\.\.\s+([\w.+:-]*\w) ?::(?:\s+(.*))?$`)
	// rstTarget matches a link target, ".. _name: address" or ".. __: address".
	rstTarget = regexp.MustCompile(`^\.\.\s+_`)
	// rstFootnote matches the label of a footnote or citation, ".. [1]".
	rstFootnote = regexp.MustCompile(`^\.\.\s+\[[^\]]+\]`)
	// rstOption matches an option of a directive, ":alt: text".
	rstOption = regexp.MustCompile(`^\s+:[^:]+:(\s|$)`)
	// rstLinkTarget matches the address in "`text <address>`_".
	rstLinkTarget = regexp.MustCompile("([^`\\s])\\s*<[^<>]*>(`__?)")
	// rstSubstitution matches "|name|", which nearly always stands for a badge.
	rstSubstitution = regexp.MustCompile(`(?m)(^|\s)\|[^\s|]([^|\n]*[^\s|])?\|_{0,2}`)
)

var (
	rstCodeDirectives = []string{"code", "code-block", "sourcecode"}
	// rstFileDirectives have a path or an address as argument, and no text.
	rstFileDirectives = []string{"image", "figure", "include", "literalinclude"}
)

// parseRST splits a reStructuredText file into its text, which includes the code but not
// the markup, and its code examples: literal blocks after "::", code directives and
// doctest lines. Literal blocks that are quoted instead of indented are only text.
func parseRST(content string) (text string, examples []string) {
	lines := splitLines(content)
	var kept []string
	for pos := 0; pos < len(lines); {
		line := lines[pos]
		trimmed := strings.TrimSpace(line)
		next := pos + 1
		switch {
		case rstExplicit.MatchString(trimmed):
			words, example, end := parseRSTExplicit(lines, pos)
			kept = append(kept, words)
			if strings.TrimSpace(example) != "" {
				kept = append(kept, example)
				examples = append(examples, example)
			}
			next = end
		case trimmed == ">>>" || strings.HasPrefix(trimmed, ">>> "):
			for next < len(lines) && strings.TrimSpace(lines[next]) != "" {
				next++
			}
			examples = append(examples, strings.Join(lines[pos:next], "\n"))
			kept = append(kept, lines[pos:next]...)
		case strings.HasSuffix(trimmed, "::") && next < len(lines) && strings.TrimSpace(lines[next]) == "":
			kept = append(kept, line)
			next = indentedEnd(lines, pos)
			if block := strings.Join(lines[pos+1:next], "\n"); strings.TrimSpace(block) != "" {
				examples = append(examples, block)
				kept = append(kept, block)
			}
		default:
			kept = append(kept, line)
		}
		pos = next
	}
	text = strings.Join(kept, "\n")
	text = rstLinkTarget.ReplaceAllString(text, "$1$2")
	return rstSubstitution.ReplaceAllString(text, "$1"), examples
}

// parseRSTExplicit reads the markup that starts with ".." in line pos. It returns the
// words in it, the code if it is a code directive, and the line to go on with. That is
// the next line if the body is normal text, as in a note.
func parseRSTExplicit(lines []string, pos int) (words, example string, next int) {
	trimmed := strings.TrimSpace(lines[pos])
	if label := rstFootnote.FindString(trimmed); label != "" {
		return trimmed[len(label):], "", pos + 1
	}
	if rstTarget.MatchString(trimmed) {
		// Its address can go on, but only up to a blank line.
		limit := indentation(lines[pos])
		next = pos + 1
		for next < len(lines) && strings.TrimSpace(lines[next]) != "" && indentation(lines[next]) > limit {
			next++
		}
		return "", "", next
	}
	directive := rstDirective.FindStringSubmatch(trimmed)
	if directive == nil {
		// A comment or a substitution. ".." alone hides nothing if a blank line follows.
		if trimmed == ".." && pos+1 < len(lines) && strings.TrimSpace(lines[pos+1]) == "" {
			return "", "", pos + 1
		}
		return "", "", indentedEnd(lines, pos)
	}

	name, argument := strings.ToLower(directive[1]), directive[2]
	body := pos + 1
	for body < len(lines) && rstOption.MatchString(lines[body]) {
		body++
	}
	switch {
	case slices.Contains(rstCodeDirectives, name):
		end := max(body, indentedEnd(lines, pos))
		return "", strings.Join(lines[body:end], "\n"), end
	case name == "raw":
		return "", "", indentedEnd(lines, pos)
	case slices.Contains(rstFileDirectives, name):
		return "", "", body
	default:
		return argument, "", body
	}
}

// indentedEnd returns the first line after pos that is neither blank nor indented more
// than line pos.
func indentedEnd(lines []string, pos int) int {
	limit := indentation(lines[pos])
	end := pos + 1
	for end < len(lines) && (strings.TrimSpace(lines[end]) == "" || indentation(lines[end]) > limit) {
		end++
	}
	return end
}

// indentation returns the column of the first character. A tab goes to the next multiple
// of eight, as in reStructuredText.
func indentation(line string) int {
	const tabWidth = 8
	column := 0
	for _, r := range line {
		switch r {
		case ' ':
			column++
		case '\t':
			column += tabWidth - column%tabWidth
		default:
			return column
		}
	}
	return column
}

var (
	// adocSource matches "[source,go]" and its short form "[,go]".
	adocSource = regexp.MustCompile(`^\[(source\b|\s*,).*\]$`)
	// adocDelimiter matches the first line of a block whose content is not AsciiDoc.
	adocDelimiter = regexp.MustCompile("^(-{4,}|\\.{4,}|\\+{4,}|/{4,}|```.*)$")
	// adocBlockTitle matches ".Title", which stands above a block.
	adocBlockTitle = regexp.MustCompile(`^\.[^\s.]`)
	// adocMarkup matches lines without text: "[attributes]", ":name: value", "// comment",
	// "image::address[]" and "include::file[]".
	adocMarkup = regexp.MustCompile(`^(\[.*\]|:!?[\w-]+!?:(\s.*)?|//([^/].*)?|[\w-]+::\S*\[.*\])$`)
	// adocImage matches an image within a line.
	adocImage = regexp.MustCompile(`image:[^\s\[]+\[[^\]]*\]`)
)

// parseAsciiDoc splits an AsciiDoc file into its text, which includes the code but not
// the markup, and its code examples: "----" blocks below [source], and "```" blocks.
func parseAsciiDoc(content string) (text string, examples []string) {
	lines := splitLines(content)
	var kept []string
	source := false // [source] stands above
	for pos := 0; pos < len(lines); pos++ {
		line := strings.TrimRight(lines[pos], " \t")
		switch {
		case adocDelimiter.MatchString(line) && !underlinesTitle(lines, pos):
			end := adocBlockEnd(lines, pos)
			block := strings.Join(lines[pos+1:end], "\n")
			isExample := line[0] == '`' || line[0] == '-' && source
			if isExample && strings.TrimSpace(block) != "" {
				examples = append(examples, block)
			}
			if line[0] != '/' && line[0] != '+' { // comments and raw HTML
				kept = append(kept, block)
			}
			pos = end
			source = false
		case adocSource.MatchString(line):
			source = true
		case line != "" && !adocMarkup.MatchString(line):
			kept = append(kept, line)
			source = source && adocBlockTitle.MatchString(line)
		}
	}
	return adocImage.ReplaceAllString(strings.Join(kept, "\n"), " "), examples
}

// underlinesTitle reports whether line pos is no block delimiter but belongs to the title
// above it, as in "Usage" over "-----". Like Asciidoctor, it compares the lengths, and a
// title cannot be the last line of a longer paragraph.
func underlinesTitle(lines []string, pos int) bool {
	underline := strings.TrimRight(lines[pos], " \t")
	if pos == 0 || underline[0] != '-' && underline[0] != '+' {
		return false
	}
	title := strings.TrimRight(lines[pos-1], " \t")
	if !strings.ContainsFunc(title, isWordChar) || adocMarkup.MatchString(title) || adocBlockTitle.MatchString(title) {
		return false
	}
	if pos > 1 && !endsParagraph(strings.TrimRight(lines[pos-2], " \t")) {
		return false
	}
	difference := utf8.RuneCountInString(title) - len(underline)
	return -1 <= difference && difference <= 1
}

// endsParagraph reports whether the next line of an AsciiDoc file starts something new.
func endsParagraph(line string) bool {
	return line == "" || adocMarkup.MatchString(line) || adocDelimiter.MatchString(line)
}

// adocBlockEnd returns the line that closes the block opened in line pos, or the number
// of lines if it stays open.
func adocBlockEnd(lines []string, pos int) int {
	closing := strings.TrimRight(lines[pos], " \t")
	if strings.HasPrefix(closing, "```") {
		closing = "```"
	}
	for end := pos + 1; end < len(lines); end++ {
		if strings.TrimRight(lines[end], " \t") == closing {
			return end
		}
	}
	return len(lines)
}

// splitLines splits a text file into lines, without the byte order mark and the "\r" of
// Windows files.
func splitLines(content string) []string {
	content = strings.TrimPrefix(content, "\ufeff")
	return strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
}
