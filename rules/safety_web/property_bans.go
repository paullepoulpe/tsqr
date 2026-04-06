package safety_web

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// BanDocumentWriteCalls bans calls to document.write().
func BanDocumentWriteCalls(r tsqr.Rule) {
	r.SetName("ban-document-write-calls")
	r.SetDescription("Do not use Document#write")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.write(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Document#write, as this can lead to XSS.")
	})
}

// BanDocumentWritelnCalls bans calls to document.writeln().
func BanDocumentWritelnCalls(r tsqr.Rule) {
	r.SetName("ban-document-writeln-calls")
	r.SetDescription("Do not use Document#writeln")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.writeln(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Document#writeln, as this can lead to XSS.")
	})
}

// BanDOMParserParseFromString bans DOMParser.parseFromString().
func BanDOMParserParseFromString(r tsqr.Rule) {
	r.SetName("ban-domparser-parsefromstring")
	r.SetDescription("Do not use DOMParser#parseFromString with untrusted input")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.parseFromString(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Using DOMParser#parseFromString to parse untrusted input into DOM elements can lead to XSS.")
	})
}

// BanElementInsertAdjacentHTML bans Element.insertAdjacentHTML().
func BanElementInsertAdjacentHTML(r tsqr.Rule) {
	r.SetName("ban-element-insertadjacenthtml")
	r.SetDescription("Do not use Element#insertAdjacentHTML")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.insertAdjacentHTML(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Element#insertAdjacentHTML, as this can lead to XSS.")
	})
}

// BanRangeCreateContextualFragment bans Range.createContextualFragment().
func BanRangeCreateContextualFragment(r tsqr.Rule) {
	r.SetName("ban-range-createcontextualfragment")
	r.SetDescription("Do not use Range#createContextualFragment")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.createContextualFragment(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use Range#createContextualFragment, as this can lead to XSS.")
	})
}

// BanScriptAppendChildCalls bans HTMLScriptElement.appendChild().
func BanScriptAppendChildCalls(r tsqr.Rule) {
	r.SetName("ban-script-appendchild-calls")
	r.SetDescription("Do not use HTMLScriptElement#appendChild")

	arg := &tsqr.Capture{}
	// This is best-effort: matches any .appendChild() call, not just on script elements.
	// Type checking would narrow this to HTMLScriptElement only.
	r.On(tsqr.Pattern("%e.appendChild(%e)", &tsqr.Capture{}, arg), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use HTMLScriptElement#appendChild because it is similar to eval and can cause code-injection security vulnerabilities.")
	})
}

// BanServiceWorkerContainerRegister bans ServiceWorkerContainer.register().
func BanServiceWorkerContainerRegister(r tsqr.Rule) {
	r.SetName("ban-serviceworkercontainer-register")
	r.SetDescription("Do not use ServiceWorkerContainer#register")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.register(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use ServiceWorkerContainer#register, as this can lead to XSS.")
	})
}

// BanTrustedTypesCreatePolicy bans TrustedTypePolicyFactory.createPolicy().
func BanTrustedTypesCreatePolicy(r tsqr.Rule) {
	r.SetName("ban-trustedtypes-createpolicy")
	r.SetDescription("Creating Trusted Types policies requires security review")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.createPolicy(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Creating a Trusted Types policy requires a security review.")
	})
}

// BanElementSetAttribute bans Element.setAttribute() with security-sensitive attributes.
func BanElementSetAttribute(r tsqr.Rule) {
	r.SetName("ban-element-setattribute")
	r.SetDescription("Do not use Element#setAttribute with security-sensitive attributes")

	for _, method := range []string{"setAttribute", "setAttributeNS", "setAttributeNode", "setAttributeNodeNS"} {
		methodName := method
		args := &tsqr.CaptureVariadic{}
		r.On(tsqr.Pattern("%e."+methodName+"(%e)", &tsqr.Capture{}, args), func(ctx *tsqr.RuleContext) {
			nodes := args.Nodes()
			if len(nodes) > 0 && nodes[0].Kind == ast.KindStringLiteral {
				attrName := nodes[0].Text()
				if isSensitiveAttribute(attrName) {
					ctx.Report(ctx.Node(), "Do not use Element#"+methodName+" with security-sensitive attributes, as this can lead to XSS.")
				}
			}
		})
	}
}

func isSensitiveAttribute(name string) bool {
	if len(name) > 2 && name[:2] == "on" {
		return true // event handlers: onclick, onload, etc.
	}
	switch name {
	case "src", "srcdoc", "data", "codebase", "href", "action", "formaction":
		return true
	}
	return false
}
