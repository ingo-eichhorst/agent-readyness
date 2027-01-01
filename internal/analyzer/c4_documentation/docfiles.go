package c4

import (
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// Limits for documentation files. The scanned repository is not trusted.
const (
	maxDocBytes = 1 << 20 // bytes read of one README, the rest does not count
	maxReadmes  = 20      // READMEs read per folder scanned: symlinks can give one file any number of names
)

// docEndings are the endings of documentation files, the preferred one first.
var docEndings = []string{".md", ".markdown", ".rst", ".adoc", ".txt", ""}

// Names of documentation files without their ending, in lower case.
var (
	readmeNames       = []string{"readme"}
	changelogNames    = []string{"changelog", "changes", "history", "news", "releases"}
	contributingNames = []string{"contributing"}
)

// docFile is a documentation file below an opened root.
type docFile struct {
	path   string // relative to the root, with slashes
	ending string // one of docEndings
}

// readme is a README that was read.
type readme struct {
	ending  string // one of docEndings
	content string // at most maxDocBytes
	words   int
}

// examples returns the code examples in the README.
func (r readme) examples() []string {
	return docExamples(r.ending, r.content)
}

// findReadmes returns the READMEs of the project in dir, the longest first and those of
// equal length in the order of findDocs. The longest one counts, so that a second,
// shorter README never costs points.
func findReadmes(dir string) []readme {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()

	folders := []string{"."}
	// GitHub looks into .github/ and docs/ only at the top of a repository. Further down,
	// docs/README.md would hide the README of the repository.
	if gitRoot := findGitRoot(dir); gitRoot == "" || gitRoot == dir {
		folders = docFolders(root)
	}

	var readmes []readme
	for _, file := range findDocs(root, folders, readmeNames) {
		if len(readmes) == maxReadmes {
			break
		}
		content, err := readDoc(root, file.path)
		if err != nil {
			continue
		}
		readmes = append(readmes, readme{
			ending:  file.ending,
			content: content,
			words:   countDocWords(file.ending, content),
		})
	}
	slices.SortStableFunc(readmes, func(a, b readme) int { return b.words - a.words })
	return readmes
}

// hasDoc reports whether the project in dir has a file with one of the names.
func hasDoc(dir string, names []string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	return len(findDocs(root, docFolders(root), names)) > 0
}

// docFolders returns the folders in which GitHub looks for documentation files: the root
// itself, .github and docs. The names come from the listing and not from a lookup, so
// that "Docs" counts on every file system and not only on those that ignore case.
func docFolders(root *os.Root) []string {
	folders := []string{"."}
	entries, _ := fs.ReadDir(root.FS(), ".")
	for _, wanted := range []string{".github", "docs"} {
		for _, entry := range entries {
			if !strings.EqualFold(entry.Name(), wanted) {
				continue
			}
			// Only folders: listing a pipe would block forever.
			if info, err := root.Stat(entry.Name()); err == nil && info.IsDir() {
				folders = append(folders, entry.Name())
			}
		}
	}
	return folders
}

// findDocs returns the regular files in the folders that have one of the names, in upper
// or lower case, and one of docEndings. The order is always the same: by folder, by
// ending, then by file name. A symlink counts if it stays below the root.
func findDocs(root *os.Root, folders, names []string) []docFile {
	var found []docFile
	for _, folder := range folders {
		entries, _ := fs.ReadDir(root.FS(), folder) // sorted by name
		for _, ending := range docEndings {
			for _, entry := range entries {
				stem, ok := strings.CutSuffix(strings.ToLower(entry.Name()), ending)
				if !ok || !slices.Contains(names, stem) {
					continue
				}
				file := path.Join(folder, entry.Name())
				if info, err := root.Stat(file); err == nil && info.Mode().IsRegular() {
					found = append(found, docFile{path: file, ending: ending})
				}
			}
		}
	}
	return found
}

// readDoc reads the first maxDocBytes of a file.
func readDoc(root *os.Root, file string) (string, error) {
	source, err := root.Open(file)
	if err != nil {
		return "", err
	}
	defer source.Close()
	content, err := io.ReadAll(io.LimitReader(source, maxDocBytes))
	return string(content), err
}
