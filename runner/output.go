package runner

import (
	"fmt"
	"io"
	"os"
	"sync"

)

// ApplyCollector applies replacements to files in-place.
type ApplyCollector struct {
	mu      sync.Mutex
	applied int
	errors  []error
}

func (c *ApplyCollector) OnFileResult(result *FileResult) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(result.Edits) == 0 {
		return
	}

	content, err := os.ReadFile(result.File)
	if err != nil {
		c.errors = append(c.errors, fmt.Errorf("reading %s: %w", result.File, err))
		return
	}

	modified := ApplyEdits(string(content), result.Edits)
	if err := os.WriteFile(result.File, []byte(modified), 0o644); err != nil {
		c.errors = append(c.errors, fmt.Errorf("writing %s: %w", result.File, err))
		return
	}

	c.applied++
}

// Applied returns the number of files modified.
func (c *ApplyCollector) Applied() int { return c.applied }

// Errors returns any errors encountered.
func (c *ApplyCollector) Errors() []error { return c.errors }

// DiffCollector prints diagnostics and a unified diff to a writer.
type DiffCollector struct {
	mu sync.Mutex
	w  io.Writer
}

// NewDiffCollector creates a DiffCollector writing to w.
func NewDiffCollector(w io.Writer) *DiffCollector {
	return &DiffCollector{w: w}
}

func (c *DiffCollector) OnFileResult(result *FileResult) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Print diagnostics
	if len(result.Diagnostics) > 0 {
		content, err := os.ReadFile(result.File)
		if err != nil {
			return
		}
		source := string(content)
		for _, d := range result.Diagnostics {
			fmt.Fprintln(c.w, d.Format(source))
			fmt.Fprintln(c.w)
		}
	}

	// Print diff
	if len(result.Edits) > 0 {
		content, err := os.ReadFile(result.File)
		if err != nil {
			return
		}
		source := string(content)
		modified := ApplyEdits(source, result.Edits)
		printSimpleDiff(c.w, result.File, source, modified)
	}
}

// DiagnosticCollector only prints diagnostics (no replacements).
type DiagnosticCollector struct {
	mu    sync.Mutex
	w     io.Writer
	count int
}

// NewDiagnosticCollector creates a DiagnosticCollector writing to w.
func NewDiagnosticCollector(w io.Writer) *DiagnosticCollector {
	return &DiagnosticCollector{w: w}
}

func (c *DiagnosticCollector) OnFileResult(result *FileResult) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(result.Diagnostics) == 0 {
		return
	}

	content, err := os.ReadFile(result.File)
	if err != nil {
		return
	}
	source := string(content)
	for _, d := range result.Diagnostics {
		fmt.Fprintln(c.w, d.Format(source))
		fmt.Fprintln(c.w)
		c.count++
	}
}

// Count returns the number of diagnostics printed.
func (c *DiagnosticCollector) Count() int { return c.count }

// printSimpleDiff prints a simple line-based diff between old and new text.
func printSimpleDiff(w io.Writer, filename, oldText, newText string) {
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)

	fmt.Fprintf(w, "--- %s\n", filename)
	fmt.Fprintf(w, "+++ %s\n", filename)

	// Simple line-by-line comparison
	maxLines := len(oldLines)
	if len(newLines) > maxLines {
		maxLines = len(newLines)
	}

	for i := 0; i < maxLines; i++ {
		oldLine := ""
		newLine := ""
		if i < len(oldLines) {
			oldLine = oldLines[i]
		}
		if i < len(newLines) {
			newLine = newLines[i]
		}

		if oldLine != newLine {
			if i < len(oldLines) {
				fmt.Fprintf(w, "-%s\n", oldLine)
			}
			if i < len(newLines) {
				fmt.Fprintf(w, "+%s\n", newLine)
			}
		} else {
			fmt.Fprintf(w, " %s\n", oldLine)
		}
	}
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// Ensure collectors implement the interface.
var (
	_ ResultCollector = (*ApplyCollector)(nil)
	_ ResultCollector = (*DiffCollector)(nil)
	_ ResultCollector = (*DiagnosticCollector)(nil)
)
