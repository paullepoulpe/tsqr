// Package host isolates access to the pinned TypeScript compiler internals.
package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	_ "unsafe"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"
)

type Program = compiler.Program

// Parse selects the dialect from the file extension.
func Parse(file, src string) *ast.SourceFile {
	path := tspath.RootedFilePath(file)
	return parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path}, src, core.GetScriptKindFromFileName(path))
}

var Assignment = ast.IsAssignmentOperator

// Start skips the whitespace and comments before a node.
func Start(source string, pos int) int { return scanner.SkipTrivia(source, pos) }

// configHost reads tsconfig files. Content mappers are packages that run code,
// so a project cannot turn them on here.
type configHost struct{ fs vfs.FS }

func (h configHost) FS() vfs.FS                                                    { return h.fs }
func (h configHost) IsContentMapperPackageAllowed(tspath.RootedDirectoryPath) bool { return false }

// Open builds a program from a tsconfig file, or from files with browser
// defaults when project is empty.
func Open(project string, files []string, checkers int) (*Program, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	root := tspath.RootedDirectoryPathFromAbsolute(filepath.ToSlash(cwd))
	fs := bundled.WrapFS(osvfs.FS())
	overrides := core.CompilerOptions{Checkers: &checkers}
	var config *tsoptions.ParsedCommandLine
	if project != "" {
		var diagnostics []*ast.Diagnostic
		config, diagnostics = tsoptions.GetParsedCommandLineOfConfigFile(tspath.ToRootedFilePath(filepath.ToSlash(project), root), &overrides, nil, configHost{fs}, nil)
		if config == nil {
			return nil, fmt.Errorf("cannot read %s: %d errors", project, len(diagnostics))
		}
		if len(config.FileNames()) == 0 {
			return nil, errors.New("the project has no files")
		}
	} else {
		overrides.Target = core.ScriptTargetES2022
		overrides.AllowJs = core.TSTrue
		overrides.Strict = core.TSTrue
		names := make([]tspath.RootedFilePath, len(files))
		for i, name := range files {
			names[i] = tspath.ToRootedFilePath(filepath.ToSlash(name), root)
		}
		config = tsoptions.NewParsedCommandLine(&overrides, names, nil, root, fs.CaseSensitivity())
	}
	return compiler.NewProgram(context.Background(), compiler.ProgramOptions{
		ProgramConfig: compiler.ProgramConfig{Config: config},
		ProgramHosts:  compiler.ProgramHosts{Host: compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil)},
	})
}

// SourceFiles lists the project's own code, without libraries and declarations.
func SourceFiles(p *Program) []string {
	var out []string
	for _, f := range p.GetSourceFiles() {
		name := string(f.FileName())
		if !f.IsDeclarationFile && !strings.HasSuffix(name, ".json") && !p.IsSourceFileFromExternalLibrary(f) && !strings.Contains(name, "/node_modules/") {
			out = append(out, name)
		}
	}
	return out
}

// Each visits files with their checker, one goroutine per checker.
func Each(p *Program, files []string, visit func(i int, f *ast.SourceFile, c *Checker)) {
	ctx := context.Background()
	modules := moduleIndex(p)
	p.ForEachCheckerParallel(func(_ int, own *checker.Checker) {
		c := &Checker{Checker: own, program: p, modules: modules, types: map[TypeRef][]*checker.Type{}}
		for i, name := range files {
			f := p.GetSourceFile(tspath.RootedFilePath(name))
			if f == nil {
				continue
			}
			if owner, _ := p.GetTypeCheckerForFile(ctx, f); owner == own {
				visit(i, f, c)
			}
		}
	})
}

//go:linkname assignable github.com/microsoft/TypeScript/tsc/internal/checker.(*Checker).isTypeAssignableTo
func assignable(c *checker.Checker, from, to *checker.Type) bool

// Evidence is what the checker knows about an expression.
type Evidence uint8

const (
	Unknown   Evidence = iota // no checker, any, unknown, or no declaration
	Unrelated                 // definitely something else
	Broad                     // only a supertype of a target
	Partial                   // some union members qualify
	Typed                     // every possible value qualifies
)

const uninformative = checker.TypeFlagsAnyOrUnknown | checker.TypeFlagsNever

func members(t *checker.Type) []*checker.Type {
	if t.Flags()&checker.TypeFlagsUnion != 0 {
		return t.Types()
	}
	return []*checker.Type{t}
}

func summarize(total, yes int, unknown, broad bool) Evidence {
	switch {
	case yes == total:
		return Typed
	case yes > 0:
		return Partial
	case unknown:
		return Unknown
	case broad:
		return Broad
	}
	return Unrelated
}

// Relation compares n with the union of the named types. See Checker.named for
// the names. Those the program does not declare are ignored.
func Relation(c *Checker, n *ast.Node, names ...string) Evidence {
	if c == nil {
		return Unknown
	}
	refs := make([]TypeRef, len(names))
	for i, name := range names {
		refs[i].Name = name
	}
	return RelationTo(c, n, refs...)
}

func RelationTo(c *Checker, n *ast.Node, names ...TypeRef) Evidence {
	if c == nil || n == nil {
		return Unknown
	}
	var targets []*checker.Type
	for _, name := range names {
		targets = append(targets, c.named(name)...)
	}
	if len(targets) == 0 {
		return Unknown
	}
	parts := members(c.GetTypeAtLocation(n))
	yes, unknown, broad, total := 0, false, false, 0
	for _, part := range parts {
		if part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0 && len(parts) > 1 {
			continue // a nullish receiver cannot reach the operation
		}
		total++
		if part.Flags()&uninformative != 0 {
			unknown = true
			continue
		}
		for _, target := range targets {
			if c.fits(part, target) {
				yes++
				break
			}
			broad = broad || assignable(c.Checker, target, part)
		}
	}
	return summarize(total, yes, unknown, broad)
}

// Stringy reports whether n can evaluate to a string.
func Stringy(c *Checker, n *ast.Node) Evidence {
	if c == nil {
		return Unknown
	}
	parts := members(c.GetTypeAtLocation(n))
	yes, unknown := 0, false
	for _, part := range parts {
		if part.Flags()&uninformative != 0 {
			unknown = true
		} else if part.Flags()&checker.TypeFlagsStringLike != 0 {
			yes++
		}
	}
	return summarize(len(parts), yes, unknown, false)
}

// Global reports whether identifier n refers to the global value of its name.
func Global(f *ast.SourceFile, c *Checker, n *ast.Node) Evidence {
	switch {
	case Resolve(f, n).Origin != Free:
		return Unrelated
	case c == nil || c.ResolveName(n.Text(), nil, ast.SymbolFlagsValue, false) == nil:
		return Unknown
	}
	return Typed
}

// Consumed reports whether anything uses the value of expression n.
func Consumed(n *ast.Node) bool {
	for n.Parent.Kind == ast.KindParenthesizedExpression {
		n = n.Parent
	}
	return n.Parent.Kind != ast.KindExpressionStatement
}

// Uncast returns the expression under parentheses and type assertions.
func Uncast(n *ast.Node) *ast.Node {
	for {
		switch n.Kind {
		case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindNonNullExpression, ast.KindTypeAssertionExpression:
			n = n.Expression()
		default:
			return n
		}
	}
}
