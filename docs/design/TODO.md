# Design TODO

Topics to discuss and document. Check off as they are resolved.

## Matching
- [x] Matching imported symbols (Module/Import structs, lightweight import map)
- [x] Matching indexed symbols (IndexedMatcher returns positions via PendingQuery, uses them internally in Match())

## Performance
- [x] Indexable matcher for fast traversal (IndexableMatcher interface, Kind-indexed dispatch)
- [x] Searchable matchers / file scoping (PendingQuery, batching by type, soundness)
- [x] Runner configuration — explicit files or autosearch via corpus + Searchable matchers, no directory walking
- [ ] Corpus API — how the code index / search API is abstracted

## Replacement
- [x] Replacement API (Replacement interface, ReplacementContext, Template)
- [x] Replacing importable symbols & auto-import (Import as dual Matcher/Replacement, AddImport)
- [x] Auto-removal of imported symbols that were completely replaced — scope-aware reference counting during walk, dead specifier removal after replacements
- [x] Replacement diffing — automatic text-level diff to minimize TextEdits, reduces false conflicts

## Project structure
- [x] Package layout — single module, fat root + runner separated, standard rules as separate module

## Testing
- [x] Testing — snapshot-based rule testing with .expected/.diagnostics files, -update flag, TestRule helper

## Rules
- [x] Rule API (basic shape, On() semantics, conflicting replacements)
- [x] Typed vs untyped rules — RequiresTypes() marker, single Matcher interface, nil TypeChecker when untyped
