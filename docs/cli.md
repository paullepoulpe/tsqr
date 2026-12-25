# Command line

Start with a query that finds the code you care about. Add a replacement to see which matches can be edited. Nothing is written until you pass `-fix`.

```text
tsqr -pattern EXPR [options] PATH...
tsqr -pattern EXPR [options] -project TSCONFIG
```

## From search to rewrite

Suppose a client library renames `send` to `publish`. First look for every call, regardless of receiver or argument count.

```sh
tsqr -pattern '$client.send($$$args)' src
```

If the results include unrelated clients, constrain the receiver. Run from the project root with dependencies installed. Project mode gets its file list from the config.

```sh
tsqr -project tsconfig.json -pattern '$client.send($$$args)' \
     -where 'client=client-lib#Client' -rewrite '$client.publish($$$args)'
```

Check the skipped and withheld counts. Add `-fix` to the command, inspect `git diff`, then rerun the search. A skipped candidate still needs type information. A withheld rewrite matched, but the engine could not apply the requested edit safely.

## Pattern syntax

| Pattern | What it selects |
| --- | --- |
| `send($body)` | Exactly one argument. Use `$body` in the replacement. |
| `send($_)` | Exactly one argument whose value you discard. |
| `send($body, $$$rest)` | One or more arguments. The remaining list may be empty. |
| `$x[$key] = $value` | A computed property assignment. |
| `$value ?? $fallback` | A nullish coalescing expression. |
| `$$state($value)` | A call to the literal identifier `$state`. |

A pattern needs an expression at its root, such as a call, constructor, member access, assignment or binary operation. A bare capture and a sequence of statements are invalid. Give each input capture a distinct name. List captures go last. Match optional chains and bracket access explicitly.

A capture represents syntax. `send($body)` can match `send(build(a, b))` because the nested call is one argument. The text `"send(value)"` inside a string does not match.

## Imports and aliases

Use `-from` to bind an identifier in the pattern and `-import` to bind one in the replacement. The name after `as` is the spelling you use in the query.

```sh
tsqr -from 'old-lib#default as logger' -pattern 'logger.info($msg)' \
     -import 'new-lib#info' -rewrite 'info($msg)' src
```

This follows the default import even in a file that calls it `log`. Import constraints inspect direct imports in that file. They do not follow arbitrary re-export chains.

| Spelling | Binding |
| --- | --- |
| `lib#parse` | Named export `parse` |
| `lib#parse as decode` | Named export `parse`, spelled `decode` in the query |
| `lib#default as client` | Default import |
| `lib#* as api` | Namespace import |

tsqr reuses existing imports and picks an available name on collision. Removing the last use of a binding can leave `import "old-lib";` to preserve module initialization. Pass `-retire old-lib` only if that initialization may also go away. Repeat import flags for multiple bindings.

## Files and types

| Input | Scope |
| --- | --- |
| `src test` | Walk files and directories. Skip declaration files, `node_modules` and `.git`. |
| `-typed src` | Check the selected files with browser defaults. |
| `-project tsconfig.json` | Use project settings, path aliases and file selection. Omit positional paths. |

Use `-where` with either typed mode. Write the capture name without `$`. Types can be globals, package exports or file exports relative to the working directory.

```sh
tsqr -typed -pattern '$el.innerHTML = $value' -where 'el=Element|ShadowRoot' src
```

A pipe allows either type. Repeat `-where` to require multiple conditions. TypeScript assignability can include subclasses and structurally compatible objects.

## What gets written

`-rewrite` describes a replacement. `-fix` writes automatic edits. The engine keeps captured source text, adds parentheses where needed and may adjust spacing. It can withhold edits that would discard comments, duplicate evaluation or introduce a module import into a script.

Edits inside a retained expression can compose. Conflicting edits leave that file unchanged. Other files may already have changed. Use a clean checkout and run the project’s tests afterward.

Custom rules can offer suggestions. `-fix -accept-suggestions` also applies the only or preferred suggestion without prompting.

## CI and exit codes

```sh
tsqr -pattern 'console.log($$$args)' -json -stats -jobs 4 src > findings.jsonl
```

`-json` writes one object per file to stdout. Ranges use zero-based UTF-8 byte offsets with an exclusive end. `-stats` writes totals and timings to stderr. `-jobs` controls concurrent file scans or checkers.

| Exit | Meaning |
| --- | --- |
| 0 | No findings. Check skips if you require full type coverage. |
| 1 | Findings in the original input, even after successful fixes. |
| 2 | Invalid options, setup failure or at least one file error. |
