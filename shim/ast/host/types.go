package host

import (
	"path"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// Checker is a tsgo checker that also knows its program, so that types can be
// named by the module that exports them. One goroutine may use it at a time.
type Checker struct {
	*checker.Checker
	program *Program
	modules func() map[string][]*ast.SourceFile
	types   map[TypeRef][]*checker.Type
}

// moduleIndex maps each specifier to every file it resolves to in the program.
func moduleIndex(p *Program) func() map[string][]*ast.SourceFile {
	return sync.OnceValue(func() map[string][]*ast.SourceFile {
		type key struct {
			name string
			file tspath.RootedFilePath
		}
		seen := map[key]bool{}
		out := map[string][]*ast.SourceFile{}
		for _, resolutions := range p.GetResolvedModules() {
			for k, m := range resolutions {
				if m == nil || !m.IsResolved() || seen[key{k.Name, m.ResolvedFileName}] {
					continue
				}
				seen[key{k.Name, m.ResolvedFileName}] = true
				if f := p.GetSourceFile(m.ResolvedFileName); f != nil {
					out[k.Name] = append(out[k.Name], f)
				}
			}
		}
		return out
	})
}

// TypeRef identifies a global type when Module is empty.
type TypeRef struct{ Module, Name string }

func (c *Checker) named(ref TypeRef) []*checker.Type {
	if found, ok := c.types[ref]; ok {
		return found
	}
	var out []*checker.Type
	add := func(s *ast.Symbol) {
		if s = c.SkipAlias(s); s != nil && s.Flags()&ast.SymbolFlagsType != 0 {
			out = append(out, c.GetDeclaredTypeOfSymbol(s))
		}
	}
	if ref.Module == "" {
		if s := c.ResolveName(ref.Name, nil, ast.SymbolFlagsType, false); s != nil {
			add(s)
		}
	} else {
		name := ref.Name
		for _, module := range c.module(ref.Module) {
			s := c.TryGetMemberInModuleExports(name, module)
			if s == nil && name == "default" {
				s = c.TryGetMemberInModuleExports("export=", module)
			}
			if s != nil {
				add(s)
			}
		}
	}
	c.types[ref] = out
	return out
}

func (c *Checker) module(name string) (out []*ast.Symbol) {
	var files []*ast.SourceFile
	if strings.HasPrefix(name, "/") {
		files = c.fileAt(name)
	} else {
		if s := c.TryFindAmbientModule(name); s != nil {
			out = append(out, s)
		}
		files = c.modules()[name]
	}
	for _, f := range files {
		if s := f.AsNode().Symbol(); s != nil {
			out = append(out, c.GetMergedSymbol(s))
		}
	}
	return out
}

func (c *Checker) fileAt(name string) []*ast.SourceFile {
	stem := strings.TrimSuffix(name, path.Ext(name))
	for _, candidate := range []string{name, name + ".ts", name + ".tsx", name + ".d.ts", stem + ".ts", stem + ".tsx", stem + ".d.ts", name + "/index.ts", name + "/index.d.ts"} {
		if f := c.program.GetSourceFile(tspath.RootedFilePath(candidate)); f != nil {
			return []*ast.SourceFile{f}
		}
	}
	return nil
}

// fits reports whether t is assignable to target. A generic target such as
// Promise has no arguments to compare, so any instance or subclass fits.
func (c *Checker) fits(t, target *checker.Type) bool {
	if assignable(c.Checker, t, target) {
		return true
	}
	return target.ObjectFlags()&checker.ObjectFlagsClassOrInterface != 0 &&
		len(target.AsInterfaceType().TypeParameters()) > 0 && c.derives(c.GetApparentType(t), target.Symbol(), 0)
}

func (c *Checker) derives(t *checker.Type, from *ast.Symbol, depth int) bool {
	if t.Flags()&checker.TypeFlagsIntersection != 0 {
		for _, part := range t.Types() {
			if c.derives(part, from, depth) {
				return true
			}
		}
		return false
	}
	if t.Flags()&checker.TypeFlagsObject == 0 || depth > 50 {
		return false
	}
	if t.Symbol() == from {
		return true
	}
	if t.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		t = t.Target()
	}
	if t.ObjectFlags()&checker.ObjectFlagsClassOrInterface == 0 {
		return false
	}
	for _, base := range c.GetBaseTypes(t) {
		if c.derives(base, from, depth+1) {
			return true
		}
	}
	return false
}
