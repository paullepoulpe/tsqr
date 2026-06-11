// Package osvfs re-exports tsgo's OS-backed virtual file system constructor.
package osvfs

import (
	"github.com/microsoft/typescript-go/internal/vfs"
	"github.com/microsoft/typescript-go/internal/vfs/osvfs"
)

// FS returns an OS-backed vfs.FS.
func FS() vfs.FS { return osvfs.FS() }
