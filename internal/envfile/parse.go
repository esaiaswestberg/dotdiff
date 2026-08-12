// Package envfile parses and rewrites .env-style files while preserving their
// original formatting: comments, blank lines, spacing and `export ` prefixes all
// survive a parse/write round-trip untouched.
package envfile

import (
	"os"
	"strings"
)

// Line is a single physical line of an env file.
//
// Comments, blank lines and lines without an '=' have an empty Key and are
// reproduced verbatim from Raw. Assignment lines are split on the first '=' into
// Prefix (everything before it, including any `export ` and surrounding spacing)
// and Value (everything after it), so a rewrite can swap the value without
// disturbing the original layout.
type Line struct {
	Raw    string
	Key    string
	Prefix string
	Value  string
}

// IsAssignment reports whether the line declares a key.
func (l Line) IsAssignment() bool { return l.Key != "" }

// File is a parsed env file.
type File struct {
	Path  string
	Lines []Line

	// trailingNewline records whether the file on disk ended with a newline, so
	// Write can reproduce it exactly.
	trailingNewline bool
}

// Parse reads and parses the env file at path.
func Parse(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := ParseBytes(data)
	f.Path = path
	return f, nil
}

// ParseBytes parses env file contents that are already in memory.
func ParseBytes(data []byte) *File {
	text := string(data)

	f := &File{trailingNewline: true}
	if text == "" {
		return f
	}

	// Splitting "a\n" yields ["a", ""]; drop that final empty element and
	// remember it so Write can restore the trailing newline faithfully.
	raw := strings.Split(text, "\n")
	if last := len(raw) - 1; raw[last] == "" {
		raw = raw[:last]
	} else {
		f.trailingNewline = false
	}

	f.Lines = make([]Line, 0, len(raw))
	for _, r := range raw {
		f.Lines = append(f.Lines, parseLine(strings.TrimSuffix(r, "\r")))
	}
	return f
}

func parseLine(raw string) Line {
	line := Line{Raw: raw}

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return line
	}

	// Only the first '=' separates key from value; values may contain more.
	eq := strings.Index(raw, "=")
	if eq < 0 {
		return line
	}

	prefix, value := raw[:eq], raw[eq+1:]
	key := strings.TrimSpace(prefix)
	if rest, ok := strings.CutPrefix(key, "export "); ok {
		key = strings.TrimSpace(rest)
	}
	if key == "" {
		return line
	}

	line.Key = key
	line.Prefix = prefix
	line.Value = value
	return line
}

// Values maps each key to its value. When a key is assigned more than once the
// last assignment wins, matching how shells and dotenv loaders behave.
func (f *File) Values() map[string]string {
	values := make(map[string]string)
	for _, l := range f.Lines {
		if l.IsAssignment() {
			values[l.Key] = l.Value
		}
	}
	return values
}

// Keys returns the declared keys in order of first appearance, deduplicated.
func (f *File) Keys() []string {
	seen := make(map[string]bool)
	keys := make([]string, 0, len(f.Lines))
	for _, l := range f.Lines {
		if l.IsAssignment() && !seen[l.Key] {
			seen[l.Key] = true
			keys = append(keys, l.Key)
		}
	}
	return keys
}

// Duplicates returns the keys assigned more than once, in order of first
// appearance, along with how many times each was assigned.
func (f *File) Duplicates() []Duplicate {
	counts := make(map[string]int)
	for _, l := range f.Lines {
		if l.IsAssignment() {
			counts[l.Key]++
		}
	}

	var dupes []Duplicate
	for _, key := range f.Keys() {
		if counts[key] > 1 {
			dupes = append(dupes, Duplicate{Key: key, Count: counts[key]})
		}
	}
	return dupes
}

// Duplicate is a key assigned more than once within a single file.
type Duplicate struct {
	Key   string
	Count int
}

// Bytes renders the file back to its on-disk representation.
func (f *File) Bytes() []byte {
	if len(f.Lines) == 0 {
		return nil
	}

	raws := make([]string, len(f.Lines))
	for i, l := range f.Lines {
		raws[i] = l.Raw
	}

	text := strings.Join(raws, "\n")
	if f.trailingNewline {
		text += "\n"
	}
	return []byte(text)
}

// Write saves the file back to f.Path.
func (f *File) Write() error {
	return os.WriteFile(f.Path, f.Bytes(), 0o600)
}
