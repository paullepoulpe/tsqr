# Testing

## Rule Testing

Rules are tested using snapshot-based testing. Each rule's test data lives in a `testdata/` directory alongside the rule.

### File Convention

```
testdata/
    basic_import.ts              # input source file
    basic_import.ts.expected     # expected source after replacements
    basic_import.ts.diagnostics  # expected diagnostic output
```

- **`.ts`** — the input file, processed by the rule.
- **`.expected`** — the expected source after all replacements are applied. If absent, the runner asserts that no replacements were produced.
- **`.diagnostics`** — the expected diagnostic output. If absent, the runner asserts that no diagnostics were produced.

### Diagnostic Format

Diagnostics follow a format similar to high-quality compiler/linter output:

```
basic_import.ts:3:5: error[migrate-logger]: Use newLogger instead.

  3 | oldLogger.log("hello")
    | ^^^^^^^^^^^^^^^^^^^^^^
```

Format: `file:line:col: error[rule-name]: message`, followed by the source line and a caret underline spanning the reported node.

There is no severity distinction — all diagnostics are errors.

### Test Helper

A test helper runs a rule against all `.ts` files in a `testdata/` directory and compares actual output to snapshots:

```go
func TestMigrateLogger(t *testing.T) {
    tsqr.TestRule(t, MigrateLogger, "testdata/")
}
```

`TestRule` iterates over all `.ts` files in the directory (excluding `.expected` and `.diagnostics` files), runs the rule, and:

1. Compares the transformed source to the `.expected` file (if present).
2. Compares the formatted diagnostics to the `.diagnostics` file (if present).
3. If neither `.expected` nor `.diagnostics` exists, asserts that the rule produced no output for that file.

### Snapshot Updating

Running tests with `-update` overwrites `.expected` and `.diagnostics` files with actual output:

```bash
go test ./rules/migrate_logger/ -update
```

This makes it easy to bootstrap snapshots for new test cases or update them after intentional changes.

## Unit Testing Internal Components

### Pattern

- Input: pattern string + source code snippet
- Assert: match/no match, correct node bindings at each placeholder position
- Small, self-contained TS/JS snippets as inline strings

### Import Matching

- Input: source file with various import styles + an `Import` matcher
- Assert: correct match/no match for identifiers and property accesses
- Cover: named, aliased, default, namespace imports, and shadowed identifiers

### Replacement & Template

- Input: a `Replacement` (Template, Capture, Import) + a `ReplacementContext`
- Assert: correct generated text, correct `EnsureImport` calls

### Replacement Diffing

- Input: original text span + replacement text
- Assert: minimal `TextEdit` list
- Pure function, easy to test with string pairs

### Import Reference Tracking & Dead Specifier Removal

- Input: full source file + a set of replacements
- Assert: correct set of dead specifiers, correct surviving imports
- Integration-level: requires parsing, import map, and replacement application

### Conflict Detection

- Input: two rules producing replacements for overlapping spans
- Assert: conflict error reported
