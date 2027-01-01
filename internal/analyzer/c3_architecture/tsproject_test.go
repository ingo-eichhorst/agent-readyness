package c3

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestTsBuildImportGraph_References checks which config counts for a file when the
// nearest tsconfig.json references others.
func TestTsBuildImportGraph_References(t *testing.T) {
	const toApp = `{"files": [], "references": [{"path": "./tsconfig.app.json"}]}`
	tests := []struct {
		name  string
		files project
		want  map[string][]string
	}{
		{
			"each file uses the config it belongs to",
			project{
				"tsconfig.json":        `{"include": [], "references": [{"path": "./tsconfig.client.json"}, {"path": "./tsconfig.server.json"}]}`,
				"tsconfig.client.json": `{"compilerOptions": {"paths": {"@/*": ["./client/*"]}}, "include": ["client/**/*.ts", "shared"], "exclude": ["shared/server"]}`,
				"tsconfig.server.json": `{"compilerOptions": {"paths": {"@/*": ["./server/*"]}}, "files": ["run.ts"], "include": ["server", "shared/serve?/*"]}`,
				"client/b.ts":          "", "server/b.ts": "",
				"client/x/a.ts": "import '@/b'\n", "server/a.ts": "import '@/b'\n", "run.ts": "import '@/b'\n",
				"shared/a.ts": "import '@/b'\n", "shared/server/a.ts": "import '@/b'\n", "scripts/a.ts": "import '@/b'\n",
			},
			map[string][]string{
				"client/x/a.ts": {"client/b.ts"}, "shared/a.ts": {"client/b.ts"},
				"server/a.ts": {"server/b.ts"}, "shared/server/a.ts": {"server/b.ts"}, "run.ts": {"server/b.ts"},
			},
		},
		{
			"without files and include, everything in the folder of the config belongs to it",
			project{
				"tsconfig.json":     `{"files": [], "references": [{"path": "./one"}, {"path": "two/conf.json"}]}`,
				"one/tsconfig.json": `{"compilerOptions": {"baseUrl": "src"}}`, "one/src/b.ts": "",
				"two/conf.json": `{"compilerOptions": {"baseUrl": "src"}, "exclude": ["old"]}`, "two/src/b.ts": "",
				"two/a.ts": "import 'b'\n", "two/old/a.ts": "import 'b'\n", "a.ts": "import 'b'\n",
			},
			map[string][]string{"two/a.ts": {"two/src/b.ts"}},
		},
		{
			"the nearest tsconfig.json comes first if the file belongs to it",
			project{
				"app/tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "references": [{"path": "../lib"}]}`,
				"lib/tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "include": ["..", "src"]}`,
				"app/src/a.ts":      "import '@/b'\nimport '@/only-lib'\n", "app/src/b.ts": "", "lib/src/b.ts": "", "lib/src/only-lib.ts": "",
			},
			map[string][]string{"app/src/a.ts": {"app/src/b.ts"}},
		},
		{
			"the nearest tsconfig.json keeps its aliases if the referenced one has none",
			project{
				"tsconfig.json":     `{"files": [], "references": [{"path": "./tsconfig.app.json"}], "compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`,
				"tsconfig.app.json": `{"include": ["src"]}`,
				"src/a.ts":          "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/b.ts"}},
		},
		{
			"references are followed from config to config, and a circle ends",
			project{
				"tsconfig.json":     toApp,
				"tsconfig.app.json": `{"files": [], "references": [{"path": "."}, {"path": "./tsconfig.app.json"}, {"path": "./gone"}, {"path": "./tsconfig.src.json"}]}`,
				"tsconfig.src.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "references": [{"path": "./tsconfig.app.json"}]}`,
				"src/a.ts":          "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/b.ts"}},
		},
		{
			"extends: include stays relative to the file that sets it, and later ones win",
			project{
				"app/tsconfig.json":     `{"files": [], "references": [{"path": "./tsconfig.one.json"}, {"path": "./tsconfig.two.json"}]}`,
				"app/tsconfig.one.json": `{"extends": "../configs/one.json", "include": ["one"]}`,
				"app/tsconfig.two.json": `{"extends": "../configs/two.json"}`,
				"configs/one.json":      `{"compilerOptions": {"paths": {"@/*": ["./one/*"]}}, "include": ["../app"]}`,
				"configs/two.json":      `{"compilerOptions": {"paths": {"@/*": ["./two/*"]}}, "include": ["../app/two"]}`,
				"app/one/a.ts":          "import '@/b'\n", "app/two/a.ts": "import '@/b'\n", "app/a.ts": "import '@/b'\n",
				"configs/one/b.ts": "", "configs/two/b.ts": "",
			},
			map[string][]string{"app/one/a.ts": {"configs/one/b.ts"}, "app/two/a.ts": {"configs/two/b.ts"}},
		},
		{
			"extends: a base without include does not limit the files to its own folder",
			project{
				"tsconfig.json":     toApp,
				"tsconfig.app.json": `{"extends": "./configs/base.json"}`,
				"configs/base.json": `{"compilerOptions": {"paths": {"@/*": ["../src/*"]}}}`,
				"src/a.ts":          "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/b.ts"}},
		},
		{
			"include: a folder whose name has a dot",
			project{
				"my.app/tsconfig.json":     toApp,
				"my.app/tsconfig.app.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "include": ["./"]}`,
				"my.app/src/a.ts":          "import '@/b'\n", "my.app/src/b.ts": "",
			},
			map[string][]string{"my.app/src/a.ts": {"my.app/src/b.ts"}},
		},
		{
			"include: brackets and plus signs in a name are no patterns",
			project{
				"tsconfig.json":     toApp,
				"tsconfig.app.json": `{"compilerOptions": {"baseUrl": "."}, "include": ["app/[id]+/*.ts"]}`,
				"app/[id]+/a.ts":    "import 'b'\n", "app/i/a.ts": "import 'b'\n", "app/[id]+/x/a.ts": "import 'b'\n", "b.ts": "",
			},
			map[string][]string{"app/[id]+/a.ts": {"b.ts"}},
		},
		{
			"a mistake in references keeps the aliases of the config",
			project{
				"tsconfig.json": `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "references": ["./app"], "include": "src"}`,
				"src/a.ts":      "import '@/b'\n", "src/b.ts": "",
			},
			map[string][]string{"src/a.ts": {"src/b.ts"}},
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

// TestTSConfigs_ManyReferences checks that configs which all reference each other, with
// many patterns, take neither endless nor very long, and that there is a limit.
func TestTSConfigs_ManyReferences(t *testing.T) {
	var references, patterns []string
	for i := range 2 * maxTSReferences {
		references = append(references, fmt.Sprintf(`{"path": "./c%03d.json"}`, i))
		patterns = append(patterns, fmt.Sprintf(`"**/x%03d/**/*.ts"`, i))
	}
	links := `"references": [` + strings.Join(references, ",") + `]`
	files := project{"tsconfig.json": `{"files": [], ` + links + `}`, "b.ts": ""}
	for i := range references {
		files[fmt.Sprintf("c%03d.json", i)] = fmt.Sprintf(
			`{"compilerOptions": {"baseUrl": "."}, "include": ["in%03d", %s], %s}`, i, strings.Join(patterns, ","), links)
	}
	for i := range 50 {
		files[fmt.Sprintf("other/a%03d.ts", i)] = "import 'b'\n"
	}
	files["in001/a.ts"], files["in150/a.ts"] = "import 'b'\n", "import 'b'\n"

	start := time.Now()
	if got, want := files.imports(t), map[string][]string{"in001/a.ts": {"b.ts"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("imports = %v, want %v", got, want)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("building the graph took %v", elapsed)
	}
}
