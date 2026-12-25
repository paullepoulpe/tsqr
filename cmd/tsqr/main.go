// Command tsqr finds and optionally rewrites a structural pattern:
//
//	tsqr -pattern '$x.old($$$args)' -rewrite '$x.new($$$args)' -where x=client-lib#Client -project tsconfig.json
//	tsqr -pattern 'log($x)' -from old-lib#log -rewrite 'log($x)' -import new-lib#log -retire old-lib -fix src
package main

import (
	"flag"
	"fmt"
	"strings"

	q "github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/console"
)

func references(values []string, allowGlobals bool) []q.Export {
	var out []q.Export
	for _, v := range values {
		path, alias, hasAlias := strings.Cut(v, " as ")
		i := strings.LastIndexByte(path, '#')
		if i < 0 && allowGlobals {
			out = append(out, q.Global(v))
			continue
		}
		if i <= 0 || i == len(path)-1 {
			panic(fmt.Sprintf("expected module#name, got %q", v))
		}
		x := q.Module(path[:i]).Export(path[i+1:])
		if hasAlias {
			x = x.As(alias)
		}
		out = append(out, x)
	}
	return out
}

func main() {
	pattern := flag.String("pattern", "", "expression with $name and $$$name captures")
	rewrite := flag.String("rewrite", "", "replacement for every match")
	var where, from, imports, retire []string
	list := func(name, usage string, to *[]string) {
		flag.Func(name, usage, func(s string) error {
			*to = append(*to, s)
			return nil
		})
	}
	list("from", "module#name, an export the pattern uses by that name (repeatable)", &from)
	list("import", "module#name, an export the replacement uses by that name (repeatable)", &imports)
	list("retire", "module, whose import is removed entirely once unused (repeatable)", &retire)
	list("where", "name=Type|module#Type, a capture's required type (repeatable, needs type information)", &where)
	console.Run(func(typed bool) (e *q.Engine, err error) {
		if len(where) > 0 && !typed {
			return nil, fmt.Errorf("-where requires -typed or -project")
		}
		defer func() { // rules panic on names that do not exist
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		p := q.Pattern(*pattern).Import(references(from, false)...)
		for _, w := range where {
			name, types, ok := strings.Cut(w, "=")
			if !ok {
				return nil, fmt.Errorf("invalid -where %q", w)
			}
			p = p.Where(name, q.AssignableTo(references(strings.Split(types, "|"), true)...))
		}
		e = new(q.Engine)
		if *rewrite == "" {
			e.Rule("match").On(p, func(m *q.Match) { m.Report("") })
			return e, nil
		}
		t := q.Template(*rewrite).Import(references(imports, false)...).Retire(retire...)
		e.Rule("rewrite").Rewrite(p, t)
		return e, nil
	})
}
