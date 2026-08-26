package envfile

import (
	"path/filepath"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		key    string
		prefix string
		value  string
	}{
		{name: "plain", raw: "FOO=bar", key: "FOO", prefix: "FOO", value: "bar"},
		{name: "export", raw: "export FOO=bar", key: "FOO", prefix: "export FOO", value: "bar"},
		{name: "value contains equals", raw: "FOO=a=b", key: "FOO", prefix: "FOO", value: "a=b"},
		{name: "empty value", raw: "FOO=", key: "FOO", prefix: "FOO", value: ""},
		{name: "leading whitespace", raw: "  FOO=bar", key: "FOO", prefix: "  FOO", value: "bar"},
		{name: "spaces around equals", raw: "FOO = bar", key: "FOO", prefix: "FOO ", value: " bar"},
		{name: "comment", raw: "# FOO=bar"},
		{name: "indented comment", raw: "   # nope"},
		{name: "blank", raw: ""},
		{name: "whitespace only", raw: "   "},
		{name: "no equals", raw: "FOO"},
		{name: "equals with no key", raw: "=bar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseLine(tt.raw)

			if got.Raw != tt.raw {
				t.Errorf("Raw = %q, want %q", got.Raw, tt.raw)
			}
			if got.Key != tt.key {
				t.Errorf("Key = %q, want %q", got.Key, tt.key)
			}
			if got.Prefix != tt.prefix {
				t.Errorf("Prefix = %q, want %q", got.Prefix, tt.prefix)
			}
			if got.Value != tt.value {
				t.Errorf("Value = %q, want %q", got.Value, tt.value)
			}
		})
	}
}

func TestParseCommentedAssignment(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		key    string
		prefix string
		value  string
	}{
		{name: "plain", raw: "# FOO=bar", key: "FOO", prefix: "FOO", value: "bar"},
		{name: "no space", raw: "#FOO=bar", key: "FOO", prefix: "FOO", value: "bar"},
		{name: "export", raw: "# export FOO=bar", key: "FOO", prefix: "export FOO", value: "bar"},
		{name: "value contains equals", raw: "# FOO=a=b", key: "FOO", prefix: "FOO", value: "a=b"},
		{name: "empty value", raw: "# FOO=", key: "FOO", prefix: "FOO", value: ""},
		{name: "section header", raw: "# Section"},
		{name: "url with query string", raw: "# see https://example.com?a=b"},
		{name: "prose with equals", raw: "# TODO fix this=value"},
		{name: "indented", raw: "   # BAR=baz", key: "BAR", prefix: "BAR", value: "baz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseLine(tt.raw)

			if got.CommentedKey != tt.key {
				t.Errorf("CommentedKey = %q, want %q", got.CommentedKey, tt.key)
			}
			if got.CommentedPrefix != tt.prefix {
				t.Errorf("CommentedPrefix = %q, want %q", got.CommentedPrefix, tt.prefix)
			}
			if got.CommentedValue != tt.value {
				t.Errorf("CommentedValue = %q, want %q", got.CommentedValue, tt.value)
			}
			if got.Key != "" || got.Prefix != "" || got.Value != "" {
				t.Errorf("active fields should stay empty for a comment, got Key=%q Prefix=%q Value=%q", got.Key, got.Prefix, got.Value)
			}
		})
	}
}

func TestParseBytesRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{name: "trailing newline", in: "# comment\n\nFOO=bar\nexport BAZ=qux\n"},
		{name: "no trailing newline", in: "FOO=bar\nBAZ=qux"},
		{name: "empty", in: ""},
		{name: "only a newline", in: "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(ParseBytes([]byte(tt.in)).Bytes()); got != tt.in {
				t.Errorf("round trip = %q, want %q", got, tt.in)
			}
		})
	}
}

func TestParseBytesStripsCarriageReturns(t *testing.T) {
	f := ParseBytes([]byte("FOO=bar\r\nBAZ=qux\r\n"))

	if got := f.Values()["FOO"]; got != "bar" {
		t.Errorf("FOO = %q, want %q", got, "bar")
	}
	if got := string(f.Bytes()); got != "FOO=bar\nBAZ=qux\n" {
		t.Errorf("Bytes = %q", got)
	}
}

func TestValuesLastWins(t *testing.T) {
	f := ParseBytes([]byte("FOO=first\nFOO=second\n"))

	if got := f.Values()["FOO"]; got != "second" {
		t.Errorf("FOO = %q, want %q", got, "second")
	}
}

func TestKeysAreOrderedAndDeduplicated(t *testing.T) {
	f := ParseBytes([]byte("# c\nB=2\nA=1\nB=3\n\nexport C=4\n"))

	want := []string{"B", "A", "C"}
	got := f.Keys()

	if len(got) != len(want) {
		t.Fatalf("Keys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Keys = %v, want %v", got, want)
		}
	}
}

func TestDuplicates(t *testing.T) {
	f := ParseBytes([]byte("A=1\nB=2\nA=3\nexport A=4\n"))

	dupes := f.Duplicates()
	if len(dupes) != 1 {
		t.Fatalf("Duplicates = %v, want one entry", dupes)
	}
	if dupes[0].Key != "A" || dupes[0].Count != 3 {
		t.Errorf("Duplicates[0] = %+v, want {A 3}", dupes[0])
	}
}

func TestParseMissingFileReturnsError(t *testing.T) {
	if _, err := Parse(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("Parse of a missing file returned no error")
	}
}

func TestWriteAndParseFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")

	f := ParseBytes([]byte("FOO=bar\n"))
	f.Path = path
	if err := f.Write(); err != nil {
		t.Fatalf("Write: %v", err)
	}

	reread, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := reread.Values()["FOO"]; got != "bar" {
		t.Errorf("FOO = %q, want %q", got, "bar")
	}
}
