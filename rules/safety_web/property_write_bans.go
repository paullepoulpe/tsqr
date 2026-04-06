package safety_web

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// BanElementInnerHTMLAssignments bans assignments to Element.innerHTML.
// Auto-fixes when the assigned value is an empty string or a plain-text
// string literal (no HTML special characters), replacing innerHTML with textContent.
func BanElementInnerHTMLAssignments(r tsqr.Rule) {
	r.SetName("ban-element-innerhtml-assignments")
	r.SetDescription("Assigning directly to Element#innerHTML can result in XSS vulnerabilities")

	obj := &tsqr.Capture{}
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.innerHTML = %e", obj, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Assigning directly to Element#innerHTML can result in XSS vulnerabilities.")

		if val.Node().Kind == ast.KindStringLiteral && !strings.ContainsAny(val.Node().Text(), "<>&") {
			ctx.Replace(ctx.Node(), tsqr.Template("%e.textContent = %e", obj, val))
		}
	})
}

// BanElementOuterHTMLAssignments bans assignments to Element.outerHTML.
func BanElementOuterHTMLAssignments(r tsqr.Rule) {
	r.SetName("ban-element-outerhtml-assignments")
	r.SetDescription("Assigning directly to Element#outerHTML can result in XSS vulnerabilities")

	obj := &tsqr.Capture{}
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.outerHTML = %e", obj, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Assigning directly to Element#outerHTML can result in XSS vulnerabilities.")
	})
}

// BanBaseHrefAssignments bans assignments to HTMLBaseElement.href.
func BanBaseHrefAssignments(r tsqr.Rule) {
	r.SetName("ban-base-href-assignments")
	r.SetDescription("Do not modify HTMLBaseElement#href")

	obj := &tsqr.Capture{}
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.href = %e", obj, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not modify HTMLBaseElement#href, as this can compromise all other efforts to sanitize unsafe URLs and lead to XSS.")
	})
}

// BanIframeSrcdocAssignments bans assignments to HTMLIFrameElement.srcdoc.
func BanIframeSrcdocAssignments(r tsqr.Rule) {
	r.SetName("ban-iframe-srcdoc-assignments")
	r.SetDescription("Assigning directly to HTMLIFrameElement#srcdoc can result in XSS vulnerabilities")

	obj := &tsqr.Capture{}
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.srcdoc = %e", obj, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Assigning directly to HTMLIFrameElement#srcdoc can result in XSS vulnerabilities.")
	})
}

// BanObjectDataAssignments bans assignments to HTMLObjectElement.data.
func BanObjectDataAssignments(r tsqr.Rule) {
	r.SetName("ban-object-data-assignments")
	r.SetDescription("Do not assign variables to HTMLObjectElement#data")

	obj := &tsqr.Capture{}
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.data = %e", obj, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not assign variables to HTMLObjectElement#data, as this can lead to XSS.")
	})
}

// BanScriptSrcAssignments bans assignments to HTMLScriptElement.src.
func BanScriptSrcAssignments(r tsqr.Rule) {
	r.SetName("ban-script-src-assignments")
	r.SetDescription("Do not assign variables to HTMLScriptElement#src")

	obj := &tsqr.Capture{}
	val := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.src = %e", obj, val), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not assign variables to HTMLScriptElement#src, as this can lead to XSS.")
	})
}

// BanScriptContentAssignments bans assignments to script element text content.
func BanScriptContentAssignments(r tsqr.Rule) {
	r.SetName("ban-script-content-assignments")
	r.SetDescription("Do not assign values to script element text content")

	obj1 := &tsqr.Capture{}
	val1 := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.innerText = %e", obj1, val1), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not assign values to HTMLScriptElement#innerText, as this can lead to XSS.")
	})

	obj2 := &tsqr.Capture{}
	val2 := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.text = %e", obj2, val2), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not assign values to HTMLScriptElement#text, as this can lead to XSS.")
	})

	obj3 := &tsqr.Capture{}
	val3 := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.textContent = %e", obj3, val3), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not assign values to HTMLScriptElement#textContent, as this can lead to XSS.")
	})
}
