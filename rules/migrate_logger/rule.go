// Package migrate_logger provides a rule that replaces old-logger with new-logger.
package migrate_logger

import (
	"github.com/paullepoulpe/tsqr"
)

// Rule replaces calls to old-logger's log() with new-logger's info().
func Rule(r tsqr.Rule) {
	r.SetName("migrate-logger")
	r.SetDescription("Replace old-logger with new-logger")

	oldLoggerMod := &tsqr.Module{Path: "old-logger"}
	newLoggerMod := &tsqr.Module{Path: "new-logger"}

	oldLog := oldLoggerMod.Export("log")
	newLog := newLoggerMod.Export("info")
	msg := &tsqr.Capture{}

	r.On(tsqr.Pattern("%e(%e)", oldLog, msg), func(ctx *tsqr.RuleContext) {
		ctx.Report(ctx.Node(), "Use new-logger instead")
		ctx.Replace(ctx.Node(), tsqr.Template("%e(%e)", newLog, msg))
	})
}
