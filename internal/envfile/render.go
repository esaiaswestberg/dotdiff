package envfile

// Sync rebuilds env using example's layout: every comment, blank line and
// key ordering comes from example, while values come from env wherever env
// declares the key. Keys the example does not mention are dropped; they are
// returned so the caller can warn about them.
func Sync(env, example *File) (result *File, dropped []string) {
	values := env.Values()

	lines := make([]Line, 0, len(example.Lines))
	for _, l := range example.Lines {
		switch {
		case l.IsAssignment():
			if value, ok := values[l.Key]; ok {
				lines = append(lines, assignment(l.Prefix, l.Key, value))
				continue
			}
		case l.IsCommentedAssignment():
			if value, ok := values[l.CommentedKey]; ok {
				lines = append(lines, assignment(l.CommentedPrefix, l.CommentedKey, value))
				continue
			}
		}
		lines = append(lines, l)
	}

	kept := example.DocumentedKeys()
	for _, key := range env.Keys() {
		if !kept[key] {
			dropped = append(dropped, key)
		}
	}

	return &File{Path: env.Path, Lines: lines, trailingNewline: true}, dropped
}

// Example derives an .env.example from env: same layout and comments, every
// value blanked out so no secret can leak into a committed file.
func Example(env *File, path string) *File {
	lines := make([]Line, 0, len(env.Lines))
	for _, l := range env.Lines {
		if l.IsAssignment() {
			lines = append(lines, assignment(l.Prefix, l.Key, ""))
			continue
		}
		lines = append(lines, l)
	}

	return &File{Path: path, Lines: lines, trailingNewline: true}
}

// Fill appends the example's keys that env is missing, as empty assignments, in
// the example's own order. Existing content is left exactly as it was.
func Fill(env, example *File) (result *File, added []string) {
	present := env.Values()

	lines := append([]Line(nil), env.Lines...)
	for _, l := range example.Lines {
		if !l.IsAssignment() {
			continue
		}
		if _, ok := present[l.Key]; ok {
			continue
		}

		present[l.Key] = ""
		added = append(added, l.Key)
		lines = append(lines, assignment(l.Prefix, l.Key, ""))
	}

	return &File{Path: env.Path, Lines: lines, trailingNewline: true}, added
}

// assignment builds a line that reuses prefix verbatim, preserving any
// `export ` and indentation from the file it was modelled on.
func assignment(prefix, key, value string) Line {
	return Line{
		Raw:    prefix + "=" + value,
		Key:    key,
		Prefix: prefix,
		Value:  value,
	}
}
