package main

import (
	"fmt"
	"github.com/paullepoulpe/tsqr"
)

func main() {
	engine := new(tsqr.Engine)
	clean := tsqr.Pattern("sanitize($input)").
		Import(tsqr.Module("safe").Export("sanitize"))
	known := tsqr.AnyOf(tsqr.StringLiteral(), clean)
	show := tsqr.Template("show($value)")

	engine.Rule("render").On(tsqr.Pattern("render($value)"), func(m *tsqr.Match) {
		value := m.Node("value")
		if known.Test(m, value) {
			m.Replace(show)
			return
		}
		m.ReportAt(value, "Review this value before migrating.")
	})

	const file = "/page.ts"
	const src = `import { sanitize as clean } from "safe";
render("Hello");
render(clean(input));
render(input);`

	result := engine.Scan(tsqr.Parse(file, src), nil)
	for _, f := range result.Findings {
		if f.Help != "" {
			fmt.Println(f.Help, src[f.Start:f.End])
		}
	}
	updated, err := tsqr.Apply(file, src, tsqr.Fixes(result.Findings, false))
	if err != nil {
		panic(err)
	}
	fmt.Println(updated)
}
