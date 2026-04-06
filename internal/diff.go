package internal

// DiffEdit represents a minimal text edit from diffing.
type DiffEdit struct {
	Pos     int
	End     int
	NewText string
}

// ComputeMinimalEdits diffs oldText against newText and returns minimal edits.
// The basePos is added to all edit positions to translate from local to absolute positions.
func ComputeMinimalEdits(oldText, newText string, basePos int) []DiffEdit {
	if oldText == newText {
		return nil
	}

	// Find common prefix
	prefixLen := 0
	minLen := len(oldText)
	if len(newText) < minLen {
		minLen = len(newText)
	}
	for prefixLen < minLen && oldText[prefixLen] == newText[prefixLen] {
		prefixLen++
	}

	// Find common suffix (from the end, not overlapping with prefix)
	suffixLen := 0
	maxSuffix := len(oldText) - prefixLen
	if len(newText)-prefixLen < maxSuffix {
		maxSuffix = len(newText) - prefixLen
	}
	for suffixLen < maxSuffix &&
		oldText[len(oldText)-1-suffixLen] == newText[len(newText)-1-suffixLen] {
		suffixLen++
	}

	// The differing region
	oldDiff := oldText[prefixLen : len(oldText)-suffixLen]
	newDiff := newText[prefixLen : len(newText)-suffixLen]

	if oldDiff == "" && newDiff == "" {
		return nil
	}

	return []DiffEdit{{
		Pos:     basePos + prefixLen,
		End:     basePos + prefixLen + len(oldDiff),
		NewText: newDiff,
	}}
}

// CheckConflicts checks if any edits overlap.
// Returns the indices of the first pair of conflicting edits, or -1, -1 if none.
func CheckConflicts(edits []DiffEdit) (int, int) {
	// Simple O(n^2) check — fine for the expected number of edits per file
	for i := 0; i < len(edits); i++ {
		for j := i + 1; j < len(edits); j++ {
			if edits[i].Pos < edits[j].End && edits[j].Pos < edits[i].End {
				return i, j
			}
		}
	}
	return -1, -1
}
