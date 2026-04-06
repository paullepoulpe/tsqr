package safety_web

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
)

// BanEvalCalls bans calls to eval().
func BanEvalCalls(r tsqr.Rule) {
	r.SetName("ban-eval-calls")
	r.SetDescription("Do not use eval, as this can lead to XSS")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("eval(%e)", args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use eval, as this can lead to XSS.")
	})
}

// BanFunctionCalls bans constructing functions from strings via Function().
func BanFunctionCalls(r tsqr.Rule) {
	r.SetName("ban-function-calls")
	r.SetDescription("Do not construct functions from strings")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("Function(%e)", args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing functions from strings can lead to XSS.")
	})

	args2 := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("new Function(%e)", args2), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing functions from strings can lead to XSS.")
	})
}

// BanWorkerCalls bans constructing Worker from untrusted URLs.
func BanWorkerCalls(r tsqr.Rule) {
	r.SetName("ban-worker-calls")
	r.SetDescription("Do not construct Workers from untrusted URLs")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("new Worker(%e)", args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing Web Workers can cause code to be loaded from an untrusted URL.")
	})
}

// BanSharedWorkerCalls bans constructing SharedWorker from untrusted URLs.
func BanSharedWorkerCalls(r tsqr.Rule) {
	r.SetName("ban-shared-worker-calls")
	r.SetDescription("Do not construct SharedWorkers from untrusted URLs")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("new SharedWorker(%e)", args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing shared Web Workers can cause code to be loaded from an untrusted URL.")
	})
}

// BanWorkerImportScripts bans calls to importScripts() in worker scopes.
func BanWorkerImportScripts(r tsqr.Rule) {
	r.SetName("ban-worker-importscripts")
	r.SetDescription("Do not call importScripts in web workers")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("importScripts(%e)", args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not call importScripts in web workers, as this can lead to XSS.")
	})
}

// BanDocumentExecCommand bans document.execCommand('insertHTML').
// Only flags when the argument is the string literal 'insertHTML'.
func BanDocumentExecCommand(r tsqr.Rule) {
	r.SetName("ban-document-execcommand")
	r.SetDescription("Do not use document.execCommand('insertHTML')")

	arg := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.execCommand(%e)", &tsqr.Capture{}, arg), func(ctx *tsqr.RuleContext) {
		if arg.Node().Kind == ast.KindStringLiteral && arg.Node().Text() == "insertHTML" {
			ctx.Report(ctx.Node(), "Do not use document.execCommand('insertHTML'), as this can lead to XSS.")
		}
	})
}

// BanWindowStringFunctionDef bans setTimeout/setInterval with string arguments.
func BanWindowStringFunctionDef(r tsqr.Rule) {
	r.SetName("ban-window-stringfunctiondef")
	r.SetDescription("Do not use setTimeout/setInterval with string arguments")

	for _, fn := range []string{"setTimeout", "setInterval"} {
		fnName := fn
		args := &tsqr.CaptureVariadic{}
		r.On(tsqr.Pattern(fnName+"(%e)", args), func(ctx *tsqr.RuleContext) {
			// Check if the first argument is a string literal
			nodes := args.Nodes()
			if len(nodes) > 0 && nodes[0].Kind == ast.KindStringLiteral {
				ctx.Report(ctx.Node(), "Do not use "+fnName+" with a string argument, as this can cause code-injection security vulnerabilities.")
			}
		})
	}
}
