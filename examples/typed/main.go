package main

import (
	"fmt"
	"os"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
	"github.com/paullepoulpe/tsqr"
)

func main() {
	engine := new(tsqr.Engine)
	client := tsqr.Module("client-lib").Export("Client")
	calls := tsqr.Pattern("$c.send(1)").Where("c", tsqr.AssignableTo(client))
	engine.Rule("client-send").On(calls, func(m *tsqr.Match) {
		m.Report("Review this client call.").Confidence = "typed"
	})

	program, err := host.Open(os.Args[1], nil, 1)
	if err != nil {
		panic(err)
	}
	files := host.SourceFiles(program)
	host.Each(program, files, func(_ int, f *ast.SourceFile, checker *host.Checker) {
		result := engine.Scan(f, checker)
		if len(result.Findings) > 0 || result.Skipped > 0 {
			fmt.Printf("%d matches, %d skipped\n", len(result.Findings), result.Skipped)
		}
	})
}
