// Package safety_web implements security rules from Google's safety-web project.
// These rules detect dangerous DOM APIs and unsafe patterns that can lead to XSS.
//
// Rules that check DOM property types (e.g., Element.innerHTML) operate in
// best-effort mode without type checking — they match on property names which
// may produce false positives on non-DOM objects with the same property names.
package safety_web

import (
	"github.com/paullepoulpe/tsqr"
)

// AllRules returns all safety-web rules.
func AllRules() []tsqr.RuleFunc {
	return []tsqr.RuleFunc{
		// Global name bans
		BanEvalCalls,
		BanFunctionCalls,
		BanWorkerCalls,
		BanSharedWorkerCalls,
		BanWorkerImportScripts,

		// DOM property bans (method calls)
		BanDocumentWriteCalls,
		BanDocumentWritelnCalls,
		BanDOMParserParseFromString,
		BanElementInsertAdjacentHTML,
		BanRangeCreateContextualFragment,
		BanScriptAppendChildCalls,
		BanServiceWorkerContainerRegister,
		BanTrustedTypesCreatePolicy,
		BanDocumentExecCommand,

		// DOM property write bans (assignments)
		BanElementInnerHTMLAssignments,
		BanElementOuterHTMLAssignments,
		BanBaseHrefAssignments,
		BanIframeSrcdocAssignments,
		BanObjectDataAssignments,
		BanScriptSrcAssignments,
		BanScriptContentAssignments,
		BanElementSetAttribute,
		BanWindowStringFunctionDef,

		// Safevalues import bans
		BanLegacyConversions,
		BanReviewedConversions,
	}
}
