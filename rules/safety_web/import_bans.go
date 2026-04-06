package safety_web

import (
	"github.com/paullepoulpe/tsqr"
)

// BanLegacyConversions bans legacy unsafe conversion functions from safevalues.
func BanLegacyConversions(r tsqr.Rule) {
	r.SetName("ban-legacy-conversions")
	r.SetDescription("Legacy conversions to safe values require security review")

	safevalues := &tsqr.Module{Path: "safevalues/unsafe/reviewed"}

	legacyFunctions := []string{
		"legacyUnsafeHtml",
		"legacyUnsafeScript",
		"legacyUnsafeScriptUrl",
		"legacyConversionToHtml",
		"legacyConversionToScript",
		"legacyConversionToScriptUrl",
	}

	for _, fn := range legacyFunctions {
		imp := safevalues.Export(fn)
		args := &tsqr.CaptureVariadic{}
		r.On(tsqr.Pattern("%e(%e)", imp, args), func(ctx *tsqr.RuleContext) {
			ctx.Report(ctx.Node(), "Use of legacy conversions to safe values requires security reviews and approval.")
		})
	}
}

// BanReviewedConversions bans reviewed conversion functions from safevalues.
func BanReviewedConversions(r tsqr.Rule) {
	r.SetName("ban-reviewed-conversions")
	r.SetDescription("Reviewed conversions to safe values require security review")

	safevalues := &tsqr.Module{Path: "safevalues/unsafe/reviewed"}

	reviewedFunctions := []string{
		"htmlSafeByReview",
		"scriptSafeByReview",
		"scriptUrlSafeByReview",
		"htmlFromStringKnownToSatisfyTypeContract",
		"scriptFromStringKnownToSatisfyTypeContract",
		"scriptUrlFromStringKnownToSatisfyTypeContract",
	}

	for _, fn := range reviewedFunctions {
		imp := safevalues.Export(fn)
		args := &tsqr.CaptureVariadic{}
		r.On(tsqr.Pattern("%e(%e)", imp, args), func(ctx *tsqr.RuleContext) {
			ctx.Report(ctx.Node(), "Use of reviewed conversions to safe values requires security reviews and approval.")
		})
	}
}
