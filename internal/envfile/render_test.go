package envfile

import (
	"slices"
	"testing"
)

func TestSyncAppliesExampleLayout(t *testing.T) {
	env := ParseBytes([]byte("BAZ=three\nFOO=one\nEXTRA=gone\n"))
	example := ParseBytes([]byte("# Section\nFOO=\n\nexport BAR=default\nBAZ=\n"))

	result, dropped := Sync(env, example)

	want := "# Section\nFOO=one\n\nexport BAR=default\nBAZ=three\n"
	if got := string(result.Bytes()); got != want {
		t.Errorf("Sync = %q, want %q", got, want)
	}
	if !slices.Equal(dropped, []string{"EXTRA"}) {
		t.Errorf("dropped = %v, want [EXTRA]", dropped)
	}
}

func TestSyncPreservesEmptyValuesFromEnv(t *testing.T) {
	env := ParseBytes([]byte("FOO=\n"))
	example := ParseBytes([]byte("FOO=placeholder\n"))

	result, _ := Sync(env, example)

	// FOO is present in .env with an empty value, so the placeholder must not
	// survive — an empty value is a real value, not a missing one.
	if got := string(result.Bytes()); got != "FOO=\n" {
		t.Errorf("Sync = %q, want %q", got, "FOO=\n")
	}
}

func TestSyncActivatesCommentedExampleKey(t *testing.T) {
	env := ParseBytes([]byte("# Comment\nENV_KEY=SAMPLE_VALUE\n"))
	example := ParseBytes([]byte("# Comment\n# ENV_KEY=SAMPLE_VALUE\n"))

	result, dropped := Sync(env, example)

	want := "# Comment\nENV_KEY=SAMPLE_VALUE\n"
	if got := string(result.Bytes()); got != want {
		t.Errorf("Sync = %q, want %q", got, want)
	}
	if len(dropped) != 0 {
		t.Errorf("dropped = %v, want none", dropped)
	}
}

func TestSyncPrefersEnvValueOverCommentedPlaceholder(t *testing.T) {
	env := ParseBytes([]byte("ENV_KEY=real_value\n"))
	example := ParseBytes([]byte("# ENV_KEY=placeholder\n"))

	result, dropped := Sync(env, example)

	want := "ENV_KEY=real_value\n"
	if got := string(result.Bytes()); got != want {
		t.Errorf("Sync = %q, want %q", got, want)
	}
	if len(dropped) != 0 {
		t.Errorf("dropped = %v, want none", dropped)
	}
}

func TestSyncLeavesCommentedExampleKeyAloneWhenEnvLacksIt(t *testing.T) {
	env := ParseBytes([]byte("OTHER=one\n"))
	example := ParseBytes([]byte("# ENV_KEY=placeholder\nOTHER=\n"))

	result, dropped := Sync(env, example)

	want := "# ENV_KEY=placeholder\nOTHER=one\n"
	if got := string(result.Bytes()); got != want {
		t.Errorf("Sync = %q, want %q", got, want)
	}
	if len(dropped) != 0 {
		t.Errorf("dropped = %v, want none", dropped)
	}
}

func TestSyncKeepsValuesContainingEquals(t *testing.T) {
	env := ParseBytes([]byte("DSN=user=me;pass=secret\n"))
	example := ParseBytes([]byte("DSN=\n"))

	result, _ := Sync(env, example)

	if got := string(result.Bytes()); got != "DSN=user=me;pass=secret\n" {
		t.Errorf("Sync = %q", got)
	}
}

func TestExampleBlanksValues(t *testing.T) {
	env := ParseBytes([]byte("# Database\nDATABASE_URL=postgres://secret\n\nexport TOKEN=abc123\nNOT_A_PAIR\n"))

	result := Example(env, ".env.example")

	want := "# Database\nDATABASE_URL=\n\nexport TOKEN=\nNOT_A_PAIR\n"
	if got := string(result.Bytes()); got != want {
		t.Errorf("Example = %q, want %q", got, want)
	}
	if result.Path != ".env.example" {
		t.Errorf("Path = %q, want %q", result.Path, ".env.example")
	}
}

func TestFillAppendsMissingKeys(t *testing.T) {
	env := ParseBytes([]byte("# mine\nFOO=one\n"))
	example := ParseBytes([]byte("FOO=\nBAR=default\nexport BAZ=\n"))

	result, added := Fill(env, example)

	want := "# mine\nFOO=one\nBAR=\nexport BAZ=\n"
	if got := string(result.Bytes()); got != want {
		t.Errorf("Fill = %q, want %q", got, want)
	}
	if !slices.Equal(added, []string{"BAR", "BAZ"}) {
		t.Errorf("added = %v, want [BAR BAZ]", added)
	}
}

func TestFillOnEmptyEnv(t *testing.T) {
	env := ParseBytes(nil)
	example := ParseBytes([]byte("FOO=x\n"))

	result, added := Fill(env, example)

	if got := string(result.Bytes()); got != "FOO=\n" {
		t.Errorf("Fill = %q, want %q", got, "FOO=\n")
	}
	if !slices.Equal(added, []string{"FOO"}) {
		t.Errorf("added = %v, want [FOO]", added)
	}
}

func TestFillIsANoOpWhenComplete(t *testing.T) {
	env := ParseBytes([]byte("FOO=one\n"))
	example := ParseBytes([]byte("FOO=\n"))

	result, added := Fill(env, example)

	if len(added) != 0 {
		t.Errorf("added = %v, want none", added)
	}
	if got := string(result.Bytes()); got != "FOO=one\n" {
		t.Errorf("Fill = %q", got)
	}
}

func TestFillDoesNotDuplicateExampleDuplicates(t *testing.T) {
	env := ParseBytes(nil)
	example := ParseBytes([]byte("FOO=a\nFOO=b\n"))

	result, added := Fill(env, example)

	if !slices.Equal(added, []string{"FOO"}) {
		t.Errorf("added = %v, want [FOO]", added)
	}
	if got := string(result.Bytes()); got != "FOO=\n" {
		t.Errorf("Fill = %q, want %q", got, "FOO=\n")
	}
}

func TestCompare(t *testing.T) {
	env := ParseBytes([]byte("SHARED=1\nONLY_ENV=2\nDUPE=3\nDUPE=4\n"))
	example := ParseBytes([]byte("SHARED=\nONLY_EXAMPLE=\n"))

	diff := Compare(env, example)

	if !slices.Equal(diff.MissingFromEnv, []string{"ONLY_EXAMPLE"}) {
		t.Errorf("MissingFromEnv = %v", diff.MissingFromEnv)
	}
	if !slices.Equal(diff.MissingFromExample, []string{"ONLY_ENV", "DUPE"}) {
		t.Errorf("MissingFromExample = %v", diff.MissingFromExample)
	}
	if len(diff.EnvDuplicates) != 1 || diff.EnvDuplicates[0].Key != "DUPE" {
		t.Errorf("EnvDuplicates = %v", diff.EnvDuplicates)
	}
	if len(diff.ExampleDuplicates) != 0 {
		t.Errorf("ExampleDuplicates = %v", diff.ExampleDuplicates)
	}
	if diff.InSync() {
		t.Error("InSync = true, want false")
	}
}

func TestCompareInSync(t *testing.T) {
	env := ParseBytes([]byte("# c\nFOO=one\nexport BAR=two\n"))
	example := ParseBytes([]byte("BAR=\nFOO=\n"))

	if diff := Compare(env, example); !diff.InSync() {
		t.Errorf("InSync = false, diff = %+v", diff)
	}
}

func TestCompareTreatsCommentedExampleKeyAsPresent(t *testing.T) {
	env := ParseBytes([]byte("ENV_KEY=value\n"))
	example := ParseBytes([]byte("# ENV_KEY=placeholder\n"))

	diff := Compare(env, example)

	if len(diff.MissingFromExample) != 0 {
		t.Errorf("MissingFromExample = %v, want none", diff.MissingFromExample)
	}
}

func TestCompareStillFlagsCommentedEnvKeyAsMissing(t *testing.T) {
	env := ParseBytes([]byte("# ENV_KEY=value\n"))
	example := ParseBytes([]byte("ENV_KEY=\n"))

	diff := Compare(env, example)

	if !slices.Equal(diff.MissingFromEnv, []string{"ENV_KEY"}) {
		t.Errorf("MissingFromEnv = %v, want [ENV_KEY]", diff.MissingFromEnv)
	}
}
