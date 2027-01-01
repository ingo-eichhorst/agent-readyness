package shared

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadTSConfig_NotAFile checks that only regular files are opened: reading a device
// or a pipe that a scanned repository links to could go on forever.
func TestReadTSConfig_NotAFile(t *testing.T) {
	dir := t.TempDir()
	device := filepath.Join(dir, "tsconfig.json")
	if err := os.Symlink("/dev/zero", device); err != nil {
		t.Skip(err)
	}
	for name, file := range map[string]string{
		"device": device, "folder": dir, "missing": filepath.Join(dir, "gone.json"), "no name": "",
	} {
		if content, found := ReadTSConfig(file); found || content != nil {
			t.Errorf("%s: content = %q, found = %v, want nothing", name, content, found)
		}
	}
}

// TestReadTSConfig_Link checks that a symlink to a regular file is followed.
func TestReadTSConfig_Link(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "base.json"), []byte("{\"a\": [1,], /* b */}"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "tsconfig.json")
	if err := os.Symlink("base.json", link); err != nil {
		t.Skip(err)
	}
	if content, found := ReadTSConfig(link); !found || string(content) != `{"a": [1]}` {
		t.Errorf("content = %q, found = %v, want the plain JSON of base.json", content, found)
	}
}
