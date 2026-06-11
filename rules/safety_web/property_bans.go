package safety_web

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/internal/sw"
)

// These rules ban dangerous methods. Precision depends on the receiver's type,
// so they declare RequireTypes(WhenAvailable), gate the receiver on CouldBe,
// and report high confidence on typed files / low confidence otherwise.

// BanDocumentWriteCalls bans Document#write.
func BanDocumentWriteCalls(r tsqr.Rule) {
	r.SetName("ban-document-write-calls")
	r.SetDescription("Do not use Document#write")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Document"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "write", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not use Document#write, as this can lead to XSS.")
	})
}

// BanDocumentWritelnCalls bans Document#writeln.
func BanDocumentWritelnCalls(r tsqr.Rule) {
	r.SetName("ban-document-writeln-calls")
	r.SetDescription("Do not use Document#writeln")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Document"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "writeln", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not use Document#writeln, as this can lead to XSS.")
	})
}

// BanDOMParserParseFromString bans DOMParser#parseFromString.
func BanDOMParserParseFromString(r tsqr.Rule) {
	r.SetName("ban-domparser-parsefromstring")
	r.SetDescription("Do not use DOMParser#parseFromString with untrusted input")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "DOMParser"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "parseFromString", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Using DOMParser#parseFromString to parse untrusted input into DOM elements can lead to XSS.")
	})
}

// BanElementInsertAdjacentHTML bans Element#insertAdjacentHTML.
func BanElementInsertAdjacentHTML(r tsqr.Rule) {
	r.SetName("ban-element-insertadjacenthtml")
	r.SetDescription("Do not use Element#insertAdjacentHTML")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "insertAdjacentHTML", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not use Element#insertAdjacentHTML, as this can lead to XSS.")
	})
}

// BanRangeCreateContextualFragment bans Range#createContextualFragment.
func BanRangeCreateContextualFragment(r tsqr.Rule) {
	r.SetName("ban-range-createcontextualfragment")
	r.SetDescription("Do not use Range#createContextualFragment")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Range"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "createContextualFragment", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not use Range#createContextualFragment, as this can lead to XSS.")
	})
}

// BanScriptAppendChildCalls bans HTMLScriptElement#appendChild.
func BanScriptAppendChildCalls(r tsqr.Rule) {
	r.SetName("ban-script-appendchild-calls")
	r.SetDescription("Do not use HTMLScriptElement#appendChild")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "HTMLScriptElement"}}
	arg := &tsqr.Capture{}
	sw.OnPropertyCall(r, "appendChild", obj, arg, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not use HTMLScriptElement#appendChild because it is similar to eval and can cause code-injection security vulnerabilities.")
	})
}

// BanServiceWorkerContainerRegister bans ServiceWorkerContainer#register.
func BanServiceWorkerContainerRegister(r tsqr.Rule) {
	r.SetName("ban-serviceworkercontainer-register")
	r.SetDescription("Do not use ServiceWorkerContainer#register")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "ServiceWorkerContainer"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "register", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Do not use ServiceWorkerContainer#register, as this can lead to XSS.")
	})
}

// BanTrustedTypesCreatePolicy bans TrustedTypePolicyFactory#createPolicy.
func BanTrustedTypesCreatePolicy(r tsqr.Rule) {
	r.SetName("ban-trustedtypes-createpolicy")
	r.SetDescription("Creating Trusted Types policies requires security review")
	r.RequireTypes(tsqr.WhenAvailable)

	obj := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "TrustedTypePolicyFactory"}}
	args := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "createPolicy", obj, args, func(ctx *tsqr.RuleContext) {
		sw.ReportTyped(ctx, ctx.Node(), "Creating a Trusted Types policy requires a security review.")
	})
}

// BanElementSetAttribute bans Element#setAttribute / setAttributeNS with
// security-sensitive attributes (event handlers, URL-bearing attributes).
func BanElementSetAttribute(r tsqr.Rule) {
	r.SetName("ban-element-setattribute")
	r.SetDescription("Do not use Element#setAttribute with security-sensitive attributes")
	r.RequireTypes(tsqr.WhenAvailable)

	report := func(ctx *tsqr.RuleContext, attr *ast.Node) {
		if attr.Kind == ast.KindStringLiteral || attr.Kind == ast.KindNoSubstitutionTemplateLiteral {
			if isSensitiveAttribute(attr.Text()) {
				sw.ReportTyped(ctx, ctx.Node(), "Do not use Element#setAttribute with security-sensitive attributes, as this can lead to XSS.")
			}
			return
		}
		// Non-literal attribute name: cannot prove it is safe.
		ctx.ReportLowConfidence(ctx.Node(), "Avoid Element#setAttribute with a non-literal attribute name; security-sensitive attributes can lead to XSS.")
	}

	obj1 := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
	args1 := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "setAttribute", obj1, args1, func(ctx *tsqr.RuleContext) {
		if n := args1.Nodes(); len(n) > 0 {
			report(ctx, n[0])
		}
	})

	obj2 := &tsqr.Capture{Constraint: &sw.CouldBe{TypeName: "Element"}}
	args2 := &tsqr.CaptureVariadic{}
	sw.OnPropertyCall(r, "setAttributeNS", obj2, args2, func(ctx *tsqr.RuleContext) {
		// setAttributeNS(namespace, qualifiedName, value): attribute is arg 1.
		if n := args2.Nodes(); len(n) > 1 {
			report(ctx, n[1])
		}
	})
}

// isSensitiveAttribute reports whether an attribute name is security relevant.
// Comparison is case-insensitive (HTML attribute names are case-insensitive).
func isSensitiveAttribute(name string) bool {
	name = strings.ToLower(name)
	if strings.HasPrefix(name, "on") {
		return true // event handler attributes
	}
	switch name {
	case "src", "srcdoc", "data", "codebase", "href", "action", "formaction", "background", "poster", "xlink:href":
		return true
	}
	return false
}
