package safety_web

import (
	"github.com/paullepoulpe/tsqr"
)

// safevalues exposes its escape-hatch conversions under restricted/* (current)
// and the historical unsafe/* aliases. Ban both locations.
var (
	legacyModules   = []string{"safevalues/restricted/legacy", "safevalues/unsafe/legacy"}
	reviewedModules = []string{"safevalues/restricted/reviewed", "safevalues/unsafe/reviewed"}
)

// BanLegacyConversions bans legacy unsafe conversion functions from safevalues.
func BanLegacyConversions(r tsqr.Rule) {
	r.SetName("ban-legacy-conversions")
	r.SetDescription("Legacy conversions to safe values require security review")

	legacyFunctions := []string{
		"legacyUnsafeHtml",
		"legacyUnsafeScript",
		"legacyUnsafeScriptUrl",
		"legacyConversionToHtml",
		"legacyConversionToScript",
		"legacyConversionToScriptUrl",
	}

	for _, modPath := range legacyModules {
		mod := &tsqr.Module{Path: modPath}
		for _, fn := range legacyFunctions {
			imp := mod.Export(fn)
			args := &tsqr.CaptureVariadic{}
			r.On(tsqr.Pattern("%e(%e)", imp, args), func(ctx *tsqr.RuleContext) {
				ctx.Report(ctx.Node(), "Use of legacy conversions to safe values requires security reviews and approval.")
			})
		}
	}
}

// BanReviewedConversions bans reviewed conversion functions from safevalues.
func BanReviewedConversions(r tsqr.Rule) {
	r.SetName("ban-reviewed-conversions")
	r.SetDescription("Reviewed conversions to safe values require security review")

	reviewedFunctions := []string{
		"htmlSafeByReview",
		"scriptSafeByReview",
		"scriptUrlSafeByReview",
		"htmlFromStringKnownToSatisfyTypeContract",
		"scriptFromStringKnownToSatisfyTypeContract",
		"scriptUrlFromStringKnownToSatisfyTypeContract",
	}

	for _, modPath := range reviewedModules {
		mod := &tsqr.Module{Path: modPath}
		for _, fn := range reviewedFunctions {
			imp := mod.Export(fn)
			args := &tsqr.CaptureVariadic{}
			r.On(tsqr.Pattern("%e(%e)", imp, args), func(ctx *tsqr.RuleContext) {
				ctx.Report(ctx.Node(), "Use of reviewed conversions to safe values requires security reviews and approval.")
			})
		}
	}
}
