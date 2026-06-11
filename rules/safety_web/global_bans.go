package safety_web

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/internal/sw"
)

// These rules ban global APIs by name. They are syntactic (no receiver type
// needed), so they report high confidence and use GlobalRef to also catch
// window./globalThis./self.-qualified forms while excluding unrelated
// same-named methods (obj.eval(...)).

// BanEvalCalls bans calls to eval().
func BanEvalCalls(r tsqr.Rule) {
	r.SetName("ban-eval-calls")
	r.SetDescription("Do not use eval, as this can lead to XSS")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e(%e)", &sw.GlobalRef{Name: "eval"}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not use eval, as this can lead to XSS.")
	})
}

// BanFunctionCalls bans constructing functions from strings via Function().
func BanFunctionCalls(r tsqr.Rule) {
	r.SetName("ban-function-calls")
	r.SetDescription("Do not construct functions from strings")

	args1 := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e(%e)", &sw.GlobalRef{Name: "Function"}, args1), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing functions from strings can lead to XSS.")
	})

	args2 := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("new %e(%e)", &sw.GlobalRef{Name: "Function"}, args2), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing functions from strings can lead to XSS.")
	})
}

// BanWorkerCalls bans constructing Worker from untrusted URLs.
func BanWorkerCalls(r tsqr.Rule) {
	r.SetName("ban-worker-calls")
	r.SetDescription("Do not construct Workers from untrusted URLs")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("new %e(%e)", &sw.GlobalRef{Name: "Worker"}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing Web Workers can cause code to be loaded from an untrusted URL.")
	})
}

// BanSharedWorkerCalls bans constructing SharedWorker from untrusted URLs.
func BanSharedWorkerCalls(r tsqr.Rule) {
	r.SetName("ban-shared-worker-calls")
	r.SetDescription("Do not construct SharedWorkers from untrusted URLs")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("new %e(%e)", &sw.GlobalRef{Name: "SharedWorker"}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Constructing shared Web Workers can cause code to be loaded from an untrusted URL.")
	})
}

// BanWorkerImportScripts bans calls to importScripts() in worker scopes.
func BanWorkerImportScripts(r tsqr.Rule) {
	r.SetName("ban-worker-importscripts")
	r.SetDescription("Do not call importScripts in web workers")

	args := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e(%e)", &sw.GlobalRef{Name: "importScripts"}, args), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Do not call importScripts in web workers, as this can lead to XSS.")
	})
}

// BanDocumentExecCommand bans document.execCommand('insertHTML') and dynamic
// execCommand calls whose command cannot be proven safe.
func BanDocumentExecCommand(r tsqr.Rule) {
	r.SetName("ban-document-execcommand")
	r.SetDescription("Do not use document.execCommand('insertHTML')")

	report := func(ctx *tsqr.RuleContext, cmd *ast.Node) {
		if cmd.Kind == ast.KindStringLiteral || cmd.Kind == ast.KindNoSubstitutionTemplateLiteral {
			// Command names are case-insensitive in browsers.
			if strings.EqualFold(cmd.Text(), "insertHTML") {
				ctx.Report(ctx.Node(), "Do not use document.execCommand('insertHTML'), as this can lead to XSS.")
			}
			return
		}
		// Non-literal command: cannot prove it isn't 'insertHTML'.
		ctx.ReportLowConfidence(ctx.Node(), "Avoid document.execCommand with a non-literal command; 'insertHTML' can lead to XSS.")
	}

	obj := &tsqr.Capture{}
	arg := &tsqr.Capture{}
	rest := &tsqr.CaptureVariadic{}
	r.On(tsqr.Pattern("%e.execCommand(%e, %e)", obj, arg, rest), func(ctx *tsqr.RuleContext) {
		report(ctx, arg.Node())
	})

	obj2 := &tsqr.Capture{}
	arg2 := &tsqr.Capture{}
	r.On(tsqr.Pattern("%e.execCommand(%e)", obj2, arg2), func(ctx *tsqr.RuleContext) {
		report(ctx, arg2.Node())
	})
}

// BanWindowStringFunctionDef bans setTimeout/setInterval with a string first
// argument (an eval-equivalent code-injection vector).
func BanWindowStringFunctionDef(r tsqr.Rule) {
	r.SetName("ban-window-stringfunctiondef")
	r.SetDescription("Do not use setTimeout/setInterval with string arguments")

	check := func(name string) {
		args := &tsqr.CaptureVariadic{}
		r.On(tsqr.Pattern("%e(%e)", &sw.GlobalRef{Name: name}, args), func(ctx *tsqr.RuleContext) {
			nodes := args.Nodes()
			if len(nodes) > 0 && isStringLike(nodes[0]) {
				ctx.Report(ctx.Node(), "Do not use "+name+" with a string argument, as this can cause code-injection security vulnerabilities.")
			}
		})
	}
	check("setTimeout")
	check("setInterval")
}

func isStringLike(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateExpression:
		return true
	}
	return false
}
