package parser

import "github.com/microsoft/typescript-go/internal/ast"
import "github.com/microsoft/typescript-go/internal/core"
import _ "github.com/microsoft/typescript-go/internal/parser"
import _ "unsafe"

//go:linkname ParseSourceFile github.com/microsoft/typescript-go/internal/parser.ParseSourceFile
func ParseSourceFile(opts ast.SourceFileParseOptions, sourceText string, scriptKind core.ScriptKind) *ast.SourceFile
