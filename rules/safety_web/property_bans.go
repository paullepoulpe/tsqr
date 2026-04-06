package safety_web

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// BanDocumentWriteCalls bans calls to document.write().
func BanDocumentWriteCalls(r tsqr.Rule) {
	r.SetName("ban-document-write-calls")
	r.SetDescription("Do not use Document#write")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.write(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Document#write, as this can lead to XSS.")
	})
}

// BanDocumentWritelnCalls bans calls to document.writeln().
func BanDocumentWritelnCalls(r tsqr.Rule) {
	r.SetName("ban-document-writeln-calls")
	r.SetDescription("Do not use Document#writeln")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.writeln(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Document#writeln, as this can lead to XSS.")
	})
}

// BanDOMParserParseFromString bans DOMParser.parseFromString().
func BanDOMParserParseFromString(r tsqr.Rule) {
	r.SetName("ban-domparser-parsefromstring")
	r.SetDescription("Do not use DOMParser#parseFromString with untrusted input")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.parseFromString(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Using DOMParser#parseFromString to parse untrusted input into DOM elements can lead to XSS.")
	})
}

// BanElementInsertAdjacentHTML bans Element.insertAdjacentHTML().
func BanElementInsertAdjacentHTML(r tsqr.Rule) {
	r.SetName("ban-element-insertadjacenthtml")
	r.SetDescription("Do not use Element#insertAdjacentHTML")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.insertAdjacentHTML(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Element#insertAdjacentHTML, as this can lead to XSS.")
	})
}

// BanRangeCreateContextualFragment bans Range.createContextualFragment().
func BanRangeCreateContextualFragment(r tsqr.Rule) {
	r.SetName("ban-range-createcontextualfragment")
	r.SetDescription("Do not use Range#createContextualFragment")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.createContextualFragment(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Range#createContextualFragment, as this can lead to XSS.")
	})
}

// BanScriptAppendChildCalls bans HTMLScriptElement.appendChild().
func BanScriptAppendChildCalls(r tsqr.Rule) {
	r.SetName("ban-script-appendchild-calls")
	r.SetDescription("Do not use HTMLScriptElement#appendChild")

	obj := &tsqr.Capture{}
	arg := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.appendChild(%e)", obj, arg), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use HTMLScriptElement#appendChild because it is similar to eval and can cause code-injection security vulnerabilities.")
	})
}

// BanServiceWorkerContainerRegister bans ServiceWorkerContainer.register().
func BanServiceWorkerContainerRegister(r tsqr.Rule) {
	r.SetName("ban-serviceworkercontainer-register")
	r.SetDescription("Do not use ServiceWorkerContainer#register")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.register(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use ServiceWorkerContainer#register, as this can lead to XSS.")
	})
}

// BanTrustedTypesCreatePolicy bans TrustedTypePolicyFactory.createPolicy().
func BanTrustedTypesCreatePolicy(r tsqr.Rule) {
	r.SetName("ban-trustedtypes-createpolicy")
	r.SetDescription("Creating Trusted Types policies requires security review")

	obj := &tsqr.Capture{}
	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.createPolicy(%e)", obj, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Creating a Trusted Types policy requires a security review.")
	})
}

// BanElementSetAttribute bans Element.setAttribute() with security-sensitive attributes.
func BanElementSetAttribute(r tsqr.Rule) {
	r.SetName("ban-element-setattribute")
	r.SetDescription("Do not use Element#setAttribute with security-sensitive attributes")

	obj1 := &tsqr.Capture{}
	args1 := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.setAttribute(%e)", obj1, args1), func(ctx *tsqr.RuleContext) {
		nodes := args1.Nodes()
		if len(nodes) > 0 && nodes[0].Kind == ast.KindStringLiteral && isSensitiveAttribute(nodes[0].Text()) {
			ctx.Report(ctx.Node(), "Do not use Element#setAttribute with security-sensitive attributes, as this can lead to XSS.")
		}
	})

	obj2 := &tsqr.Capture{}
	args2 := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.setAttributeNS(%e)", obj2, args2), func(ctx *tsqr.RuleContext) {
		nodes := args2.Nodes()
		if len(nodes) > 1 && nodes[1].Kind == ast.KindStringLiteral && isSensitiveAttribute(nodes[1].Text()) {
			ctx.Report(ctx.Node(), "Do not use Element#setAttributeNS with security-sensitive attributes, as this can lead to XSS.")
		}
	})
}

func isSensitiveAttribute(name string) bool {
	if len(name) > 2 && name[:2] == "on" {
		return true
	}
	switch name {
	case "src", "srcdoc", "data", "codebase", "href", "action", "formaction":
		return true
	}
	return false
}
