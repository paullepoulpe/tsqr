package runner

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/paullepoulpe/tsqr"
)

// MigrateLogger is a test rule that replaces old-logger with new-logger.
func MigrateLogger(r tsqr.Rule) {
	r.SetName("migrate-logger")
	r.SetDescription("Replace old-logger with new-logger")

	oldLoggerMod := &tsqr.Module{Path: "old-logger"}
	newLoggerMod := &tsqr.Module{Path: "new-logger"}

	oldLog := oldLoggerMod.Export("log")
	newLog := newLoggerMod.Export("info")
	msg := &tsqr.Capture{}

	r.On(tsqr.Pattern("%e(%e)", oldLog, msg), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Use new-logger instead")
		ctx.Replace(ctx.Node(), tsqr.Template("%e(%e)", newLog, msg))
	})
}

type testCollector struct {
	mu      sync.Mutex
	results []*FileResult
}

func (c *testCollector) OnFileResult(result *FileResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results = append(c.results, result)
}

func TestRunnerEndToEnd(t *testing.T) {
	// Get absolute path to test file
	testFile, err := filepath.Abs("testdata/migrate_logger.ts")
	if err != nil {
		t.Fatal(err)
	}

	collector := &testCollector{}
	runner := &Runner{
		Rules:     []tsqr.RuleFunc{MigrateLogger},
		Collector: collector,
	}

	err = runner.Run(RunOptions{Files: []string{testFile}})
	if err != nil {
		t.Fatalf("Runner.Run failed: %v", err)
	}

	if len(collector.results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(collector.results))
	}

	result := collector.results[0]

	// Should have diagnostics
	if len(result.Diagnostics) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d", len(result.Diagnostics))
	}

	for _, d := range result.Diagnostics {
		if d.Rule != "migrate-logger" {
			t.Fatalf("expected rule 'migrate-logger', got %q", d.Rule)
		}
		if d.Message != "Use new-logger instead" {
			t.Fatalf("unexpected message: %q", d.Message)
		}
	}

	// Should have edits
	if len(result.Edits) == 0 {
		t.Fatal("expected edits")
	}

	// Apply edits and check the result
	source, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatal(err)
	}
	modified := ApplyEdits(string(source), result.Edits)

	// The modified source should contain new-logger references
	if !strings.Contains(modified, "info(") {
		t.Fatalf("expected 'info(' in modified source, got:\n%s", modified)
	}
	if !strings.Contains(modified, "new-logger") {
		t.Fatalf("expected 'new-logger' in modified source, got:\n%s", modified)
	}

	t.Logf("Modified source:\n%s", modified)
}

func TestRunnerNoFiles(t *testing.T) {
	runner := &Runner{
		Rules: []tsqr.RuleFunc{MigrateLogger},
	}

	err := runner.Run(RunOptions{})
	if err == nil {
		t.Fatal("expected error for no files")
	}
}

func TestRunnerNoMatch(t *testing.T) {
	// Create a temp file with no matching code
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "no_match.ts")
	err := os.WriteFile(tmpFile, []byte(`const x = 1;`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	collector := &testCollector{}
	runner := &Runner{
		Rules:     []tsqr.RuleFunc{MigrateLogger},
		Collector: collector,
	}

	err = runner.Run(RunOptions{Files: []string{tmpFile}})
	if err != nil {
		t.Fatalf("Runner.Run failed: %v", err)
	}

	if len(collector.results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(collector.results))
	}

	result := collector.results[0]
	if len(result.Diagnostics) != 0 {
		t.Fatalf("expected 0 diagnostics, got %d", len(result.Diagnostics))
	}
	if len(result.Edits) != 0 {
		t.Fatalf("expected 0 edits, got %d", len(result.Edits))
	}
}
