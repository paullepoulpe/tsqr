// Package compiler re-exports tsgo's program-construction surface. Methods on
// *Program (SourceFiles, GetTypeChecker, ...) come through the type alias.
package compiler

import (
	"github.com/microsoft/typescript-go/internal/compiler"
	"github.com/microsoft/typescript-go/internal/diagnostics"
	"github.com/microsoft/typescript-go/internal/tsoptions"
	"github.com/microsoft/typescript-go/internal/vfs"
)

type (
	Program        = compiler.Program
	ProgramOptions = compiler.ProgramOptions
	CompilerHost   = compiler.CompilerHost
)

// NewProgram builds a program from the given options.
func NewProgram(opts ProgramOptions) *Program { return compiler.NewProgram(opts) }

// NewCompilerHost builds a compiler host over the given file system. trace and
// extendedConfigCache may be nil.
func NewCompilerHost(
	currentDirectory string,
	fs vfs.FS,
	defaultLibraryPath string,
	extendedConfigCache tsoptions.ExtendedConfigCache,
	trace func(msg *diagnostics.Message, args ...any),
) CompilerHost {
	return compiler.NewCompilerHost(currentDirectory, fs, defaultLibraryPath, extendedConfigCache, trace)
}
