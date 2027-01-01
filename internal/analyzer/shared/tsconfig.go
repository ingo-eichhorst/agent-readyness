package shared

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Limits for config files. The scanned repository is not trusted, and real files stay far
// below both.
const (
	// MaxTSConfigBytes is the size of one file.
	MaxTSConfigBytes = 1 << 20
	// MaxExtendedTSConfigs is the number of files that one config leads to through extends,
	// itself included. With symlinks to folders, a single file has endlessly many paths.
	MaxExtendedTSConfigs = 50
)

// ReadTSConfig reads a tsconfig.json, or a file that one extends, as plain JSON: without
// comments and trailing commas. found is false if there is no such file. The content is
// nil if the file cannot be read or is larger than MaxTSConfigBytes.
func ReadTSConfig(file string) (content []byte, found bool) {
	if !isRegularFile(file) {
		return nil, false
	}
	content, err := readLimited(file, MaxTSConfigBytes)
	if err != nil {
		return nil, true
	}
	return jsonWithoutComments(content), true
}

// ExtendedTSConfig returns the file that an extends entry names in a config of the folder
// dir, or "" if the entry names a package, which is not looked up. Like TypeScript, it
// tries the name as it is before it adds ".json".
func ExtendedTSConfig(dir, reference string) string {
	isPath := strings.HasPrefix(reference, "./") || strings.HasPrefix(reference, "../") || filepath.IsAbs(reference)
	if !isPath {
		return ""
	}
	file := ResolveFrom(dir, reference)
	if strings.HasSuffix(file, ".json") || isRegularFile(file) {
		return file
	}
	return file + ".json"
}

// ResolveFrom joins a path from a config with a folder, unless it is absolute already.
func ResolveFrom(dir, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, name)
}

// StringOrList accepts "a" and ["a", "b"], the two forms of extends.
type StringOrList []string

func (s *StringOrList) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*s = StringOrList{single}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(s))
}

// isRegularFile follows symlinks. Opening a pipe or a device could block forever.
func isRegularFile(file string) bool {
	info, err := os.Stat(file)
	return err == nil && info.Mode().IsRegular()
}

// readLimited reads a file, or fails if it is larger than limit. It does not trust
// the size that the file system reports, which is 0 for some special files.
func readLimited(file string, limit int64) ([]byte, error) {
	source, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	data, err := io.ReadAll(io.LimitReader(source, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("file too large")
	}
	return data, err
}

// jsonWithoutComments turns the JSON dialect of tsconfig.json into plain JSON: it drops
// comments, trailing commas and a byte order mark. Strings stay as they are, which
// matters because aliases like "@/*" contain the start of a comment.
func jsonWithoutComments(source []byte) []byte {
	source = bytes.TrimPrefix(source, []byte("\xef\xbb\xbf"))
	plain := make([]byte, 0, len(source))
	for pos := 0; pos < len(source); {
		rest := source[pos:]
		switch {
		case rest[0] == '"':
			end := jsonStringLength(rest)
			plain = append(plain, rest[:end]...)
			pos += end
		case bytes.HasPrefix(rest, []byte("//")):
			pos += lengthUntil(rest, "\n")
		case bytes.HasPrefix(rest, []byte("/*")):
			pos += 2 + lengthUntil(rest[2:], "*/") + 2
		case rest[0] == '}' || rest[0] == ']':
			plain = bytes.TrimRight(plain, " \t\r\n")
			plain = append(bytes.TrimSuffix(plain, []byte(",")), rest[0])
			pos++
		default:
			plain = append(plain, rest[0])
			pos++
		}
	}
	return plain
}

// jsonStringLength returns the length of the string literal at the start of source,
// quotes included, or the length of source if the literal does not end.
func jsonStringLength(source []byte) int {
	for pos := 1; pos < len(source); pos++ {
		switch source[pos] {
		case '\\':
			pos++
		case '"':
			return pos + 1
		}
	}
	return len(source)
}

// lengthUntil returns the number of bytes before marker, or all if there is none.
func lengthUntil(source []byte, marker string) int {
	if end := bytes.Index(source, []byte(marker)); end >= 0 {
		return end
	}
	return len(source)
}
