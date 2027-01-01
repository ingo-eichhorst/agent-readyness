package c4

import (
	"strings"
	"testing"
)

func TestDocExamples(t *testing.T) {
	tests := []struct {
		name    string
		ending  string
		content string
		want    []string // a part of each example
	}{
		{"fenced block", ".markdown", "Use:\n\n```go\nrun()\n```\n", []string{"run()"}},
		{"fence that stays open", ".md", "Use:\n\n```go\nrun()\n", nil},
		{"rst markup in Markdown", ".md", "Use::\n\n    run()\n\n>>> quoted\n", nil},

		{"literal block", ".rst", "Install with pip::\n\n    pip install it\n\nDone.\n", []string{"pip install it"}},
		{"two colons alone", ".rst", "Install:\n\n::\n\n  pip install it\n", []string{"pip install it"}},
		{"literal block after a link", ".rst", "Install from `PyPI <https://pypi.org>`_::\n\n\tpip install it\n", []string{"pip install it"}},
		{"Windows line ends", ".rst", "Use::\r\n\r\n    run()\r\n", []string{"run()"}},
		{"code-block", ".rst", ".. code-block:: python\n   :linenos:\n\n   run()\n", []string{"run()"}},
		{"code", ".rst", ".. code:: sh\n\n    $ run\n\n    $ stop\n\nText\n\n.. code::\n\n    more\n", []string{"$ stop", "more"}},
		{"code in a note", ".rst", ".. note::\n\n   Mind this:\n\n   .. code-block:: sh\n\n      run\n", []string{"run"}},
		{"space before the colons", ".rst", ".. code-block :: sh\n\n   run\n", []string{"run"}},
		{"tab after the dots", ".rst", "..\tcode:: sh\n\n   run\n", []string{"run"}},
		{"code below a link target", ".rst", ".. _install:\n\n   Install::\n\n      pip install it\n", []string{"pip install it"}},
		{"doctest lines", ".rst", "Try it:\n\n>>> 1 + 1\n2\n\nText\n", []string{">>> 1 + 1\n2"}},
		{"doctest directive", ".rst", ".. doctest:: example\n\n    >>> 1 + 1\n    2\n", []string{">>> 1 + 1"}},
		{"no code after the colons", ".rst", "Note well::\n\nNothing is indented.\n", nil},
		{"directives without code", ".rst", ".. contents::\n\n.. image:: a.png\n   :alt: text\n\n.. note::\n\n   Only text\n", nil},
		{"code in a comment", ".rst", ".. Hidden\n\n   Use::\n\n       run()\n", nil},
		{"empty code-block", ".rst", ".. code-block:: python\n\nText\n", nil},
		{"fences in rst", ".rst", "```\nrun()\n```\n", nil},

		{"source block", ".adoc", "[source,java]\n----\nrun();\n----\n", []string{"run();"}},
		{"short form and title", ".adoc", "[,ruby]\n.Start\n----\nrun\n----\n", []string{"run"}},
		{"source block right after text", ".adoc", "Like this:\n[source]\n----\nrun\n----\n", []string{"run"}},
		{"fence in AsciiDoc", ".adoc", "```go\nrun()\n```\n", []string{"run()"}},
		{"listing without source", ".adoc", "----\noutput\n----\n", nil},
		{"source for another block", ".adoc", "[source]\nrun()\n\n----\noutput\n----\n", nil},
		{"underlined title", ".adoc", "[source]\nUsage\n-----\n\nText\n\n-----\n", nil},
		{"paragraph as long as the block line", ".adoc", "Install the\ntool:\n-----\nrun\n-----\n\n[source,js]\n----\nrun()\n----\n", []string{"run()"}},
		{"title below an anchor", ".adoc", "[[usage]]\nUsage\n-----\n\n[source]\n----\nrun\n----\n", []string{"run"}},
		{"source in a comment", ".adoc", "////\n[source]\n----\nrun\n----\n////\n", nil},

		{"Markdown without an ending", "", "Use:\n\n```\nrun()\n```\n", []string{"run()"}},
		{"rst without an ending", "", "Use::\n\n    run()\n", []string{"run()"}},
		{"rst in .txt", ".txt", ">>> 1 + 1\n2\n", []string{">>> 1 + 1"}},
		{"plain text", ".txt", "Only text, with an example:\n\n    run()\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := docExamples(tt.ending, tt.content)
			if len(got) != len(tt.want) {
				t.Fatalf("examples = %q, want %d", got, len(tt.want))
			}
			for i, part := range tt.want {
				if !strings.Contains(got[i], part) {
					t.Errorf("example %d = %q, want %q in it", i, got[i], part)
				}
			}
		})
	}
}

func TestCountDocWords(t *testing.T) {
	tests := []struct {
		name    string
		ending  string
		content string
		want    int
	}{
		// Markdown and plain text count as before: every group of characters.
		{"Markdown", ".md", "# My project\n\n- one\n- two\n", 7},
		{"Markdown, long ending", ".markdown", "# My project\n", 3},
		{"plain text", ".txt", "Title\n=====\n", 2},
		{"no ending", "", "Title\n=====\n", 2},

		{"rst title and bullets", ".rst", "=======\nProject\n=======\n\n* one\n* two\n", 3},
		{"rst link", ".rst", "See `the manual <https://example.org/a>`_ or `this\n<https://example.org/b>`__.\n", 5},
		{"rst address that is the text", ".rst", "Mail <me@example.org> or https://example.org\n", 4},
		{"rst badges", ".rst", "|build| |docs|_\n\n.. |build| image:: https://example.org/b.svg\n   :alt: build status\n.. |docs| image:: d.svg\n\nText\n", 1},
		{"rst image", ".rst", ".. image:: a.svg\n   :alt: some text\n   :target: https://example.org\n\nText\n", 1},
		{"rst figure keeps its caption", ".rst", ".. figure:: a.svg\n   :alt: some text\n\n   The caption\n", 2},
		{"rst comment and link target", ".rst", ".. a comment\n   on two lines\n\n.. _name: https://example.org\n\nText\n", 1},
		{"rst empty comment hides nothing", ".rst", "..\n\n    Two words\n", 2},
		{"rst badge with a space", ".rst", "|Build Status| |docs|\n", 0},
		{"rst address on its own line", ".rst", ".. _name:\n   https://example.org\n\nText\n", 1},
		{"rst footnote", ".rst", ".. [1] Two words\n", 2},
		{"rst note", ".rst", ".. note:: Mind this\n\n   Two words\n", 4},
		{"rst raw HTML", ".rst", ".. raw:: html\n\n   <p>hidden words</p>\n\nText\n", 1},
		{"rst code", ".rst", ".. code-block:: python\n   :linenos:\n\n   import this\n\nRun::\n\n   make all\n", 5},
		{"rst table", ".rst", "+-----+-----+\n| one | two |\n+=====+=====+\n| 1   | 2   |\n+-----+-----+\n", 4},
		{"rst in another script", ".rst", "Простой текст\n=============\n", 2},

		{"adoc title and options", ".adoc", "= Project\n:toc: macro\n:!sectnums:\n\ntoc::[]\n\n* one\n** two\n", 3},
		{"adoc underlined title", ".adoc", "Usage\n-----\n\nSome text\n", 3},
		{"adoc comments", ".adoc", "// one\nText\n////\ntwo\n////\n", 1},
		{"adoc images", ".adoc", "image::a.png[Some text]\n\nimage:b.svg[Build Status,link=x] Text\n", 1},
		{"adoc code", ".adoc", "[source,c]\n----\n// a comment\nint x;\n----\n", 4},
		{"adoc raw HTML", ".adoc", "++++\n<p>hidden words</p>\n++++\nText\n", 1},
		{"adoc block that stays open", ".adoc", "----\none two\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := countDocWords(tt.ending, tt.content); got != tt.want {
				t.Errorf("words = %d, want %d", got, tt.want)
			}
		})
	}
}

// Markup that is cut off or odd must not lead to a panic.
func TestMarkup_OddInput(t *testing.T) {
	for _, content := range []string{
		"", "\n", "..", ".. ", ".. code::", ".. code::\n   :a:", "::", "::\n", "::\n\n", ">>>", ">>> ",
		"----", "[source]", "[source]\n----", "```", "////", "++++", "a\n-", "\ufeff", "\ufeff..", "\t::\n\n\t\t", "-----\n-----", "é\n----\n",
	} {
		for _, ending := range docEndings {
			countDocWords(ending, content)
			docExamples(ending, content)
		}
	}
}
