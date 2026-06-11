package tsqr

import (
	"fmt"
	"strings"
)

// Diagnostic represents a reported issue.
type Diagnostic struct {
	File          string
	Pos           int
	End           int
	Message       string
	Rule          string
	LowConfidence bool // true when the rule fired without full type information
}

// Severity returns "warning" for low-confidence diagnostics, "error" otherwise.
func (d *Diagnostic) Severity() string {
	if d.LowConfidence {
		return "warning"
	}
	return "error"
}

// Format formats the diagnostic for display, including the source line and caret underline.
func (d *Diagnostic) Format(source string) string {
	// Compute line starts manually to avoid issues with core's function
	line, col := posToLineCol(source, d.Pos)

	var b strings.Builder
	fmt.Fprintf(&b, "%s:%d:%d: %s[%s]: %s\n", d.File, line, col, d.Severity(), d.Rule, d.Message)

	// Find the source line
	lineStart := 0
	currentLine := 1
	for i, ch := range source {
		if currentLine == line {
			lineStart = i
			break
		}
		if ch == '\n' {
			currentLine++
		}
	}
	lineEnd := len(source)
	for i := lineStart; i < len(source); i++ {
		if source[i] == '\n' {
			lineEnd = i
			break
		}
	}
	// Trim trailing newline
	for lineEnd > lineStart && (source[lineEnd-1] == '\n' || source[lineEnd-1] == '\r') {
		lineEnd--
	}
	sourceLine := source[lineStart:lineEnd]

	fmt.Fprintf(&b, "\n  %d | %s\n", line, sourceLine)

	// Caret underline
	underlineStart := d.Pos - lineStart
	underlineLen := d.End - d.Pos
	if underlineLen < 1 {
		underlineLen = 1
	}
	if underlineStart+underlineLen > len(sourceLine) {
		underlineLen = len(sourceLine) - underlineStart
	}
	if underlineStart < 0 {
		underlineStart = 0
	}

	prefix := fmt.Sprintf("  %d | ", line)
	fmt.Fprintf(&b, "%s%s%s",
		strings.Repeat(" ", len(prefix)),
		strings.Repeat(" ", underlineStart),
		strings.Repeat("^", underlineLen))

	return b.String()
}

// posToLineCol computes 1-based line and column from a byte offset.
func posToLineCol(source string, pos int) (int, int) {
	line := 1
	col := 1
	for i := 0; i < pos && i < len(source); i++ {
		if source[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}
