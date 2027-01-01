package c2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ingo-eichhorst/agent-readyness/internal/analyzer/shared"
)

// TestTSStrictMode checks which config files turn strict mode on. The scanned folder is
// repo; files beside it lie outside the scan.
func TestTSStrictMode(t *testing.T) {
	const strict = `{"compilerOptions": {"strict": true}}`
	tests := []struct {
		name             string
		files            map[string]string
		strict, nullSafe bool
	}{
		{
			"comments, trailing commas and a byte order mark",
			map[string]string{"repo/tsconfig.json": "\xef\xbb\xbf{\n  // \"strict\": false,\n  \"compilerOptions\": {\n" +
				"    /* Strict\n       Type-Checking */\n    \"strict\": true, // all of it\n    \"paths\": {\"@/*\": [\"./src/*\",],},\n  },\n}\n"},
			true, true,
		},
		{
			"strict mode in a comment does not count",
			map[string]string{"repo/tsconfig.json": "{\"compilerOptions\": {\n  // \"strict\": true\n}}"},
			false, false,
		},
		{
			"Vite: tsconfig.json has only references",
			map[string]string{
				"repo/tsconfig.json":      `{"files": [], "references": [{"path": "./tsconfig.app.json"}, {"path": "./tsconfig.node.json"}]}`,
				"repo/tsconfig.app.json":  "{\"compilerOptions\": {\n  /* Linting */\n  \"strict\": true,\n}, \"include\": [\"src\"]}",
				"repo/tsconfig.node.json": `{"compilerOptions": {"noEmit": true}, "include": ["vite.config.ts"]}`,
			},
			true, true,
		},
		{
			"extends a file with another name, without its .json",
			map[string]string{"repo/tsconfig.json": `{"extends": "./configs/base"}`, "repo/configs/base.json": strict},
			true, true,
		},
		{
			"extends a hidden folder, over two steps",
			map[string]string{
				"repo/tsconfig.json":     `{"extends": "./.config/app.json"}`,
				"repo/.config/app.json":  `{"extends": "./base.json", "compilerOptions": {"noEmit": true}}`,
				"repo/.config/base.json": strict,
			},
			true, true,
		},
		{
			"extends a file outside the scanned folder",
			map[string]string{"repo/tsconfig.json": `{"extends": "../base.json"}`, "base.json": strict},
			true, true,
		},
		{
			"the last entry of a list wins, and packages are skipped",
			map[string]string{
				"repo/tsconfig.json": `{"extends": ["./loose.json", "./strict.json", "@tsconfig/node22/tsconfig.json"]}`,
				"repo/loose.json":    `{"compilerOptions": {"strict": false}}`,
				"repo/strict.json":   strict,
			},
			true, true,
		},
		{
			"a config turns off what it extends",
			map[string]string{
				"repo/tsconfig.json": `{"extends": "./base.json", "compilerOptions": {"strict": false}}`,
				"repo/base.json":     strict,
			},
			false, false,
		},
		{
			"a config turns off the null checks of what it extends",
			map[string]string{
				"repo/tsconfig.json": `{"extends": "./base.json", "compilerOptions": {"strictNullChecks": false}}`,
				"repo/base.json":     strict,
			},
			true, false,
		},
		{
			"the single options come from two files",
			map[string]string{
				"repo/tsconfig.json": `{"extends": "./base.json", "compilerOptions": {"strictFunctionTypes": true}}`,
				"repo/base.json":     `{"compilerOptions": {"strictNullChecks": true, "noImplicitAny": true}}`,
			},
			true, true,
		},
		{
			"configs that extend each other end",
			map[string]string{
				"repo/tsconfig.json": `{"extends": "./other.json", "compilerOptions": {"strict": true}}`,
				"repo/other.json":    `{"extends": "./tsconfig.json"}`,
			},
			true, true,
		},
		{
			"an extended file that is missing changes nothing",
			map[string]string{"repo/tsconfig.json": `{"extends": "./gone.json", "compilerOptions": {"strict": true}}`},
			true, true,
		},
		{
			"a broken file does not count",
			map[string]string{"repo/tsconfig.json": `{"compilerOptions": {"strict": true`},
			false, false,
		},
		{
			"a file over the size limit does not count",
			map[string]string{"repo/tsconfig.json": strict + strings.Repeat(" ", shared.MaxTSConfigBytes)},
			false, false,
		},
		{
			"node_modules is not searched",
			map[string]string{"repo/node_modules/lib/tsconfig.json": strict},
			false, false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range tt.files {
				file := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}
			isStrict, hasNullChecks := tsDetectStrictMode(filepath.Join(root, "repo"))
			if isStrict != tt.strict || hasNullChecks != tt.nullSafe {
				t.Errorf("strict, strictNullChecks = %v, %v, want %v, %v", isStrict, hasNullChecks, tt.strict, tt.nullSafe)
			}
		})
	}
}

// TestTSStrictMode_LinksInACircle scans a config that extends itself through two symlinks
// to its own folder. Each step doubles the number of paths to the same file.
func TestTSStrictMode_LinksInACircle(t *testing.T) {
	root := t.TempDir()
	config := `{"extends": ["./a/tsconfig.json", "./b/tsconfig.json"], "compilerOptions": {"strict": true}}`
	if err := os.WriteFile(filepath.Join(root, "tsconfig.json"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"a", "b"} {
		if err := os.Symlink(".", filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	found := make(chan bool, 1)
	go func() {
		isStrict, _ := tsDetectStrictMode(root)
		found <- isStrict
	}()
	select {
	case isStrict := <-found:
		if !isStrict {
			t.Error("strict = false, want true")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the search for strict mode does not end")
	}
}
