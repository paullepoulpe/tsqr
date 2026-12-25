// Package ast exposes the compiler node types and syntax kinds used by tsqr.
package ast

import "github.com/microsoft/TypeScript/tsc/internal/ast"

type Node = ast.Node
type NodeList = ast.NodeList
type Kind = ast.Kind
type SourceFile = ast.SourceFile

const (
	KindAmpersandAmpersandToken                = ast.KindAmpersandAmpersandToken
	KindAmpersandToken                         = ast.KindAmpersandToken
	KindArrayLiteralExpression                 = ast.KindArrayLiteralExpression
	KindArrowFunction                          = ast.KindArrowFunction
	KindAsExpression                           = ast.KindAsExpression
	KindAsteriskAsteriskToken                  = ast.KindAsteriskAsteriskToken
	KindAsteriskToken                          = ast.KindAsteriskToken
	KindAwaitExpression                        = ast.KindAwaitExpression
	KindBarBarToken                            = ast.KindBarBarToken
	KindBarToken                               = ast.KindBarToken
	KindBigIntLiteral                          = ast.KindBigIntLiteral
	KindBinaryExpression                       = ast.KindBinaryExpression
	KindCallExpression                         = ast.KindCallExpression
	KindCaretToken                             = ast.KindCaretToken
	KindCommaToken                             = ast.KindCommaToken
	KindConditionalExpression                  = ast.KindConditionalExpression
	KindDeleteExpression                       = ast.KindDeleteExpression
	KindElementAccessExpression                = ast.KindElementAccessExpression
	KindEqualsEqualsEqualsToken                = ast.KindEqualsEqualsEqualsToken
	KindEqualsEqualsToken                      = ast.KindEqualsEqualsToken
	KindEqualsToken                            = ast.KindEqualsToken
	KindExclamationEqualsEqualsToken           = ast.KindExclamationEqualsEqualsToken
	KindExclamationEqualsToken                 = ast.KindExclamationEqualsToken
	KindExpressionStatement                    = ast.KindExpressionStatement
	KindFalseKeyword                           = ast.KindFalseKeyword
	KindFunctionExpression                     = ast.KindFunctionExpression
	KindGreaterThanGreaterThanGreaterThanToken = ast.KindGreaterThanGreaterThanGreaterThanToken
	KindGreaterThanGreaterThanToken            = ast.KindGreaterThanGreaterThanToken
	KindIdentifier                             = ast.KindIdentifier
	KindLessThanLessThanToken                  = ast.KindLessThanLessThanToken
	KindMinusToken                             = ast.KindMinusToken
	KindNewExpression                          = ast.KindNewExpression
	KindNoSubstitutionTemplateLiteral          = ast.KindNoSubstitutionTemplateLiteral
	KindNonNullExpression                      = ast.KindNonNullExpression
	KindNullKeyword                            = ast.KindNullKeyword
	KindNumericLiteral                         = ast.KindNumericLiteral
	KindObjectLiteralExpression                = ast.KindObjectLiteralExpression
	KindParenthesizedExpression                = ast.KindParenthesizedExpression
	KindPercentToken                           = ast.KindPercentToken
	KindPlusToken                              = ast.KindPlusToken
	KindPostfixUnaryExpression                 = ast.KindPostfixUnaryExpression
	KindPrefixUnaryExpression                  = ast.KindPrefixUnaryExpression
	KindPropertyAccessExpression               = ast.KindPropertyAccessExpression
	KindPropertyAssignment                     = ast.KindPropertyAssignment
	KindQuestionQuestionToken                  = ast.KindQuestionQuestionToken
	KindRegularExpressionLiteral               = ast.KindRegularExpressionLiteral
	KindSatisfiesExpression                    = ast.KindSatisfiesExpression
	KindSlashToken                             = ast.KindSlashToken
	KindSpreadAssignment                       = ast.KindSpreadAssignment
	KindSpreadElement                          = ast.KindSpreadElement
	KindStringLiteral                          = ast.KindStringLiteral
	KindSuperKeyword                           = ast.KindSuperKeyword
	KindTaggedTemplateExpression               = ast.KindTaggedTemplateExpression
	KindTemplateExpression                     = ast.KindTemplateExpression
	KindThisKeyword                            = ast.KindThisKeyword
	KindTrueKeyword                            = ast.KindTrueKeyword
	KindTypeAssertionExpression                = ast.KindTypeAssertionExpression
	KindTypeOfExpression                       = ast.KindTypeOfExpression
	KindVoidExpression                         = ast.KindVoidExpression
	KindYieldExpression                        = ast.KindYieldExpression
)
