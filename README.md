# dotdiff

A very small CLI for keeping `.env` and `.env.example` in sync.

Adding a variable to one file and forgetting the other is a recurring source of breakage.
`dotdiff` reports the drift and fixes it, in either direction.

No dependencies — stdlib Go, one static binary.

## Install

```bash
go install github.com/esaiaswestberg/dotdiff@latest
```

## Commands

Every command takes `-env` (default `.env`), `-example` (default `.env.example`) and `-y`.

| Command | What it does |
| --- | --- |
| `dotdiff diff` | Report keys present in one file but not the other, plus duplicate keys. Always exits 0. |
| `dotdiff check` | Same analysis, silent on success, **exits 1** on drift. For pre-commit and CI. |
| `dotdiff sync` | Rewrite `.env` using `.env.example`'s comments, ordering and spacing, keeping `.env`'s values. |
| `dotdiff example` | Rewrite `.env.example` from `.env` with every value blanked. |
| `dotdiff fill` | Append `.env.example`'s missing keys to `.env` as `KEY=`, leaving existing content alone. |

## Writing is confirmed

`sync`, `example` and `fill` rewrite a file in place. Each one first prints exactly what
is about to change — including any keys `sync` would drop — and then asks:

```
.env will be rewritten using .env.example's layout, keeping its values.
1 key(s) absent from .env.example will be lost:
  - OLD_DEBUG_FLAG
Overwrite .env? [y/N]
```

Anything but `y`/`yes` aborts with exit code 1 and touches nothing. A bare Enter is a no.

If the command would not change the file at all, it says so and never prompts.

Pass `-y` to skip the prompt. This is **required** in CI, git hooks or anywhere stdin is
not a terminal — `dotdiff` refuses to write rather than assuming yes, so piping `y` in
will not work.

```bash
dotdiff sync -y
```

## Examples

```bash
dotdiff diff
```

```
Missing from .env:
  + STRIPE_WEBHOOK_SECRET
Missing from .env.example:
  - OLD_DEBUG_FLAG
Duplicate keys in .env:
  ! DATABASE_URL (2x)
```

Added a key to `.env.example` and need it locally:

```bash
dotdiff fill
```

Added a key to `.env` and forgot to document it:

```bash
dotdiff example
```

Reformat `.env` to match the example's layout, keeping your values:

```bash
dotdiff sync
```

As a pre-commit hook:

```bash
dotdiff check
```

## Behaviour notes

- Keys are split on the **first** `=`, so values may contain `=` (`DSN=user=me;pass=x`).
- A leading `export ` is stripped when reading keys and preserved when writing.
- Comments, blank lines and indentation are preserved verbatim.
- When a key is assigned twice, the last assignment wins — as in a shell.
- `sync` drops keys that `.env.example` does not mention, and lists each one before asking
  to confirm. Run `dotdiff example` first if you want to keep them.
- `example` blanks every value, so a secret can never leak into the committed file.

## Development

```bash
go test ./...
```

## License

MIT — see [LICENSE](LICENSE).
