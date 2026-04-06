package runner

import (
	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/internal"
)

// ResultCollector receives results as files are processed.
// Must be safe for concurrent use.
type ResultCollector interface {
	OnFileResult(result *FileResult)
}

// FileResult contains all diagnostics and edits for a single file.
type FileResult struct {
	File         string
	Diagnostics  []tsqr.Diagnostic
	Edits        []internal.DiffEdit
	AddedImports []tsqr.AddedImport
}
