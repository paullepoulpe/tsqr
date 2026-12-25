package tsqr

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
)

func TestWhereTypes(t *testing.T) {
	var cases []struct {
		Pattern string
		Types   []string
		Lines   []int
		Skipped int
	}
	data, err := os.ReadFile("testdata/types/cases.json")
	if err == nil {
		err = json.Unmarshal(data, &cases)
	}
	if err != nil {
		t.Fatal(err)
	}
	program, err := host.Open("testdata/types/tsconfig.json", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	files := slices.DeleteFunc(host.SourceFiles(program), func(f string) bool { return !strings.HasSuffix(f, "/input.ts") })
	for _, c := range cases {
		e := new(Engine)
		e.Rule("found").On(Pattern(c.Pattern).Where("x", AssignableTo(fixtureRefs(c.Types)...)), func(m *Match) { m.Report("").Confidence = "typed" })
		host.Each(program, files, func(_ int, f *ast.SourceFile, checker *host.Checker) {
			r := e.Scan(f, checker)
			lines := []int{}
			for _, found := range r.Findings {
				lines = append(lines, strings.Count(f.Text()[:found.Start], "\n")+1)
			}
			if !slices.Equal(lines, c.Lines) || r.Skipped != c.Skipped {
				t.Errorf("%v: lines %v, skipped %d", c.Types, lines, r.Skipped)
			}
		})
	}
}
