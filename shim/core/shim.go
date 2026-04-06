package core

import "github.com/microsoft/typescript-go/internal/core"
import _ "unsafe"

// Types
type TextRange = core.TextRange
type TextPos = core.TextPos
type ScriptKind = core.ScriptKind
type LanguageVariant = core.LanguageVariant
type CompilerOptions = core.CompilerOptions

// ScriptKind constants
const (
	ScriptKindUnknown  = core.ScriptKindUnknown
	ScriptKindJS       = core.ScriptKindJS
	ScriptKindJSX      = core.ScriptKindJSX
	ScriptKindTS       = core.ScriptKindTS
	ScriptKindTSX      = core.ScriptKindTSX
	ScriptKindExternal = core.ScriptKindExternal
	ScriptKindJSON     = core.ScriptKindJSON
	ScriptKindDeferred = core.ScriptKindDeferred
)

// TextRange constructors and utilities
//go:linkname NewTextRange github.com/microsoft/typescript-go/internal/core.NewTextRange
func NewTextRange(pos int, end int) TextRange

//go:linkname ComputeECMALineStarts github.com/microsoft/typescript-go/internal/core.ComputeECMALineStarts
func ComputeECMALineStarts(text string) []TextPos

//go:linkname PositionToLineAndByteOffset github.com/microsoft/typescript-go/internal/core.PositionToLineAndByteOffset
func PositionToLineAndByteOffset(lineStarts []TextPos, position int) (int, int)

//go:linkname GetScriptKindFromFileName github.com/microsoft/typescript-go/internal/core.GetScriptKindFromFileName
func GetScriptKindFromFileName(fileName string) ScriptKind
