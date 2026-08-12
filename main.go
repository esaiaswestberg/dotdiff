// Command dotdiff keeps a .env file and its .env.example counterpart in sync.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/esaiaswestberg/dotdiff/internal/envfile"
)

const usage = `dotdiff — keep .env and .env.example in sync

Usage:
  dotdiff <command> [flags]

Commands:
  diff      Report keys present in one file but not the other
  check     Same as diff, but silent on success and exits 1 on drift
  sync      Rewrite .env using .env.example's layout, keeping .env's values
  example   Rewrite .env.example from .env with every value blanked
  fill      Append .env.example's missing keys to .env as empty assignments

sync, example and fill rewrite a file in place and ask for confirmation first.

Flags:
  -env      path to the env file      (default ".env")
  -example  path to the example file  (default ".env.example")
  -y        skip the confirmation prompt (required when stdin is not a terminal)
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		var exit exitError
		if errors.As(err, &exit) {
			os.Exit(int(exit))
		}
		fmt.Fprintln(os.Stderr, "dotdiff:", err)
		os.Exit(1)
	}
}

// exitError carries an exit status that is not an error worth printing.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func run(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return exitError(2)
	}

	command := args[0]

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	envPath := flags.String("env", ".env", "path to the env file")
	examplePath := flags.String("example", ".env.example", "path to the example file")
	assumeYes := flags.Bool("y", false, "skip the confirmation prompt")

	switch command {
	case "diff", "check", "sync", "example", "fill":
		if err := flags.Parse(args[1:]); err != nil {
			return exitError(2)
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		return exitError(2)
	}

	switch command {
	case "diff":
		return runDiff(*envPath, *examplePath, false)
	case "check":
		return runDiff(*envPath, *examplePath, true)
	case "sync":
		return runSync(*envPath, *examplePath, *assumeYes)
	case "example":
		return runExample(*envPath, *examplePath, *assumeYes)
	case "fill":
		return runFill(*envPath, *examplePath, *assumeYes)
	}

	panic("unreachable")
}

func runDiff(envPath, examplePath string, quiet bool) error {
	env, example, err := parseBoth(envPath, examplePath)
	if err != nil {
		return err
	}

	diff := envfile.Compare(env, example)
	if diff.InSync() {
		if !quiet {
			fmt.Printf("%s and %s are in sync\n", envPath, examplePath)
		}
		return nil
	}

	report(diff, envPath, examplePath)
	if quiet {
		return exitError(1)
	}
	return nil
}

func report(diff envfile.Diff, envPath, examplePath string) {
	printKeys := func(heading string, marker byte, keys []string) {
		if len(keys) == 0 {
			return
		}
		fmt.Println(heading)
		for _, key := range keys {
			fmt.Printf("  %c %s\n", marker, key)
		}
	}

	printKeys("Missing from "+envPath+":", '+', diff.MissingFromEnv)
	printKeys("Missing from "+examplePath+":", '-', diff.MissingFromExample)

	printDuplicates := func(path string, dupes []envfile.Duplicate) {
		if len(dupes) == 0 {
			return
		}
		fmt.Printf("Duplicate keys in %s:\n", path)
		for _, d := range dupes {
			fmt.Printf("  ! %s (%dx)\n", d.Key, d.Count)
		}
	}

	printDuplicates(envPath, diff.EnvDuplicates)
	printDuplicates(examplePath, diff.ExampleDuplicates)
}

func runSync(envPath, examplePath string, assumeYes bool) error {
	env, example, err := parseBoth(envPath, examplePath)
	if err != nil {
		return err
	}

	result, dropped := envfile.Sync(env, example)
	if unchanged(env, result) {
		fmt.Printf("%s already matches %s's layout\n", envPath, examplePath)
		return nil
	}

	fmt.Printf("%s will be rewritten using %s's layout, keeping its values.\n", envPath, examplePath)
	if len(dropped) > 0 {
		fmt.Printf("%d key(s) absent from %s will be lost:\n", len(dropped), examplePath)
		for _, key := range dropped {
			fmt.Printf("  - %s\n", key)
		}
	}

	if err := confirm(fmt.Sprintf("Overwrite %s?", envPath), assumeYes); err != nil {
		return err
	}

	if err := result.Write(); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n", envPath)
	return nil
}

func runExample(envPath, examplePath string, assumeYes bool) error {
	env, err := envfile.Parse(envPath)
	if err != nil {
		return err
	}

	result := envfile.Example(env, examplePath)

	// The example file need not exist yet; say so rather than treating a missing
	// file as an error.
	existing, err := envfile.Parse(examplePath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Printf("%s will be created from %s with every value blanked.\n", examplePath, envPath)
	case err != nil:
		return err
	case unchanged(existing, result):
		fmt.Printf("%s is already up to date with %s\n", examplePath, envPath)
		return nil
	default:
		fmt.Printf("%s will be replaced by %s with every value blanked.\n", examplePath, envPath)
	}

	if err := confirm(fmt.Sprintf("Overwrite %s?", examplePath), assumeYes); err != nil {
		return err
	}

	if err := result.Write(); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n", examplePath)
	return nil
}

func runFill(envPath, examplePath string, assumeYes bool) error {
	example, err := envfile.Parse(examplePath)
	if err != nil {
		return err
	}

	// A missing .env is the normal starting point for fill, so treat it as empty
	// rather than an error.
	env, err := envfile.Parse(envPath)
	if errors.Is(err, fs.ErrNotExist) {
		env = envfile.ParseBytes(nil)
		env.Path = envPath
	} else if err != nil {
		return err
	}

	result, added := envfile.Fill(env, example)
	if len(added) == 0 {
		fmt.Printf("%s already has every key from %s\n", envPath, examplePath)
		return nil
	}

	fmt.Printf("%d key(s) will be appended to %s:\n", len(added), envPath)
	for _, key := range added {
		fmt.Printf("  + %s\n", key)
	}

	if err := confirm(fmt.Sprintf("Append to %s?", envPath), assumeYes); err != nil {
		return err
	}

	if err := result.Write(); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n", envPath)
	return nil
}

// unchanged reports whether writing result would leave the file byte-identical.
func unchanged(before, result *envfile.File) bool {
	return bytes.Equal(before.Bytes(), result.Bytes())
}

// errNonInteractive is returned when there is no terminal to answer the prompt.
var errNonInteractive = errors.New("no terminal to confirm at; pass -y to write non-interactively")

// confirm asks for a y/N confirmation on the terminal before a file is written.
// It returns a non-nil error — which the caller should propagate rather than
// writing — whenever the answer is anything but yes.
func confirm(prompt string, assumeYes bool) error {
	if assumeYes {
		return nil
	}

	// Without a terminal there is nobody to answer, and defaulting to yes would
	// defeat the point of the prompt. Scripts should pass -y deliberately.
	// A pipe or regular file is caught here; /dev/null and a closed stdin are
	// character devices and pass this check, so they surface as EOF below.
	info, err := os.Stdin.Stat()
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return errNonInteractive
	}

	fmt.Printf("%s [y/N] ", prompt)

	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if errors.Is(err, io.EOF) && strings.TrimSpace(line) == "" {
		fmt.Println()
		return errNonInteractive
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}

	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	default:
		fmt.Println("aborted")
		return exitError(1)
	}
}

func parseBoth(envPath, examplePath string) (env, example *envfile.File, err error) {
	if env, err = envfile.Parse(envPath); err != nil {
		return nil, nil, err
	}
	if example, err = envfile.Parse(examplePath); err != nil {
		return nil, nil, err
	}
	return env, example, nil
}
