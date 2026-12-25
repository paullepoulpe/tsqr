# Command line

[Quick start](../README.md) · [Rule author guide](rules.md)

```text
tsqr -pattern EXPR [options] FILE_OR_DIRECTORY...
tsqr -pattern EXPR [options] -project TSCONFIG
```

Put flags before paths and quote patterns with single quotes in a POSIX shell. A scan reads files until you add `-fix`. A rewrite without `-fix` reports available fixes without writing a diff.

## Match expressions

A pattern starts with a call, constructor, property access, assignment or supported binary expression. Each named input capture appears once. Reuse its name in the replacement to carry the original source across.

```sh
bin/tsqr -pattern '$client.old($$$args)' -rewrite '$client.new($$$args)' src
```

`$name` captures one expression. `$_` discards one. `$$$args` captures zero or more trailing arguments and must be last. `$$name` spells a literal identifier beginning with a dollar sign. Match computed access and optional chaining explicitly. A bare capture, a statement sequence and a wildcard in the middle of an argument list are unsupported.

## Resolve names

| Flag | Meaning |
| --- | --- |
| `-from 'lib#log'` | Match references to the imported export, including aliased imports. |
| `-import 'other#info'` | Bind the replacement’s `info` to an export. Reuse an existing import or add one with a free local name. |
| `-retire lib` | Remove the old module import when its last binding disappears. Use only if losing the module’s side effects is intentional. |
| `-where 'x=Element\|ShadowRoot'` | Require the captured expression to be assignable to one of these types. Requires a typed scan. |

These flags are repeatable. Use `'lib#default as client'` for a default import or `'lib#* as api'` for a namespace. Bind the local name in the pattern or template. Import matching works on direct imports in the current file. It does not trace an arbitrary chain of re-exports.

A type can be global, an export such as `client-lib#Client`, or a source file export such as `./src/client.ts#Client`. Resolve file paths from the working directory. Multiple `-where` flags must all pass.

## Choose files and type information

- **Paths** scan JS, JSX, TS, TSX and their module extensions recursively. Directory walks skip declaration files, `.git` and `node_modules`. Syntax scans resolve local bindings and imports.
- **`-typed` with paths** uses browser defaults. This is handy for a small sample without a project.
- **`-project tsconfig.json`** uses the project’s files and compiler options. Omit positional paths. Prefer this mode for package types, path aliases and project-specific libraries.

## Review and apply

`-fix` writes automatic edits. A rule can also offer suggestions. `-fix -accept-suggestions` selects the only or preferred suggestion when available. Ordinary `-rewrite` queries produce automatic fixes or explain why a rewrite was withheld.

Rewrites preserve captured text and may add parentheses or change spacing. A discarded comment, repeated evaluation of a capture or a new import in a script can prevent a rewrite. Compatible nested edits compose. Conflicting edits leave that file unchanged. Other files may already have been written.

## Automation

`-json` writes one JSON object per file to stdout. Positions use zero-based UTF-8 byte offsets with an exclusive end. `-stats` prints totals and timings on stderr. Set `-jobs N` to limit concurrent file scans or checkers.

| Exit | Meaning |
| --- | --- |
| 0 | No findings. Check the skipped count if you require type coverage. |
| 1 | Findings in the original input, including findings fixed during this run. |
| 2 | Invalid options, setup failure or at least one file error. |

For CI, rerun after applying edits. Treat exit code 2 separately so a parse error cannot be mistaken for a clean scan.
