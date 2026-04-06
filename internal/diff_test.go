package internal

import "testing"

func TestDiffIdentical(t *testing.T) {
	edits := ComputeMinimalEdits("hello", "hello", 0)
	if len(edits) != 0 {
		t.Fatalf("expected no edits, got %d", len(edits))
	}
}

func TestDiffSimpleReplacement(t *testing.T) {
	edits := ComputeMinimalEdits("oldLogger.log(msg)", "newLogger.log(msg)", 10)
	if len(edits) != 1 {
		t.Fatalf("expected 1 edit, got %d", len(edits))
	}
	e := edits[0]
	// "old" → "new" — the common suffix "Logger.log(msg)" is preserved
	if e.Pos != 10 || e.End != 13 || e.NewText != "new" {
		t.Fatalf("expected edit [10:13] -> 'new', got [%d:%d] -> %q", e.Pos, e.End, e.NewText)
	}
}

func TestDiffMiddleChange(t *testing.T) {
	edits := ComputeMinimalEdits("logger.log(msg)", "logger.info(msg)", 0)
	if len(edits) != 1 {
		t.Fatalf("expected 1 edit, got %d", len(edits))
	}
	e := edits[0]
	if e.NewText != "info" {
		t.Fatalf("expected 'info', got %q", e.NewText)
	}
}

func TestDiffEntirelyDifferent(t *testing.T) {
	edits := ComputeMinimalEdits("abc", "xyz", 5)
	if len(edits) != 1 {
		t.Fatalf("expected 1 edit, got %d", len(edits))
	}
	e := edits[0]
	if e.Pos != 5 || e.End != 8 || e.NewText != "xyz" {
		t.Fatalf("expected edit [5:8] -> 'xyz', got [%d:%d] -> %q", e.Pos, e.End, e.NewText)
	}
}

func TestConflictsNone(t *testing.T) {
	edits := []DiffEdit{
		{Pos: 0, End: 5, NewText: "hello"},
		{Pos: 10, End: 15, NewText: "world"},
	}
	i, j := CheckConflicts(edits)
	if i != -1 {
		t.Fatalf("expected no conflicts, got [%d, %d]", i, j)
	}
}

func TestConflictsOverlapping(t *testing.T) {
	edits := []DiffEdit{
		{Pos: 0, End: 10, NewText: "hello"},
		{Pos: 5, End: 15, NewText: "world"},
	}
	i, j := CheckConflicts(edits)
	if i != 0 || j != 1 {
		t.Fatalf("expected conflict [0, 1], got [%d, %d]", i, j)
	}
}
