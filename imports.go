package tsqr

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/ast/host"
)

// Module identifies a package or a path relative to the working directory.
type Module string

// Export identifies a symbol. As sets its spelling in a pattern or template.
type Export struct{ module, name, local string }

func (m Module) Export(name string) Export { return Export{absolute(string(m)), name, name} }
func (x Export) As(local string) Export    { x.local = local; return x }

// Global names a type from the global scope.
func Global(name string) Export { return Export{name: name} }

const reserved = " arguments await break case catch class const continue debugger default delete do else enum eval export extends false finally for function if implements import in instanceof interface let new null package private protected public return static super switch this throw true try typeof var void while with yield "

func (x Export) validate() {
	if x.module == "" || strings.ContainsAny(x.module, "\"'\\\n\r") ||
		x.name != "*" && !identifier.MatchString(x.name) ||
		!identifier.MatchString(x.local) || strings.Contains(reserved, " "+x.local+" ") {
		panic(fmt.Sprintf("tsqr: invalid import %q from %q as %q", x.name, x.module, x.local))
	}
}

func isPath(module string) bool {
	return strings.HasPrefix(module, "/") || module == "." || module == ".." ||
		strings.HasPrefix(module, "./") || strings.HasPrefix(module, "../")
}

// absolute anchors a rule's file path to the working directory.
func absolute(module string) string {
	if isPath(module) && module[0] == '.' {
		if cwd, err := os.Getwd(); err == nil {
			return path.Join(filepath.ToSlash(cwd), module)
		}
	}
	return module
}

var extension = regexp.MustCompile(`(\.d)?\.[cm]?[jt]sx?$`)

// sameModule reports whether an import of specifier in file is the module a
// rule names. Files are compared without their extension.
func sameModule(file, specifier, module string) bool {
	if specifier == module {
		return true
	}
	if !isPath(module) || !isPath(specifier) {
		return false
	}
	if specifier[0] == '.' {
		specifier = path.Join(path.Dir(file), specifier)
	}
	stem := func(s string) string { return strings.TrimSuffix(extension.ReplaceAllString(s, ""), "/index") }
	return stem(specifier) == stem(module)
}

// specifier is how file refers to module.
func specifier(file, module string) string {
	if !isPath(module) {
		return module
	}
	from := strings.Split(path.Dir(file), "/")
	to := strings.Split(module, "/")
	for len(from) > 0 && len(to) > 1 && from[0] == to[0] {
		from, to = from[1:], to[1:]
	}
	if len(from) == 0 {
		return "./" + strings.Join(to, "/")
	}
	return strings.Repeat("../", len(from)) + strings.Join(to, "/")
}

// A valid identifier for the temporary parse. The composer records the
// corresponding exports in output order, including nested replacements.
const importMarker = "$$tsqr_import_"

// names parses text and lists its imports and names.
func names(file, text string) (host.Names, bool) {
	f := Parse(file, text)
	if len(f.Diagnostics()) > 0 {
		return host.Names{}, false
	}
	return host.Survey(f), true
}

// resolveImports turns placeholders into names. It reuses, adds and removes
// import declarations as the edits require.
func resolveImports(file, before, after string, occurrences []Export, retired []string) (string, error) {
	now, ok := names(file, after)
	if !ok {
		return "", errors.New("the edits would produce invalid syntax")
	}
	if len(occurrences) > 0 && strings.Count(after, importMarker) != len(occurrences) {
		return "", errors.New("import marker collides with source")
	}
	var requests []Export
	for _, x := range occurrences {
		if !slices.Contains(requests, x) {
			requests = append(requests, x)
		}
	}
	if len(requests) == 0 && len(now.Imports) == 0 {
		return after, nil
	}
	was, _ := names(file, before)
	p := importPlan{file: file, text: after, names: now, removed: map[string]bool{}, local: map[Export]string{}}
	p.findUnused(before, was)
	for _, x := range requests {
		if local := p.reuse(x); local != "" {
			p.local[x] = local
			delete(p.removed, local)
		}
	}
	added := map[*host.Import][]string{}
	var fresh []string
	for _, x := range requests {
		if p.local[x] != "" {
			continue
		}
		local := p.allocate(x.local)
		p.local[x] = local
		named := x.name
		if local != named {
			named += " as " + local
		}
		if d := p.extendable(x); d != nil {
			added[d] = append(added[d], named)
			continue
		}
		clause := "{ " + named + " }"
		if x.name == "default" {
			clause = local
		} else if x.name == "*" {
			clause = named
		}
		// One declaration for several names of a new module.
		tail := " from " + p.quote(specifier(file, x.module))
		same := slices.IndexFunc(fresh, func(s string) bool { return s[0] == '{' && strings.HasSuffix(s, " }"+tail) })
		if clause[0] == '{' && same >= 0 {
			fresh[same] = strings.TrimSuffix(fresh[same], " }"+tail) + ", " + named + " }" + tail
		} else {
			fresh = append(fresh, clause+tail)
		}
	}
	for i := range p.names.Imports {
		d := &p.names.Imports[i]
		p.rewrite(d, added[d], slices.ContainsFunc(retired, func(m string) bool { return sameModule(file, d.Module, m) }))
	}
	p.insert(fresh)
	pos := 0
	for _, x := range occurrences {
		start := pos + strings.Index(after[pos:], importMarker)
		pos = start + len(importMarker)
		p.edit(start, pos, p.local[x])
	}
	if len(p.edits) == 0 {
		return after, nil
	}
	result := p.splice()
	if len(Parse(file, result).Diagnostics()) > 0 {
		return "", errors.New("import edits would produce invalid syntax")
	}
	return result, nil
}

type importPlan struct {
	file    string
	text    string
	names   host.Names
	removed map[string]bool // local names whose last use is gone
	local   map[Export]string
	edits   []textChange
}

type textChange struct {
	Span
	text string
}

func (p *importPlan) edit(start, end int, text string) {
	p.edits = append(p.edits, textChange{Span{start, end}, text})
}

func (p *importPlan) splice() string {
	slices.SortStableFunc(p.edits, func(a, b textChange) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.End - b.End
	})
	var b strings.Builder
	pos := 0
	for _, e := range p.edits {
		b.WriteString(p.text[pos:e.Start])
		b.WriteString(e.text)
		pos = e.End
	}
	return b.String() + p.text[pos:]
}

func each(d *host.Import, visit func(*host.ImportName)) {
	if d.Default != nil {
		visit(d.Default)
	}
	if d.Namespace != nil {
		visit(d.Namespace)
	}
	for i := range d.Named {
		visit(&d.Named[i])
	}
}

var docComment = regexp.MustCompile(`(?s)/\*\*.*?\*/`)

// findUnused marks imports that the edits stopped using. It keeps any whose
// use could be implicit, and any with comments that removal would lose.
func (p *importPlan) findUnused(before string, was host.Names) {
	documented := ""
	if ext := path.Ext(p.file); strings.HasPrefix(ext, ".js") || ext == ".mjs" || ext == ".cjs" {
		documented = strings.Join(docComment.FindAllString(p.text, -1), "\n") // types in JSDoc
	}
	if p.names.JSX && strings.Contains(before, "@jsx") {
		return
	}
	for i := range p.names.Imports {
		d := &p.names.Imports[i]
		if hasComment(p.text, d.Start, d.End) {
			continue
		}
		each(d, func(n *host.ImportName) {
			mentioned := slices.ContainsFunc(tokensOf(documented), func(s string) bool { return s == n.Local })
			if was.Uses[n.Local] > 0 && p.names.Uses[n.Local] == 0 && !(p.names.JSX && n.Local == "React") && !mentioned {
				p.removed[n.Local] = true
			}
		})
	}
}

func tokensOf(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r < 0x80 && !wordByte(byte(r)) })
}

func (p *importPlan) reuse(x Export) (local string) {
	for i := range p.names.Imports {
		d := &p.names.Imports[i]
		if d.Type || !sameModule(p.file, d.Module, x.module) {
			continue
		}
		each(d, func(n *host.ImportName) {
			// Declared once means that no inner scope hides it.
			if local == "" && n.Name == x.name && !n.Type && p.names.Decls[n.Local] == 1 {
				local = n.Local
			}
		})
	}
	return local
}

// allocate picks a name that nothing in the file uses or declares.
func (p *importPlan) allocate(want string) string {
	for i := 1; ; i++ {
		name := want
		if i > 1 {
			name = fmt.Sprint(want, i)
		}
		declared := p.names.Decls[name]
		if p.removed[name] {
			declared--
		}
		if declared == 0 && p.names.Uses[name] == 0 {
			p.names.Decls[name]++
			return name
		}
	}
}

// extendable finds a declaration that can take another named import.
func (p *importPlan) extendable(x Export) *host.Import {
	if x.name == "default" || x.name == "*" {
		return nil
	}
	for i := range p.names.Imports {
		d := &p.names.Imports[i]
		if !d.Type && !d.Attributes && !hasComment(p.text, d.Start, d.End) && d.Clause >= 0 && d.Namespace == nil && sameModule(p.file, d.Module, x.module) {
			return d
		}
	}
	return nil
}

// rewrite removes the unused names of a declaration and adds new ones. A
// declaration left without names still runs its module, unless it is retired
// or only imported types.
func (p *importPlan) rewrite(d *host.Import, added []string, retired bool) {
	total, gone, types := 0, 0, true
	each(d, func(n *host.ImportName) {
		total++
		types = types && (d.Type || n.Type)
		if p.removed[n.Local] {
			gone++
		}
	})
	if gone == 0 && len(added) == 0 {
		return
	}
	list := strings.Join(added, ", ")
	if gone == total && len(added) == 0 {
		if types || retired {
			start, end := d.Start, d.End
			if rest := restOfLine(p.text, end); strings.TrimSpace(rest) == "" {
				end = min(end+len(rest)+1, len(p.text))
			}
			p.edit(start, end, "")
		} else {
			p.edit(d.Clause, d.ModuleStart, "")
		}
		return
	}
	if gone == total {
		p.edit(d.Clause, clauseEnd(d), "{ "+list+" }")
		return
	}
	dropDefault := d.Default != nil && p.removed[d.Default.Local]
	var kept []host.ImportName
	for _, n := range d.Named {
		if !p.removed[n.Local] {
			kept = append(kept, n)
		}
	}
	switch {
	case d.Namespace != nil && p.removed[d.Namespace.Local]:
		p.edit(d.Default.End, d.Namespace.End, "")
	case d.Namespace != nil:
	case len(kept) == 0 && len(added) == 0:
		if d.Open >= 0 {
			p.edit(d.Default.End, d.Close+1, "")
		}
	case len(kept) == 0 && d.Open >= 0:
		p.edit(d.Open, d.Close+1, "{ "+list+" }")
	case len(kept) == 0:
		p.edit(d.Default.End, d.Default.End, ", { "+list+" }")
	default:
		last := kept[len(kept)-1]
		for i, n := range d.Named {
			if p.removed[n.Local] && n.Start < last.Start {
				p.edit(n.Start, d.Named[i+1].Start, "")
			}
		}
		if len(added) > 0 {
			// Follow a layout with one name per line.
			space := p.text[lastBreak(p.text, last.Start):last.Start]
			if !strings.Contains(space, "\n") {
				space = " "
			}
			p.edit(last.End, last.End, ","+space+strings.Join(added, ","+space))
		}
		if end := d.Named[len(d.Named)-1].End; end > last.End {
			p.edit(last.End, end, "")
		}
	}
	if dropDefault {
		next := d.Open
		if d.Namespace != nil {
			next = d.Namespace.Start
		}
		p.edit(d.Default.Start, next, "")
	}
}

func clauseEnd(d *host.Import) (end int) {
	each(d, func(n *host.ImportName) { end = n.End })
	if d.Open >= 0 {
		end = d.Close + 1
	}
	return end
}

// lastBreak is where the whitespace before a position starts.
func lastBreak(text string, at int) int {
	return len(strings.TrimRight(text[:at], " \t\r\n"))
}

func restOfLine(text string, at int) string {
	rest, _, _ := strings.Cut(text[at:], "\n")
	return rest
}

func (p *importPlan) quote(module string) string {
	q := "\""
	if n := len(p.names.Imports); n > 0 {
		q = p.text[p.names.Imports[n-1].ModuleStart:][:1]
	}
	return q + module + q
}

// insert places new declarations after the last import, or before the first
// statement and after any directives and license comment.
func (p *importPlan) insert(clauses []string) {
	if len(clauses) == 0 {
		return
	}
	newline, semicolon := "\n", ";"
	if strings.Contains(p.text, "\r\n") {
		newline = "\r\n"
	}
	if n := len(p.names.Imports); n > 0 {
		last := p.names.Imports[n-1]
		at := last.End
		rest := strings.TrimRight(restOfLine(p.text, at), " \t\r")
		if trimmed := strings.TrimLeft(rest, " \t"); trimmed == "" || strings.HasPrefix(trimmed, "//") {
			at += len(rest)
			if p.text[last.End-1] != ';' {
				semicolon = ""
			}
		}
		var b strings.Builder
		for _, c := range clauses {
			b.WriteString(newline + "import " + c + semicolon)
		}
		// Where the last import is deleted with its line, take its place.
		for _, e := range p.edits {
			if e.Start == last.Start && e.End > last.End && e.text == "" {
				p.edit(e.End, e.End, strings.TrimPrefix(b.String(), newline)+newline)
				return
			}
		}
		p.edit(at, at, b.String())
		return
	}
	at := p.names.Prologue
	lead := p.text[at:p.names.Body]
	before := ""
	if i := strings.LastIndex(lead, newline+newline); i >= 0 && hasComment(p.text, at, at+i) {
		at += i + 2*len(newline)
	} else if at > 0 {
		at += len(restOfLine(p.text, at))
		before = newline
		if at < len(p.text) {
			at++
			before = ""
		}
	} else if strings.HasPrefix(lead, "#!") {
		at = min(len(restOfLine(p.text, 0))+1, len(p.text))
	}
	var b strings.Builder
	b.WriteString(before)
	for _, c := range clauses {
		b.WriteString("import " + c + semicolon + newline)
	}
	p.edit(at, at, b.String())
}

// refers reports whether n is the Export, under whatever local name.
func (m *Match) refers(n *ast.Node, x Export) bool {
	name, object := x.name, strip(n)
	if object.Kind == ast.KindPropertyAccessExpression {
		if v := object.AsPropertyAccessExpression(); v.Name().Text() == x.name {
			name, object = "*", v.Expression
		}
	}
	if object.Kind != ast.KindIdentifier {
		return false
	}
	u := m.unit
	if !u.surveyed {
		u.imports, u.surveyed = host.Sources(u.file), true
	}
	return slices.ContainsFunc(u.imports, func(s host.Source) bool {
		return s.Local == object.Text() && s.Name == name && sameModule(string(u.file.FileName()), s.Module, x.module)
	}) && m.Binding(object).Origin == host.Imported // and not a local that hides it
}
