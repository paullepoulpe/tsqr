package tsqr

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

type rewriteCase struct {
	Name, File, Pattern, Rewrite, Input, Output string
	From, Import, Retire                        []string
	Withheld                                    int
	Error                                       bool
}

func load(t *testing.T, file string) (cases []rewriteCase) {
	data, err := os.ReadFile("testdata/rewrite/" + file)
	if err == nil {
		err = json.Unmarshal(data, &cases)
	}
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

func fixtureRefs(values []string) []Export {
	var out []Export
	for _, v := range values {
		path, alias, hasAlias := strings.Cut(v, " as ")
		module, name, ok := strings.Cut(path, "#")
		x := Global(path)
		if ok {
			x = Module(module).Export(name)
		}
		if hasAlias {
			x = x.As(alias)
		}
		out = append(out, x)
	}
	return out
}

func engineFor(c rewriteCase) (e *Engine, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	p := Pattern(c.Pattern).Import(fixtureRefs(c.From)...)
	if c.Rewrite == "" {
		return nil, nil
	}
	e = new(Engine)
	e.Rule("rewrite").Rewrite(p, Template(c.Rewrite).Import(fixtureRefs(c.Import)...).Retire(c.Retire...))
	return e, nil
}

func TestRewrite(t *testing.T) {
	for _, c := range append(load(t, "cases.json"), load(t, "imports.json")...) {
		t.Run(c.Name, func(t *testing.T) {
			e, err := engineFor(c)
			if err != nil {
				t.Fatal(err)
			}
			if c.File == "" {
				c.File = "input.ts"
			}
			findings := e.Scan(Parse("/"+c.File, c.Input), nil).Findings
			withheld := 0
			for _, f := range findings {
				if f.Withheld != "" {
					withheld++
				}
			}
			got, err := Apply("/"+c.File, c.Input, Fixes(findings, false))
			if (err != nil) != c.Error || got != c.Output || withheld != c.Withheld {
				t.Errorf("got  %q\nwant %q\nerror %v, withheld %d", got, c.Output, err, withheld)
			}
			if err == nil && len(Parse("/"+c.File, got).Diagnostics()) > 0 {
				t.Error("output does not parse")
			}
		})
	}
}

func TestInvalid(t *testing.T) {
	for _, c := range load(t, "invalid.json") {
		if _, err := engineFor(c); err == nil {
			t.Errorf("accepted %q -> %q", c.Pattern, c.Rewrite)
		}
	}
}

func TestBindAndCallback(t *testing.T) {
	src := "user.getName();\nuser.other();\n"
	e := new(Engine)
	template := Template("$o.$prop")
	e.Rule("getter").On(Pattern("$o.$m()"), func(m *Match) {
		if name := m.Text(m.Node("m")); name == "getName" {
			m.Replace(template.Bind("prop", "name"))
		}
	})
	got, err := Apply("/a.ts", src, Fixes(e.Scan(Parse("/a.ts", src), nil).Findings, false))
	if want := "user.name;\nuser.other();\n"; err != nil || got != want {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestPatch(t *testing.T) {
	src := "use(old, other);"
	e := new(Engine)
	var patch Patch
	e.Rule("check").On(Pattern("use($x, $y)"), func(m *Match) {
		x, y := m.Node("x"), m.Node("y")
		patch = Patch{m.ReplaceNode(x, "fresh"), m.InsertBefore(y, "wrap("), m.InsertAfter(y, ")")}
		if m.ReportAt(x, "").Span != m.Span(x) {
			t.Fatal("wrong anchor")
		}
	})
	e.Scan(Parse("/a.ts", src), nil)
	if got, err := Apply("/a.ts", src, patch); err != nil || got != "use(fresh, wrap(other));" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestRuleScope(t *testing.T) {
	e := new(Engine)
	first := e.Rule("z-first")
	first.On(Pattern("$fn($arg)"), func(m *Match) {
		if Pattern("use(other)").Match(m) || m.Text(m.Node("arg")) != "value" {
			t.Fatal("lost outer capture")
		}
		m.Report("review")
	})
	e.Rule("a-second").Rewrite(Pattern("use($x)"), Template("next($x)"))
	first.On(Pattern("use($x)"), func(m *Match) { m.Replace(Template("next($x)")) })
	got := e.Scan(Parse("/test.ts", "use(value);"), nil).Findings
	if len(got) != 3 || got[0].Rule != "z-first" || got[1].Rule != "a-second" || got[2].Rule != "z-first" {
		t.Fatalf("%+v", got)
	}
}
