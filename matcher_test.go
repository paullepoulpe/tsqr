package tsqr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
)

func TestNestedMatchers(t *testing.T) {
	file, err := filepath.Abs("testdata/matchers/input.ts")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/matchers/fixed.ts")
	if err != nil {
		t.Fatal(err)
	}
	inner := Pattern("sanitize($value)").Import(Module("safe").Export("sanitize")).Where("value", StringLiteral())
	p := Pattern("render($value)").Where("value", AllOf(
		Not(Pattern("blocked($_)")), AnyOf(StringLiteral(), inner),
	))
	e := new(Engine)
	e.Rule("render").Rewrite(p, Template("show($value)"))
	check := func(r Result) {
		got, err := Apply(file, string(src), Fixes(r.Findings, false))
		if err != nil || got != string(want) {
			t.Errorf("%v\n%s", err, got)
		}
	}
	check(e.Scan(Parse(file, string(src)), nil))
	program, err := host.Open("", []string{file}, 1)
	if err != nil {
		t.Fatal(err)
	}
	host.Each(program, []string{file}, func(_ int, f *ast.SourceFile, c *host.Checker) { check(e.Scan(f, c)) })
}

func TestMatcherOrder(t *testing.T) {
	unreachable := Predicate(func(*Match, *ast.Node) bool { panic("did not short circuit") })
	unknown := AssignableTo(Global("Element"))
	for _, tc := range []struct {
		test          Matcher
		hits, skipped int
	}{
		{AnyOf(StringLiteral(), unreachable), 1, 0},
		{AllOf(Not(StringLiteral()), unreachable), 0, 0},
		{Not(unknown), 0, 1},
		{AnyOf(unknown, StringLiteral()), 1, 0},
		{AnyOf(unknown, unknown), 0, 1},
	} {
		e := new(Engine)
		e.Rule("render").On(Pattern("render($value)").Where("value", tc.test), func(m *Match) { m.Report("") })
		r := e.Scan(Parse("/input.ts", `render("hi")`), nil)
		if len(r.Findings) != tc.hits || r.Skipped != tc.skipped {
			t.Errorf("want %d findings, %d skipped, got %+v", tc.hits, tc.skipped, r)
		}
	}
}

func TestIncludingTypeArguments(t *testing.T) {
	const src = `read(x); read<T>(x); new Box<T>(x); read?.<T>(x); outer<T>(read<T>(x)); obj[("read")]<T>(x);`
	for pattern, want := range map[string][2]int{
		"read($x)": {1, 3}, "new Box($x)": {0, 1}, "read?.($x)": {0, 1}, "outer(read($x))": {0, 0}, `$o["read"]($x)`: {0, 1},
	} {
		p := Pattern(pattern)
		for i, test := range []CompiledPattern{p, p.IncludingTypeArguments()} {
			e := new(Engine)
			e.Rule("calls").On(test, func(m *Match) { m.Report("") })
			if got := len(e.Scan(Parse("/input.ts", src), nil).Findings); got != want[i] {
				t.Errorf("%s option=%d: got %d, want %d", pattern, i, got, want[i])
			}
		}
	}
}
