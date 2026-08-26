package envfile

// Diff is the result of comparing an .env file against its .env.example.
type Diff struct {
	// MissingFromEnv are keys declared in the example but absent from .env.
	MissingFromEnv []string
	// MissingFromExample are keys declared in .env but absent from the example.
	MissingFromExample []string

	EnvDuplicates     []Duplicate
	ExampleDuplicates []Duplicate
}

// InSync reports whether the two files agree and neither repeats a key.
func (d Diff) InSync() bool {
	return len(d.MissingFromEnv) == 0 &&
		len(d.MissingFromExample) == 0 &&
		len(d.EnvDuplicates) == 0 &&
		len(d.ExampleDuplicates) == 0
}

// Compare diffs the key sets of env and example. Key order follows each file's
// own declaration order rather than being sorted, so the output reads in the
// same order as the file it came from.
func Compare(env, example *File) Diff {
	return Diff{
		MissingFromEnv:     missing(example, env),
		MissingFromExample: missingFromExample(env, example),
		EnvDuplicates:      env.Duplicates(),
		ExampleDuplicates:  example.Duplicates(),
	}
}

// missing returns the keys of from that do not appear in in.
func missing(from, in *File) []string {
	present := in.Values()

	var keys []string
	for _, key := range from.Keys() {
		if _, ok := present[key]; !ok {
			keys = append(keys, key)
		}
	}
	return keys
}

// missingFromExample is like missing, but a key documented in example as a
// commented-out assignment (e.g. "# KEY=VALUE") counts as present: the
// example still declares the key, it's just disabled by default.
func missingFromExample(env, example *File) []string {
	documented := example.DocumentedKeys()

	var keys []string
	for _, key := range env.Keys() {
		if !documented[key] {
			keys = append(keys, key)
		}
	}
	return keys
}
