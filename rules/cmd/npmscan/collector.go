package main

import (
	"os"
	"sync"

	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/runner"
)

// aggregator collects diagnostics from a runner.
type aggregator struct {
	mu sync.Mutex
	d  []tsqr.Diagnostic
}

func (a *aggregator) OnFileResult(r *runner.FileResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.d = append(a.d, r.Diagnostics...)
}

func (a *aggregator) diags() []tsqr.Diagnostic {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.d
}

// lineCache memoizes file contents to convert byte offsets to line numbers.
// Safe for concurrent use by the scan workers.
type lineCache struct {
	mu    sync.Mutex
	files map[string]string
}

func lineOf(d tsqr.Diagnostic) int {
	return globalLineCache.lineOf(d.File, d.Pos)
}

var globalLineCache = &lineCache{files: map[string]string{}}

func (c *lineCache) lineOf(file string, pos int) int {
	c.mu.Lock()
	src, ok := c.files[file]
	if !ok {
		b, _ := os.ReadFile(file)
		src = string(b)
		c.files[file] = src
	}
	c.mu.Unlock()
	line := 1
	for i := 0; i < pos && i < len(src); i++ {
		if src[i] == '\n' {
			line++
		}
	}
	return line
}
