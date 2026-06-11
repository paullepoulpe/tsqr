// Package program builds tsgo typed programs for type-aware rule matching.
//
// A Program wraps a tsgo compiler.Program plus a shared checker. It is built
// from a set of root files with a synthesized tsconfig (DOM + ESNext libs,
// allowJs) so that DOM globals like document/Element resolve, enabling
// receiver-type checks. Building never fails fatally: if tsgo cannot construct
// a program, callers fall back to untyped (pattern-only) processing.
package program

import (
	"context"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/bundled"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/compiler"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/tsoptions"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"
)

// Program is a typed tsgo program with a shared checker.
type Program struct {
	inner   *compiler.Program
	checker *checker.Checker
	release func()
	byPath  map[string]*ast.SourceFile
}

// Options configures program construction.
type Options struct {
	// RootDir is the base directory the synthesized tsconfig resolves against.
	RootDir string
	// Files is the explicit list of root files (absolute paths).
	Files []string
	// Libs overrides the default lib set ("dom", "dom.iterable", "esnext").
	Libs []string
}

type parseConfigHost struct {
	fs  vfs.FS
	cwd string
}

func (h *parseConfigHost) FS() vfs.FS                  { return h.fs }
func (h *parseConfigHost) GetCurrentDirectory() string { return h.cwd }

// New builds a typed program over the given files. It returns nil if a typed
// program cannot be constructed (including on an internal tsgo panic);
// callers should then process untyped.
func New(opts Options) (prog *Program) {
	defer func() {
		if r := recover(); r != nil {
			prog = nil
		}
	}()
	if len(opts.Files) == 0 {
		return nil
	}
	libs := opts.Libs
	if len(libs) == 0 {
		libs = []string{"dom", "dom.iterable", "esnext"}
	}

	fs := bundled.WrapFS(osvfs.FS())
	cwd := opts.RootDir
	if cwd == "" {
		cwd = "/"
	}

	host := compiler.NewCompilerHost(cwd, fs, bundled.LibPath(), nil, nil)

	configJSON := map[string]any{
		"compilerOptions": map[string]any{
			"allowJs":                    true,
			"checkJs":                    false,
			"noEmit":                     true,
			"lib":                        libs,
			"target":                     "esnext",
			"module":                     "esnext",
			"moduleResolution":           "bundler",
			"allowImportingTsExtensions": true,
			"skipLibCheck":               true,
			"noResolve":                  false,
		},
		"files": opts.Files,
	}

	parsed := tsoptions.ParseJsonConfigFileContent(
		configJSON,
		&parseConfigHost{fs: fs, cwd: cwd},
		cwd,
		nil,
		tspathJoin(cwd, "tsconfig.json"),
		nil,
		nil,
		nil,
	)
	if parsed == nil {
		return nil
	}

	inner := compiler.NewProgram(compiler.ProgramOptions{
		Config: parsed,
		Host:   host,
	})
	if inner == nil {
		return nil
	}

	chk, release := inner.GetTypeChecker(context.Background())
	if chk == nil {
		return nil
	}

	byPath := make(map[string]*ast.SourceFile)
	for _, sf := range inner.SourceFiles() {
		byPath[sf.FileName()] = sf
	}

	return &Program{
		inner:   inner,
		checker: chk,
		release: release,
		byPath:  byPath,
	}
}

// Checker returns the shared type checker.
func (p *Program) Checker() *checker.Checker { return p.checker }

// SourceFile returns the program's parsed SourceFile for the given path, or
// nil if the program does not include it.
func (p *Program) SourceFile(fileName string) *ast.SourceFile {
	if p == nil {
		return nil
	}
	return p.byPath[fileName]
}

// SourceFiles returns all non-library source files in the program.
func (p *Program) SourceFiles() []*ast.SourceFile {
	if p == nil {
		return nil
	}
	return p.inner.SourceFiles()
}

// Close releases checker resources.
func (p *Program) Close() {
	if p != nil && p.release != nil {
		p.release()
		p.release = nil
	}
}

// Options exposes the program's effective compiler options.
func (p *Program) Options() *core.CompilerOptions {
	return p.inner.Options()
}

func tspathJoin(a, b string) string {
	if a == "" {
		return b
	}
	if a[len(a)-1] == '/' {
		return a + b
	}
	return a + "/" + b
}
