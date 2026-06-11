// Package bundled re-exports tsgo's bundled-libs helpers. WrapFS makes the
// embedded lib.*.d.ts files (lib.dom.d.ts, lib.esnext.d.ts, ...) readable
// through a vfs.FS, and LibPath reports their virtual location.
package bundled

import (
	"github.com/microsoft/typescript-go/internal/bundled"
	"github.com/microsoft/typescript-go/internal/vfs"
)

// WrapFS wraps fs so bundled library files resolve.
func WrapFS(fs vfs.FS) vfs.FS { return bundled.WrapFS(fs) }

// LibPath returns the virtual directory containing the bundled lib files.
func LibPath() string { return bundled.LibPath() }
