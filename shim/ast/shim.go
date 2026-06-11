package ast

import "github.com/microsoft/typescript-go/internal/ast"
import _ "unsafe"

// Core AST types
type Node = ast.Node
type NodeList = ast.NodeList
type Kind = ast.Kind
type NodeFlags = ast.NodeFlags
type Visitor = ast.Visitor
type NodeFactory = ast.NodeFactory
type NodeFactoryHooks = ast.NodeFactoryHooks

// SourceFile
type SourceFile = ast.SourceFile
type SourceFileParseOptions = ast.SourceFileParseOptions
type ExternalModuleIndicatorOptions = ast.ExternalModuleIndicatorOptions

// Declarations
type Declaration = ast.Declaration
type FunctionDeclaration = ast.FunctionDeclaration
type ClassDeclaration = ast.ClassDeclaration
type VariableDeclaration = ast.VariableDeclaration
type VariableDeclarationList = ast.VariableDeclarationList
type VariableStatement = ast.VariableStatement
type ParameterDeclaration = ast.ParameterDeclaration

// Expressions
type Expression = ast.Expression
type CallExpression = ast.CallExpression
type NewExpression = ast.NewExpression
type BinaryExpression = ast.BinaryExpression
type PropertyAccessExpression = ast.PropertyAccessExpression
type ElementAccessExpression = ast.ElementAccessExpression
type ArrowFunction = ast.ArrowFunction
type FunctionExpression = ast.FunctionExpression
type ParenthesizedExpression = ast.ParenthesizedExpression
type ArrayLiteralExpression = ast.ArrayLiteralExpression
type ObjectLiteralExpression = ast.ObjectLiteralExpression
type SpreadElement = ast.SpreadElement
type AwaitExpression = ast.AwaitExpression
type ConditionalExpression = ast.ConditionalExpression
type PrefixUnaryExpression = ast.PrefixUnaryExpression
type PostfixUnaryExpression = ast.PostfixUnaryExpression
type TemplateExpression = ast.TemplateExpression
type TaggedTemplateExpression = ast.TaggedTemplateExpression

// Statements
type Statement = ast.Statement
type StatementList = ast.StatementList
type Block = ast.Block
type IfStatement = ast.IfStatement
type ForStatement = ast.ForStatement
type ForInOrOfStatement = ast.ForInOrOfStatement
type WhileStatement = ast.WhileStatement
type DoStatement = ast.DoStatement
type ReturnStatement = ast.ReturnStatement
type ExpressionStatement = ast.ExpressionStatement
type SwitchStatement = ast.SwitchStatement
type CaseBlock = ast.CaseBlock
type CaseOrDefaultClause = ast.CaseOrDefaultClause
type TryStatement = ast.TryStatement
type CatchClause = ast.CatchClause
type ThrowStatement = ast.ThrowStatement

// Identifiers and literals
type Identifier = ast.Identifier
type PrivateIdentifier = ast.PrivateIdentifier
type StringLiteral = ast.StringLiteral
type NumericLiteral = ast.NumericLiteral
type NoSubstitutionTemplateLiteral = ast.NoSubstitutionTemplateLiteral
type TemplateHead = ast.TemplateHead
type TemplateMiddle = ast.TemplateMiddle
type TemplateTail = ast.TemplateTail
type TemplateSpan = ast.TemplateSpan
type LiteralLikeNode = ast.LiteralLikeNode

// Type nodes
type TypeNode = ast.TypeNode
type TypeReferenceNode = ast.TypeReferenceNode

// Imports and exports
type ImportDeclaration = ast.ImportDeclaration
type ImportClause = ast.ImportClause
type ImportSpecifier = ast.ImportSpecifier
type NamespaceImport = ast.NamespaceImport
type NamedImports = ast.NamedImports
type ExportDeclaration = ast.ExportDeclaration
type ExportAssignment = ast.ExportAssignment
type ExportSpecifier = ast.ExportSpecifier
type NamespaceExport = ast.NamespaceExport
type NamedExports = ast.NamedExports
type ImportAttributes = ast.ImportAttributes
type ImportAttribute = ast.ImportAttribute
type ExternalModuleReference = ast.ExternalModuleReference

// Binding
type BindingElement = ast.BindingElement
type BindingPattern = ast.BindingPattern

// Property-related
type PropertyAssignment = ast.PropertyAssignment
type ShorthandPropertyAssignment = ast.ShorthandPropertyAssignment
type SpreadAssignment = ast.SpreadAssignment
type ComputedPropertyName = ast.ComputedPropertyName

// Modifiers
type ModifierFlags = ast.ModifierFlags
type ModifierLike = ast.ModifierLike
type ModifierList = ast.ModifierList

// Symbols
type Symbol = ast.Symbol
type SymbolFlags = ast.SymbolFlags

const (
	SymbolFlagsValue     = ast.SymbolFlagsValue
	SymbolFlagsType      = ast.SymbolFlagsType
	SymbolFlagsNamespace = ast.SymbolFlagsNamespace
)

// Diagnostics
type Diagnostic = ast.Diagnostic
// DiagnosticCategory may not exist in this tsgo version

// Comments
type CommentRange = ast.CommentRange
type CommentDirective = ast.CommentDirective

// Entity names
type EntityName = ast.EntityName
type ModuleName = ast.ModuleName

// Tokens
type TokenNode = ast.TokenNode

// Kind constants — core node kinds needed for matching
const (
	// Identifiers and literals
	KindIdentifier                     = ast.KindIdentifier
	KindPrivateIdentifier              = ast.KindPrivateIdentifier
	KindStringLiteral                  = ast.KindStringLiteral
	KindNumericLiteral                 = ast.KindNumericLiteral
	KindBigIntLiteral                  = ast.KindBigIntLiteral
	KindRegularExpressionLiteral       = ast.KindRegularExpressionLiteral
	KindNoSubstitutionTemplateLiteral  = ast.KindNoSubstitutionTemplateLiteral
	KindTemplateHead                   = ast.KindTemplateHead
	KindTemplateMiddle                 = ast.KindTemplateMiddle
	KindTemplateTail                   = ast.KindTemplateTail

	// Keywords
	KindTrueKeyword     = ast.KindTrueKeyword
	KindFalseKeyword    = ast.KindFalseKeyword
	KindNullKeyword     = ast.KindNullKeyword
	KindUndefinedKeyword = ast.KindUndefinedKeyword
	KindThisKeyword     = ast.KindThisKeyword
	KindSuperKeyword    = ast.KindSuperKeyword
	KindVoidKeyword     = ast.KindVoidKeyword
	KindTypeOfKeyword   = ast.KindTypeOfKeyword
	KindNewKeyword      = ast.KindNewKeyword
	KindDeleteKeyword   = ast.KindDeleteKeyword
	KindAwaitKeyword    = ast.KindAwaitKeyword
	KindYieldKeyword    = ast.KindYieldKeyword
	KindConstKeyword    = ast.KindConstKeyword
	KindLetKeyword      = ast.KindLetKeyword
	KindVarKeyword      = ast.KindVarKeyword
	KindAsKeyword       = ast.KindAsKeyword
	KindExportKeyword   = ast.KindExportKeyword
	KindImportKeyword   = ast.KindImportKeyword
	KindDefaultKeyword  = ast.KindDefaultKeyword

	// Punctuation
	KindOpenBraceToken    = ast.KindOpenBraceToken
	KindCloseBraceToken   = ast.KindCloseBraceToken
	KindOpenParenToken    = ast.KindOpenParenToken
	KindCloseParenToken   = ast.KindCloseParenToken
	KindOpenBracketToken  = ast.KindOpenBracketToken
	KindCloseBracketToken = ast.KindCloseBracketToken
	KindDotToken          = ast.KindDotToken
	KindSemicolonToken    = ast.KindSemicolonToken
	KindCommaToken        = ast.KindCommaToken
	KindColonToken        = ast.KindColonToken
	KindEqualsToken       = ast.KindEqualsToken
	KindQuestionToken     = ast.KindQuestionToken
	KindExclamationToken  = ast.KindExclamationToken
	KindDotDotDotToken    = ast.KindDotDotDotToken
	KindEqualsGreaterThanToken = ast.KindEqualsGreaterThanToken

	// Operators
	KindPlusToken              = ast.KindPlusToken
	KindMinusToken             = ast.KindMinusToken
	KindAsteriskToken          = ast.KindAsteriskToken
	KindSlashToken             = ast.KindSlashToken
	KindPercentToken           = ast.KindPercentToken
	KindAmpersandToken         = ast.KindAmpersandToken
	KindBarToken               = ast.KindBarToken
	KindAmpersandAmpersandToken = ast.KindAmpersandAmpersandToken
	KindBarBarToken            = ast.KindBarBarToken
	KindQuestionQuestionToken  = ast.KindQuestionQuestionToken
	KindEqualsEqualsToken      = ast.KindEqualsEqualsToken
	KindEqualsEqualsEqualsToken = ast.KindEqualsEqualsEqualsToken
	KindExclamationEqualsToken = ast.KindExclamationEqualsToken
	KindExclamationEqualsEqualsToken = ast.KindExclamationEqualsEqualsToken
	KindLessThanToken          = ast.KindLessThanToken
	KindGreaterThanToken       = ast.KindGreaterThanToken
	KindLessThanEqualsToken    = ast.KindLessThanEqualsToken
	KindGreaterThanEqualsToken = ast.KindGreaterThanEqualsToken
	KindInstanceOfKeyword      = ast.KindInstanceOfKeyword
	KindInKeyword              = ast.KindInKeyword

	// Expressions
	KindCallExpression             = ast.KindCallExpression
	KindNewExpression              = ast.KindNewExpression
	KindPropertyAccessExpression   = ast.KindPropertyAccessExpression
	KindElementAccessExpression    = ast.KindElementAccessExpression
	KindBinaryExpression           = ast.KindBinaryExpression
	KindConditionalExpression      = ast.KindConditionalExpression
	KindPrefixUnaryExpression      = ast.KindPrefixUnaryExpression
	KindPostfixUnaryExpression     = ast.KindPostfixUnaryExpression
	KindParenthesizedExpression    = ast.KindParenthesizedExpression
	KindArrayLiteralExpression     = ast.KindArrayLiteralExpression
	KindObjectLiteralExpression    = ast.KindObjectLiteralExpression
	KindArrowFunction              = ast.KindArrowFunction
	KindFunctionExpression         = ast.KindFunctionExpression
	KindSpreadElement              = ast.KindSpreadElement
	KindAwaitExpression            = ast.KindAwaitExpression
	KindYieldExpression            = ast.KindYieldExpression
	KindDeleteExpression           = ast.KindDeleteExpression
	KindTypeOfExpression           = ast.KindTypeOfExpression
	KindVoidExpression             = ast.KindVoidExpression
	KindTaggedTemplateExpression   = ast.KindTaggedTemplateExpression
	KindTemplateExpression         = ast.KindTemplateExpression
	KindTemplateSpan               = ast.KindTemplateSpan
	KindAsExpression               = ast.KindAsExpression
	KindSatisfiesExpression        = ast.KindSatisfiesExpression
	KindTypeAssertionExpression    = ast.KindTypeAssertionExpression
	KindNonNullExpression          = ast.KindNonNullExpression
	KindMetaProperty               = ast.KindMetaProperty
	KindComputedPropertyName       = ast.KindComputedPropertyName

	// Statements
	KindBlock                  = ast.KindBlock
	KindVariableStatement      = ast.KindVariableStatement
	KindVariableDeclarationList = ast.KindVariableDeclarationList
	KindVariableDeclaration    = ast.KindVariableDeclaration
	KindExpressionStatement    = ast.KindExpressionStatement
	KindIfStatement            = ast.KindIfStatement
	KindForStatement           = ast.KindForStatement
	KindForInStatement         = ast.KindForInStatement
	KindForOfStatement         = ast.KindForOfStatement
	KindWhileStatement         = ast.KindWhileStatement
	KindDoStatement            = ast.KindDoStatement
	KindReturnStatement        = ast.KindReturnStatement
	KindSwitchStatement        = ast.KindSwitchStatement
	KindCaseClause             = ast.KindCaseClause
	KindDefaultClause          = ast.KindDefaultClause
	KindCaseBlock              = ast.KindCaseBlock
	KindBreakStatement         = ast.KindBreakStatement
	KindContinueStatement      = ast.KindContinueStatement
	KindThrowStatement         = ast.KindThrowStatement
	KindTryStatement           = ast.KindTryStatement
	KindCatchClause            = ast.KindCatchClause
	KindLabeledStatement       = ast.KindLabeledStatement
	KindWithStatement          = ast.KindWithStatement
	KindEmptyStatement         = ast.KindEmptyStatement
	KindDebuggerStatement      = ast.KindDebuggerStatement

	// Declarations
	KindFunctionDeclaration    = ast.KindFunctionDeclaration
	KindClassDeclaration       = ast.KindClassDeclaration
	KindInterfaceDeclaration   = ast.KindInterfaceDeclaration
	KindTypeAliasDeclaration   = ast.KindTypeAliasDeclaration
	KindEnumDeclaration        = ast.KindEnumDeclaration
	KindEnumMember             = ast.KindEnumMember
	KindModuleDeclaration      = ast.KindModuleDeclaration
	KindParameter         = ast.KindParameter
	KindPropertyDeclaration    = ast.KindPropertyDeclaration
	KindMethodDeclaration      = ast.KindMethodDeclaration
	KindConstructor       = ast.KindConstructor
	KindGetAccessor       = ast.KindGetAccessor
	KindSetAccessor       = ast.KindSetAccessor
	KindIndexSignature    = ast.KindIndexSignature

	// Imports and exports
	KindImportDeclaration      = ast.KindImportDeclaration
	KindImportClause           = ast.KindImportClause
	KindImportSpecifier        = ast.KindImportSpecifier
	KindNamespaceImport        = ast.KindNamespaceImport
	KindNamedImports           = ast.KindNamedImports
	KindExportDeclaration      = ast.KindExportDeclaration
	KindExportAssignment       = ast.KindExportAssignment
	KindExportSpecifier        = ast.KindExportSpecifier
	KindNamespaceExport        = ast.KindNamespaceExport
	KindNamedExports           = ast.KindNamedExports
	KindExternalModuleReference = ast.KindExternalModuleReference
	KindImportEqualsDeclaration = ast.KindImportEqualsDeclaration

	// Binding patterns
	KindObjectBindingPattern = ast.KindObjectBindingPattern
	KindArrayBindingPattern  = ast.KindArrayBindingPattern
	KindBindingElement       = ast.KindBindingElement

	// Object literal members
	KindPropertyAssignment          = ast.KindPropertyAssignment
	KindShorthandPropertyAssignment = ast.KindShorthandPropertyAssignment
	KindSpreadAssignment            = ast.KindSpreadAssignment

	// Type nodes
	KindTypeReference = ast.KindTypeReference

	// Source file
	KindSourceFile     = ast.KindSourceFile
	KindEndOfFile      = ast.KindEndOfFile

	// Misc
	KindSyntaxList     = ast.KindSyntaxList
)

// Node predicates
//go:linkname IsIdentifier github.com/microsoft/typescript-go/internal/ast.IsIdentifier
func IsIdentifier(node *Node) bool

//go:linkname IsStringLiteral github.com/microsoft/typescript-go/internal/ast.IsStringLiteral
func IsStringLiteral(node *Node) bool

//go:linkname IsNumericLiteral github.com/microsoft/typescript-go/internal/ast.IsNumericLiteral
func IsNumericLiteral(node *Node) bool

//go:linkname IsCallExpression github.com/microsoft/typescript-go/internal/ast.IsCallExpression
func IsCallExpression(node *Node) bool

//go:linkname IsPropertyAccessExpression github.com/microsoft/typescript-go/internal/ast.IsPropertyAccessExpression
func IsPropertyAccessExpression(node *Node) bool

//go:linkname IsElementAccessExpression github.com/microsoft/typescript-go/internal/ast.IsElementAccessExpression
func IsElementAccessExpression(node *Node) bool

//go:linkname IsBinaryExpression github.com/microsoft/typescript-go/internal/ast.IsBinaryExpression
func IsBinaryExpression(node *Node) bool

//go:linkname IsArrowFunction github.com/microsoft/typescript-go/internal/ast.IsArrowFunction
func IsArrowFunction(node *Node) bool

//go:linkname IsFunctionDeclaration github.com/microsoft/typescript-go/internal/ast.IsFunctionDeclaration
func IsFunctionDeclaration(node *Node) bool

//go:linkname IsFunctionExpression github.com/microsoft/typescript-go/internal/ast.IsFunctionExpression
func IsFunctionExpression(node *Node) bool

//go:linkname IsClassDeclaration github.com/microsoft/typescript-go/internal/ast.IsClassDeclaration
func IsClassDeclaration(node *Node) bool

//go:linkname IsVariableStatement github.com/microsoft/typescript-go/internal/ast.IsVariableStatement
func IsVariableStatement(node *Node) bool

//go:linkname IsVariableDeclaration github.com/microsoft/typescript-go/internal/ast.IsVariableDeclaration
func IsVariableDeclaration(node *Node) bool

//go:linkname IsBlock github.com/microsoft/typescript-go/internal/ast.IsBlock
func IsBlock(node *Node) bool

//go:linkname IsIfStatement github.com/microsoft/typescript-go/internal/ast.IsIfStatement
func IsIfStatement(node *Node) bool

//go:linkname IsReturnStatement github.com/microsoft/typescript-go/internal/ast.IsReturnStatement
func IsReturnStatement(node *Node) bool

//go:linkname IsExpressionStatement github.com/microsoft/typescript-go/internal/ast.IsExpressionStatement
func IsExpressionStatement(node *Node) bool

//go:linkname IsImportDeclaration github.com/microsoft/typescript-go/internal/ast.IsImportDeclaration
func IsImportDeclaration(node *Node) bool

//go:linkname IsExportDeclaration github.com/microsoft/typescript-go/internal/ast.IsExportDeclaration
func IsExportDeclaration(node *Node) bool

//go:linkname IsStatement github.com/microsoft/typescript-go/internal/ast.IsStatement
func IsStatement(node *Node) bool

//go:linkname IsExpression github.com/microsoft/typescript-go/internal/ast.IsExpression
func IsExpression(node *Node) bool

//go:linkname IsDeclaration github.com/microsoft/typescript-go/internal/ast.IsDeclaration
func IsDeclaration(node *Node) bool

//go:linkname IsFunctionLike github.com/microsoft/typescript-go/internal/ast.IsFunctionLike
func IsFunctionLike(node *Node) bool

//go:linkname IsClassLike github.com/microsoft/typescript-go/internal/ast.IsClassLike
func IsClassLike(node *Node) bool

// Tree walking
//go:linkname FindAncestor github.com/microsoft/typescript-go/internal/ast.FindAncestor
func FindAncestor(node *Node, callback func(*Node) bool) *Node

//go:linkname FindAncestorKind github.com/microsoft/typescript-go/internal/ast.FindAncestorKind
func FindAncestorKind(node *Node, kind Kind) *Node

//go:linkname GetSourceFileOfNode github.com/microsoft/typescript-go/internal/ast.GetSourceFileOfNode
func GetSourceFileOfNode(node *Node) *SourceFile

//go:linkname SetParentInChildren github.com/microsoft/typescript-go/internal/ast.SetParentInChildren
func SetParentInChildren(node *Node)

//go:linkname IsNodeDescendantOf github.com/microsoft/typescript-go/internal/ast.IsNodeDescendantOf
func IsNodeDescendantOf(node *Node, ancestor *Node) bool

// Node accessors
//go:linkname GetNameOfDeclaration github.com/microsoft/typescript-go/internal/ast.GetNameOfDeclaration
func GetNameOfDeclaration(node *Node) *Node

//go:linkname GetTextOfPropertyName github.com/microsoft/typescript-go/internal/ast.GetTextOfPropertyName
func GetTextOfPropertyName(name *Node) string

//go:linkname SkipParentheses github.com/microsoft/typescript-go/internal/ast.SkipParentheses
func SkipParentheses(node *Node) *Node

//go:linkname SkipOuterExpressions github.com/microsoft/typescript-go/internal/ast.SkipOuterExpressions
func SkipOuterExpressions(node *Node) *Node

// Factory
//go:linkname NewNodeFactory github.com/microsoft/typescript-go/internal/ast.NewNodeFactory
func NewNodeFactory(hooks NodeFactoryHooks) *NodeFactory
