package c3

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
	"github.com/ingo-eichhorst/agent-readyness/internal/discovery"
	"github.com/ingo-eichhorst/agent-readyness/internal/parser"
	"github.com/ingo-eichhorst/agent-readyness/pkg/types"
)

// project maps file names to their content.
type project map[string]string

// write creates the files of the project below root.
func (p project) write(t *testing.T, root string) {
	t.Helper()
	for name, content := range p {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// targets writes the project to disk and returns its files the way a scan sees them.
// It goes through file discovery, which decides whether a file is read at all.
func (p project) targets(t *testing.T) []*types.AnalysisTarget {
	t.Helper()
	root := t.TempDir()
	p.write(t, root)
	scan, err := discovery.NewWalker().Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	var targets []*types.AnalysisTarget
	for _, lang := range []types.Language{types.LangPython, types.LangTypeScript} {
		target := &types.AnalysisTarget{Language: lang, RootDir: root}
		for _, file := range scan.Files {
			if file.Language == lang && file.Class != types.ClassExcluded {
				target.Files = append(target.Files, types.SourceFile{
					Path: file.Path, RelPath: file.RelPath, Language: lang, Class: file.Class,
				})
			}
		}
		if len(target.Files) > 0 {
			targets = append(targets, target)
		}
	}
	return targets
}

// analyze runs the C3 analyzer on the project.
func (p project) analyze(t *testing.T) *types.C3Metrics {
	t.Helper()
	return analyzeC3(t, p.targets(t))
}

func analyzeC3(t *testing.T, targets []*types.AnalysisTarget) *types.C3Metrics {
	t.Helper()
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("NewTreeSitterParser: %v", err)
	}
	defer tsParser.Close()
	result, err := NewC3Analyzer(tsParser).Analyze(targets)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return result.Metrics["c3"].(*types.C3Metrics)
}

// imports returns the forward edges of the graph of a project in one language.
func (p project) imports(t *testing.T) map[string][]string {
	t.Helper()
	tsParser, err := parser.NewTreeSitterParser()
	if err != nil {
		t.Fatalf("NewTreeSitterParser: %v", err)
	}
	defer tsParser.Close()
	targets := p.targets(t)
	if len(targets) != 1 {
		t.Fatalf("got %d targets, want files in exactly one language", len(targets))
	}
	parsed, err := tsParser.ParseTargetFiles(targets[0])
	if err != nil {
		t.Fatalf("ParseTargetFiles: %v", err)
	}
	defer parser.CloseAll(parsed)

	var graph *shared.ImportGraph
	if targets[0].Language == types.LangPython {
		graph = pyBuildImportGraph(parsed)
	} else {
		graph = tsBuildImportGraph(parsed, targets[0].RootDir)
	}
	return graph.Forward
}

// allocatedBy returns how many bytes work allocates. Unlike its time, this does not depend
// on the machine or on what else runs there. No test in this package runs in parallel.
func allocatedBy(work func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// TestC3_ImportGraphDefects holds the table in section 4 of issue #94, row by row,
// with the value of its "Expected cycles" column.
func TestC3_ImportGraphDefects(t *testing.T) {
	tests := []struct {
		name  string
		files project
		want  [][]string
	}{
		{
			"Python: relative imports",
			project{
				"pkg/__init__.py": "",
				"pkg/a.py":        "from .b import g\n",
				"pkg/b.py":        "from .a import f\n",
			},
			[][]string{{"pkg/a.py", "pkg/b.py"}},
		},
		{
			"Python: from package import module",
			project{
				"pkg/__init__.py": "",
				"pkg/a.py":        "from pkg import b\n",
				"pkg/b.py":        "from pkg import a\n",
			},
			[][]string{{"pkg/a.py", "pkg/b.py"}},
		},
		{
			"TypeScript: export from",
			project{
				"a.ts": `export {g} from "./b"`,
				"b.ts": `import {f} from "./a"`,
			},
			[][]string{{"a.ts", "b.ts"}},
		},
		{
			"TypeScript: paths in tsconfig.json",
			project{
				"tsconfig.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"@/*": ["src/*"]}}}`,
				"src/a.ts":      `import {g} from "@/b"`,
				"src/b.ts":      `import {f} from "@/a"`,
			},
			[][]string{{"src/a.ts", "src/b.ts"}},
		},
		{
			"two loops through three files are one group",
			project{
				"a.ts": `import "./b"`,
				"b.ts": `import "./c"`,
				"c.ts": `import "./a"; import "./b"`,
			},
			[][]string{{"a.ts", "b.ts", "c.ts"}},
		},
		{
			"TypeScript: cycle through a test file",
			project{
				"a.ts":      `import "./a.test"`,
				"a.test.ts": `import "./a"`,
			},
			nil,
		},
		{
			"Python: cycle through a test file",
			project{
				"a.py":      "import test_a\n",
				"test_a.py": "import a\n",
			},
			nil,
		},
		{
			"Python: imports in __init__.py",
			project{
				"pkg/__init__.py": "from .a import f\n",
				"pkg/a.py":        "from pkg import VERSION\n",
			},
			[][]string{{"pkg/__init__.py", "pkg/a.py"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.files.analyze(t).CircularDeps; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("CircularDeps = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestC3_ImportGraphLayouts holds the layouts that the first version of the graph left
// out. In each, two files import each other.
func TestC3_ImportGraphLayouts(t *testing.T) {
	tests := []struct {
		name  string
		files project
		want  []string
	}{
		{
			"Python: a package below src that uses its own name",
			project{
				"src/pkg/__init__.py": "",
				"src/pkg/a.py":        "from pkg.b import g\n",
				"src/pkg/b.py":        "import pkg.a\n",
			},
			[]string{"src/pkg/a.py", "src/pkg/b.py"},
		},
		{
			"TypeScript: aliases only in a referenced config, as Vite writes them",
			project{
				"tsconfig.json":      `{"files": [], "references": [{"path": "./tsconfig.node.json"}, {"path": "./tsconfig.app.json"}]}`,
				"tsconfig.node.json": `{"compilerOptions": {"noEmit": true}, "include": ["vite.config.ts"]}`,
				"tsconfig.app.json":  `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "include": ["src"]}`,
				"src/a.ts":           `import {g} from "@/b"`,
				"src/b.ts":           `import {f} from "@/a"`,
			},
			[]string{"src/a.ts", "src/b.ts"},
		},
		{
			"TypeScript: import()",
			project{"a.ts": `const {g} = await import("./b")`, "b.ts": `export const f = () => import("./a")`},
			[]string{"a.ts", "b.ts"},
		},
		{
			"TypeScript: import x = require()",
			project{"a.ts": `import b = require("./b")`, "b.ts": `import a = require("./a")`},
			[]string{"a.ts", "b.ts"},
		},
		{
			"TypeScript: a .d.ts file by its bare name",
			project{"a.d.ts": `import type {G} from "./b"`, "b.d.ts": `import type {F} from "./a.js"`},
			[]string{"a.d.ts", "b.d.ts"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metrics := tt.files.analyze(t)
			if got, want := metrics.CircularDeps, [][]string{tt.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("CircularDeps = %v, want %v", got, want)
			}
			if got := metrics.ModuleFanout.Avg; got != 1 {
				t.Errorf("ModuleFanout.Avg = %v, want 1", got)
			}
		})
	}
}

func TestPyBuildImportGraph_Resolution(t *testing.T) {
	tests := []struct {
		name  string
		files project
		want  map[string][]string
	}{
		{
			"dots count from the package of the file",
			project{
				"pkg/__init__.py": "", "pkg/top.py": "", "pkg/sub/__init__.py": "from .x import X\nfrom ..top import T\n",
				"pkg/sub/x.py": "from . import y\nfrom .. import top\n", "pkg/sub/y.py": "from ..sub.x import X\n",
			},
			map[string][]string{
				"pkg/sub/__init__.py": {"pkg/sub/x.py", "pkg/top.py"},
				"pkg/sub/x.py":        {"pkg/sub/y.py", "pkg/top.py"},
				"pkg/sub/y.py":        {"pkg/sub/x.py"},
			},
		},
		{
			"each name is looked up on its own",
			project{"pkg/__init__.py": "VERSION = 1\n", "pkg/b.py": "", "pkg/a.py": "from pkg import b as other, VERSION\n"},
			map[string][]string{"pkg/a.py": {"pkg/__init__.py", "pkg/b.py"}},
		},
		{
			"spaces around the dots",
			project{"pkg/a.py": "from . b import f\nfrom pkg . c import g\n", "pkg/b.py": "", "pkg/c.py": ""},
			map[string][]string{"pkg/a.py": {"pkg/b.py", "pkg/c.py"}},
		},
		{
			"wildcard means the package",
			project{"pkg/__init__.py": "", "pkg/b.py": "", "main.py": "from pkg import *\n"},
			map[string][]string{"main.py": {"pkg/__init__.py"}},
		},
		{
			"package without __init__.py",
			project{"pkg/b.py": "", "pkg/a.py": "from . import b\n"},
			map[string][]string{"pkg/a.py": {"pkg/b.py"}},
		},
		{
			"the scanned root is a package",
			project{"__init__.py": "from .a import f\n", "a.py": "from . import VERSION, b\n", "b.py": ""},
			map[string][]string{"__init__.py": {"a.py"}, "a.py": {"__init__.py", "b.py"}},
		},
		{
			"an import that leaves the scanned root finds nothing",
			project{"a.py": "from .. import b\nfrom ..b import f\n", "b.py": ""},
			map[string][]string{},
		},
		{
			"an import inside a function counts",
			project{"a.py": "def f():\n    import b\n", "b.py": ""},
			map[string][]string{"a.py": {"b.py"}},
		},
		{
			"third-party names find nothing",
			project{"pkg/a.py": "import os\nfrom numpy import b\n", "pkg/b.py": ""},
			map[string][]string{},
		},
		{
			"src: a package is found from its files and from those next to src",
			project{
				"src/pkg/__init__.py": "", "src/pkg/a.py": "from pkg import b, VERSION\n", "src/pkg/b.py": "", "src/single.py": "import pkg.b as b\n",
				"examples/demo.py": "import os, single\nfrom pkg import *\n", "setup.py": "from pkg.b import f\n",
			},
			map[string][]string{
				"src/pkg/a.py": {"src/pkg/__init__.py", "src/pkg/b.py"}, "src/single.py": {"src/pkg/b.py"},
				"examples/demo.py": {"src/single.py", "src/pkg/__init__.py"}, "setup.py": {"src/pkg/b.py"},
			},
		},
		{
			"src: a file in it looks there first, every other file at the scanned root",
			project{
				"src/a.py": "import util\nimport tool\n", "src/util.py": "", "util.py": "", "tool.py": "",
				"main.py": "import util\n",
			},
			map[string][]string{"src/a.py": {"src/util.py", "tool.py"}, "main.py": {"util.py"}},
		},
		{
			"src: a script finds the modules in its own folder first",
			project{"src/util.py": "", "scripts/util.py": "", "scripts/run.py": "import util\n", "docs/run.py": "import util\n"},
			map[string][]string{"docs/run.py": {"src/util.py"}},
		},
		{
			"src: a module in a folder closer to the file comes first",
			project{
				"src/util.py": "", "src/train/main.py": "from util import f\n", "src/train/util.py": "", // a script in src
				"src/part/x.py": "", "scripts/run.py": "from part.x import f\n", "scripts/part/x.py": "", // no __init__.py
				"app/handlers/h.py": "import util\n", "app/util.py": "",
			},
			map[string][]string{},
		},
		{
			"src: a module in the package of the file, or in a folder of the same name, does not come first",
			project{
				"src/pkg/__init__.py": "", "src/pkg/pkg.py": "", "src/pkg/a.py": "from pkg.b import f\n", "src/pkg/b.py": "",
				"tests/pkg/helpers.py": "from pkg.b import f\n",
			},
			map[string][]string{"src/pkg/a.py": {"src/pkg/b.py"}, "tests/pkg/helpers.py": {"src/pkg/b.py"}},
		},
		{
			"src: projects in one repository do not see each other's",
			project{
				"one/src/pkg/a.py": "from pkg.b import f\n", "one/src/pkg/b.py": "", "two/src/pkg/b.py": "",
				"two/demo.py": "import pkg.b\n", "three.py": "import pkg.b\n",
			},
			map[string][]string{"one/src/pkg/a.py": {"one/src/pkg/b.py"}, "two/demo.py": {"two/src/pkg/b.py"}},
		},
		{
			"src: a relative import does not look there",
			project{"a.py": "from .pkg import b\n", "src/pkg/b.py": ""},
			map[string][]string{},
		},
		{
			"src with an __init__.py is a package itself",
			project{"src/__init__.py": "", "src/a.py": "import logging\nfrom src import b\n", "src/b.py": "", "src/logging.py": ""},
			map[string][]string{"src/a.py": {"src/b.py"}},
		},
		{
			"src that is imported by its own name is a package itself",
			project{
				"src/a.py": "from datasets import load\n", "src/datasets/own.py": "",
				"main.py": "import src.a\n",
			},
			map[string][]string{"main.py": {"src/a.py"}},
		},
		{
			"src that is an imported name is a package itself",
			project{
				"one/a.py": "from . import src\n", "one/src/a.py": "import yaml\n", "one/src/yaml.py": "",
				"two/src/a.py": "import yaml\n", "two/src/yaml.py": "", "main.py": "from two import src\n",
			},
			map[string][]string{},
		},
		{
			"src with relative imports in its own files is a package itself",
			project{
				"one/src/a.py": "from datasets import own\nfrom . import b\n", "one/src/b.py": "", "one/src/datasets/own.py": "",
				"two/src/a.py": "from datasets import own\n", "two/src/datasets/own.py": "",
				"two/src/datasets/sub/c.py": "from ..own import f\n",
			},
			map[string][]string{
				"one/src/a.py": {"one/src/b.py"}, "two/src/a.py": {"two/src/datasets/own.py"},
				"two/src/datasets/sub/c.py": {"two/src/datasets/own.py"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.files.imports(t); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("imports = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTsBuildImportGraph_Resolution(t *testing.T) {
	tests := []struct {
		name  string
		files project
		want  map[string][]string
	}{
		{
			"every form of re-export",
			project{
				"a.ts": "export * from './b'\nexport * as ns from './c'\nexport type {D} from './d'\nexport const own = 1\n",
				"b.ts": "", "c.ts": "", "d.ts": "",
			},
			map[string][]string{"a.ts": {"b.ts", "c.ts", "d.ts"}},
		},
		{
			"a folder means its index file, also at the root",
			project{"index.ts": "", "lib/index.ts": "import '..'\n", "a.ts": "import '.'\nimport './lib'\n"},
			map[string][]string{"a.ts": {"index.ts", "lib/index.ts"}, "lib/index.ts": {"index.ts"}},
		},
		{
			"calls of import and require, also in types, with a fixed path",
			project{
				"a.ts": "import(/* webpackChunkName: 'b' */ './b').then()\nimport(`./c`)\nlet d: typeof import('./d')\n" +
					"type E = import('./e').E\nrequire(`./f`)\nimport type g = require('./g')\n",
				"b.ts": "", "c.ts": "", "d.ts": "", "e.ts": "", "f.ts": "", "g.ts": "",
			},
			map[string][]string{"a.ts": {"b.ts", "c.ts", "d.ts", "e.ts", "f.ts", "g.ts"}},
		},
		{
			"calls with a path that is put together, and of other functions",
			project{
				"a.ts": "import('./' + b)\nimport(`./${b}`)\nload('./b')\nimport(b)\nimport(b, './b')\nimport.meta.glob('./b')\n",
				"b.ts": "", "index.ts": "",
			},
			map[string][]string{},
		},
		{
			".d.ts comes after .ts and .tsx and before a folder",
			project{
				"a.ts":     "import './one'\nimport './two.js'\nimport './three'\nimport './four'\nimport './five.d'\nimport './six.css'\n",
				"one.d.ts": "", "one.ts": "", "two.d.ts": "", "two.tsx": "", "three.d.ts": "", "three/index.ts": "",
				"four/index.d.ts": "", "five.d.ts": "", "five.ts": "", "six.css.d.ts": "", "six.ts": "",
			},
			map[string][]string{"a.ts": {"one.ts", "two.tsx", "three.d.ts", "four/index.d.ts", "five.d.ts", "six.css.d.ts"}},
		},
		{
			"an ending is part of the name unless it stands for the compiled file",
			project{
				"a.ts":   "import './one.js'\nimport './two.d'\nimport './three.js'\nimport './four/'\nimport './five.d'\n",
				"one.ts": "", "one.js.ts": "", "two.ts": "", "three/index.d.ts": "", "four.d.ts": "", "five.d/index.ts": "",
			},
			map[string][]string{"a.ts": {"one.ts", "five.d/index.ts"}},
		},
		{
			"comments, trailing commas and slashes inside strings",
			project{
				"tsconfig.json": "\xef\xbb\xbf{\n  // \"paths\": {}\n  /* block, */ \"compilerOptions\": {\n" +
					"    \"outDir\": \"a\\\"//b\",\n    \"paths\": {\"@/*\": [\"./src/*\",], /* \"x\" */},\n  },\n}\n",
				"src/a.ts": "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/b.ts"}},
		},
		{
			"exact names and the longest pattern win, targets are tried in order",
			project{
				"tsconfig.json": `{"compilerOptions": {"paths": {
					"*": ["./types/*"], "@lib": ["./lib/index.ts"], "@lib/*": ["./gone/*", "./lib/*.js"], "@lib/x/*": ["./x/*"]}}}`,
				"a.ts":         "import '@lib'\nimport '@lib/one'\nimport '@lib/x/two'\nimport 'three'\nimport 'react'\n",
				"lib/index.ts": "", "lib/one.ts": "", "lib/x/two.ts": "", "x/two.ts": "", "types/three.ts": "",
			},
			map[string][]string{"a.ts": {"lib/index.ts", "lib/one.ts", "x/two.ts", "types/three.ts"}},
		},
		{
			"of two patterns that fit equally well the first in the file wins",
			project{
				"tsconfig.json": `{"compilerOptions": {"paths": {"*.gen": ["./gen/*"], "*": ["./src/*"]}}}`,
				"a.ts":          "import 'x.gen'\n", "gen/x.ts": "", "src/x.gen.ts": "",
			},
			map[string][]string{"a.ts": {"gen/x.ts"}},
		},
		{
			"paths start at baseUrl, and baseUrl alone is enough",
			project{
				"tsconfig.json": `{"compilerOptions": {"baseUrl": "./src", "paths": {"~/*": ["util/*"]}}}`,
				"src/a.ts":      "import '~/b'\nimport 'util/c'\n", "src/util/b.ts": "", "src/util/c.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/util/b.ts", "src/util/c.ts"}},
		},
		{
			"baseUrl is not tried after a pattern matched",
			project{
				"tsconfig.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"lib/*": ["gone/*"]}}}`,
				"a.ts":          "import 'lib/b'\n", "lib/b.ts": "",
			},
			map[string][]string{},
		},
		{
			"extends: paths stay relative to the file that declares them",
			project{
				"configs/base.json":          `{"compilerOptions": {"paths": {"#core/*": ["../packages/core/src/*"]}}}`,
				"packages/app/tsconfig.json": `{"extends": "../../configs/base"}`,
				"packages/app/src/a.ts":      "import '#core/b'\n", "packages/core/src/b.ts": "",
			},
			map[string][]string{"packages/app/src/a.ts": {"packages/core/src/b.ts"}},
		},
		{
			"extends: in a list the last entry wins, packages are skipped",
			project{
				"one.json":      `{"compilerOptions": {"paths": {"@/*": ["./one/*"]}}}`,
				"two.json":      `{"compilerOptions": {"paths": {"@/*": ["./two/*"]}}}`,
				"tsconfig.json": `{"extends": ["./one.json", "./two.json", "@tsconfig/node22/tsconfig.json"]}`,
				"a.ts":          "import '@/b'\n", "one/b.ts": "", "two/b.ts": "",
			},
			map[string][]string{"a.ts": {"two/b.ts"}},
		},
		{
			"extends: the name is tried as it is before .json is added",
			project{
				"base.jsonc":    `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`,
				"tsconfig.json": `{"extends": "./base.jsonc"}`,
				"a.ts":          "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"a.ts": {"src/b.ts"}},
		},
		{
			"extends: an empty paths removes the inherited aliases, null keeps them",
			project{
				"base.json":         `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`,
				"one/tsconfig.json": `{"extends": "../base.json", "compilerOptions": {"paths": {}}}`,
				"two/tsconfig.json": `{"extends": "../base.json", "compilerOptions": {"paths": null}}`,
				"one/a.ts":          "import '@/b'\n", "two/a.ts": "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"two/a.ts": {"src/b.ts"}},
		},
		{
			"extends: configs that extend each other end",
			project{
				"tsconfig.json": `{"extends": "./other.json", "compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`,
				"other.json":    `{"extends": "./tsconfig.json"}`,
				"src/a.ts":      "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/b.ts"}},
		},
		{
			"each package uses its nearest tsconfig.json",
			project{
				"tsconfig.json":     `{"compilerOptions": {"paths": {"@/*": ["./*"]}}}`,
				"one/tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`,
				"two/tsconfig.json": `{}`,
				"b.ts":              "", "one/src/b.ts": "", "one/src/a.ts": "import '@/b'\n",
				"two/a.ts": "import '@/b'\n", "three/deep/a.ts": "import '@/b'\n",
			},
			map[string][]string{"one/src/a.ts": {"one/src/b.ts"}, "three/deep/a.ts": {"b.ts"}},
		},
		{
			"a broken tsconfig.json gives no aliases and no error",
			project{"tsconfig.json": `{"compilerOptions": {"paths": "`, "a.ts": "import '@/b'\nimport './b'\n", "b.ts": ""},
			map[string][]string{"a.ts": {"b.ts"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.files.imports(t); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("imports = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestTSConfigs_LargeFile checks that a config that is too large is left out, and that
// a large one within the limit is read once and not again for every import: many imports
// may not need much more memory than a single one.
func TestTSConfigs_LargeFile(t *testing.T) {
	entries := make([]string, 0, 50_000)
	for i := range cap(entries) {
		entries = append(entries, fmt.Sprintf(`"p%05d/*":["x"]`, i))
	}
	config := `{"compilerOptions": {"paths": {"@/*": ["./*"], ` + strings.Join(entries, ",") + `}}}`
	if len(config) > shared.MaxTSConfigBytes {
		t.Fatalf("config has %d bytes, want it within the limit", len(config))
	}
	files := project{"tsconfig.json": config, "b.ts": ""}
	scan := func(thirdParty int) uint64 {
		files["a.ts"] = strings.Repeat("import 'third-party'\n", thirdParty) + "import '@/b'\n"
		return allocatedBy(func() {
			if got, want := files.imports(t), map[string][]string{"a.ts": {"b.ts"}}; !reflect.DeepEqual(got, want) {
				t.Errorf("imports = %v, want %v", got, want)
			}
		})
	}
	one, many := scan(0), scan(500)
	if many > 2*one {
		t.Errorf("allocated %d bytes for 1 import and %d for 501, want about the same", one, many)
	}

	files["tsconfig.json"] += strings.Repeat(" ", shared.MaxTSConfigBytes)
	if got := files.imports(t); len(got) != 0 {
		t.Errorf("imports = %v, want no aliases from a file over the limit", got)
	}
}

// TestC3_ModuleCount checks what the share of modules in cycles is divided by: all source
// files of all languages, also those without imports, and no tests.
func TestC3_ModuleCount(t *testing.T) {
	python := project{
		"pkg/__init__.py": "", "pkg/a.py": "from .b import g\n", "pkg/b.py": "from .a import f\n",
		"pkg/alone.py": "", "tests/test_a.py": "from pkg.a import f\n",
	}
	typescript := project{"src/a.ts": "import './b'\n", "src/b.ts": "import './a'\n", "src/c.ts": "", "src/a.test.ts": "import './a'\n"}
	both := maps.Clone(python)
	maps.Copy(both, typescript)
	for _, tt := range []struct {
		name              string
		files             project
		inCycles, modules int
	}{
		{"Python", python, 2, 4},
		{"TypeScript", typescript, 2, 3},
		{"both", both, 4, 7},
		{"only tests", project{"tests/test_a.py": "x = 1\n"}, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			metrics := tt.files.analyze(t)
			inCycles, pct, ok := metrics.ModulesInCycles()
			if inCycles != tt.inCycles || metrics.ModuleCount != tt.modules || ok != (tt.modules > 0) {
				t.Errorf("got %d of %d (known: %v), want %d of %d", inCycles, metrics.ModuleCount, ok, tt.inCycles, tt.modules)
			}
			if want := float64(100*tt.inCycles) / float64(max(tt.modules, 1)); pct != want {
				t.Errorf("share = %v%%, want %v%%", pct, want)
			}
		})
	}
}

// The evidence names the first groups, so the largest have to come first in every language.
func TestC3_LargestGroupsFirst(t *testing.T) {
	files := project{"ts/a.ts": "import './b'\n", "ts/b.ts": "import './c'\n", "ts/c.ts": "import './a'\n"}
	for pair := range 6 {
		files[fmt.Sprintf("py/x%d.py", pair)] = fmt.Sprintf("from . import y%d\n", pair)
		files[fmt.Sprintf("py/y%d.py", pair)] = fmt.Sprintf("from . import x%d\n", pair)
	}
	groups := files.analyze(t).CircularDeps
	if want := []string{"ts/a.ts", "ts/b.ts", "ts/c.ts"}; len(groups) != 7 || !reflect.DeepEqual(groups[0], want) {
		t.Errorf("CircularDeps = %v, want 7 groups with %v first", groups, want)
	}
}

// TestTSConfigs_LinksInACircle reads a config that extends itself through two symlinks to
// its own folder. Each step doubles the number of paths to the same file.
func TestTSConfigs_LinksInACircle(t *testing.T) {
	root := t.TempDir()
	project{"tsconfig.json": `{"extends": ["./a/tsconfig.json", "./b/tsconfig.json"], "compilerOptions": {"baseUrl": "src"}}`}.write(t, root)
	for _, link := range []string{"a", "b"} {
		if err := os.Symlink(".", filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	found := make(chan string, 1)
	go func() { found <- newTSConfigs(root).nearest(".").aliases.baseURL }()
	select {
	case baseURL := <-found:
		if want := filepath.Join(root, "src"); baseURL != want {
			t.Errorf("baseUrl = %q, want %q", baseURL, want)
		}
	case <-time.After(time.Minute):
		t.Fatal("reading the config does not end")
	}
}

// TestC3_SameResultEveryRun scans a project where ties and several groups leave room
// for the random order of Go maps.
func TestC3_SameResultEveryRun(t *testing.T) {
	targets := project{
		"tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./ts/*"], "@/*.js": ["./ts/*"]}}}`,
		"ts/a.ts":       "import '@/b.js'\n", "ts/b.ts": "import './a'\n",
		"ts/c.ts": "import './d'\n", "ts/d.ts": "import './c'\n",
		"py/a.py": "from . import b, c\n", "py/b.py": "from . import c, a\n", "py/c.py": "from . import a, b\n",
		"py/x.py": "from . import y, a\n", "py/y.py": "from . import x, b\n",
	}.targets(t)

	first := analyzeC3(t, targets)
	if len(first.CircularDeps) != 4 {
		t.Fatalf("CircularDeps = %v, want 4 groups", first.CircularDeps)
	}
	for run := 2; run <= 20; run++ {
		if again := analyzeC3(t, targets); !reflect.DeepEqual(again, first) {
			t.Fatalf("run %d differs:\n%+v\nfirst:\n%+v", run, again, first)
		}
	}
}
