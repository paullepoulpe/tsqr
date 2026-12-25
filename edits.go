package tsqr

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// Span is a half-open UTF-8 byte range.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

func (s Span) contains(o Span) bool { return s.Start <= o.Start && o.End <= s.End }

// A part is new text, or a retained source range. Retained ranges stay
// symbolic until Apply so that edits inside them survive being moved.
type part struct {
	text     string
	imported *Export
	keep     *Span
	prec     int // of the retained expression
	min      int // required by its new surroundings
}

// Edit replaces a source range with parts.
type Edit struct {
	Span
	parts     []part
	prec, old int // precedence of the new and the replaced expression
	preview   string
	requests  []Export
	retire    []string // modules to stop importing once unused
}

// MarshalJSON shows the replacement without edits from other findings.
func (e Edit) MarshalJSON() ([]byte, error) {
	var imports []string
	preview := e.preview
	for _, x := range e.requests {
		imports = append(imports, x.module+"#"+x.name)
	}
	return json.Marshal(struct {
		Span
		Text    string   `json:"text"`
		Imports []string `json:"imports,omitempty"`
	}{e.Span, preview, imports})
}

func textEdit(s Span, text string) Edit {
	return Edit{Span: s, parts: []part{{text: text}}, preview: text}
}

// Patch is a set of edits applied together to one source snapshot.
type Patch []Edit

// ReplaceNode and the insertion helpers use literal source. The caller owns
// grouping and trivia. Use Render for precedence-aware templates.
func (m *Match) ReplaceNode(n *ast.Node, text string) Edit { return textEdit(m.Span(n), text) }
func (m *Match) InsertBefore(n *ast.Node, text string) Edit {
	at := m.Span(n).Start
	return textEdit(Span{at, at}, text)
}
func (m *Match) InsertAfter(n *ast.Node, text string) Edit {
	return textEdit(Span{n.End(), n.End()}, text)
}

// Rename replaces the called, written or read name.
func (m *Match) Rename(name string) Patch { return Patch{textEdit(m.Span(m.Key), name)} }

// CompiledTemplate is replacement text whose captures refer to pattern captures or to
// names given to Bind.
type CompiledTemplate struct {
	shape   *shape
	bound   map[string]string
	imports map[string]Export
	retired []string
}

// Import binds names in the template to module exports. Apply reuses existing
// imports and allocates fresh names for conflicts.
func (t CompiledTemplate) Import(refs ...Export) CompiledTemplate {
	t.imports = t.shape.bind(t.imports, refs)
	return t
}

// Retire removes the import of a module entirely when the edits leave none of
// its names in use. Otherwise `import "module"` stays for its side effects.
func (t CompiledTemplate) Retire(modules ...string) CompiledTemplate {
	for _, m := range modules {
		t.retired = append(t.retired[:len(t.retired):len(t.retired)], absolute(m))
	}
	return t
}

// A slot is template text to fill in: a capture, or a fixed replacement.
type slot struct {
	hole
	text     string
	imported *Export
}

// slots lists what to fill in, in order. Names the pattern imports mean the
// same in the template.
func (t CompiledTemplate) slots(p *CompiledPattern) ([]slot, []Export) {
	var out []slot
	var requests []Export
	for _, h := range t.shape.holes {
		out = append(out, slot{hole: h})
	}
	for _, w := range t.shape.words {
		x, ok := t.imports[w.name]
		if !ok {
			x, ok = p.imports[w.name]
		}
		if ok && w.ref {
			out = append(out, slot{hole{Span: w.Span}, "", &x})
			if !slices.Contains(requests, x) {
				requests = append(requests, x)
			}
		} else if w.escaped {
			out = append(out, slot{hole{Span: w.Span}, w.name, nil})
		}
	}
	slices.SortFunc(out, func(a, b slot) int { return a.Start - b.Start })
	return out, requests
}

// Template parses a replacement. Invalid templates panic at registration.
func Template(text string) CompiledTemplate {
	s, err := compile(text)
	if err != nil {
		panic("tsqr: " + err.Error())
	}
	if s.prec == 0 {
		panic(fmt.Sprintf("tsqr: %q is a comma expression", text))
	}
	return CompiledTemplate{shape: s}
}

// Bind supplies computed text. The author is responsible for its syntax,
// except that a property name must be an identifier.
func (t CompiledTemplate) Bind(name, text string) CompiledTemplate {
	bound := map[string]string{name: text}
	for k, v := range t.bound {
		if k != name {
			bound[k] = v
		}
	}
	t.bound = bound
	return t
}

func (t CompiledTemplate) check(p *CompiledPattern) error {
	for _, h := range t.shape.holes {
		if _, ok := t.bound[h.name]; ok && !h.rest {
			continue
		}
		i := slices.IndexFunc(p.shape.holes, func(o hole) bool { return o.name == h.name })
		if i < 0 || h.name == "_" {
			return fmt.Errorf("template uses $%s, which the pattern does not capture", h.name)
		}
		if p.shape.holes[i].rest != h.rest {
			return fmt.Errorf("$%s must be a list capture in both the pattern and the template", h.name)
		}
	}
	return nil
}

var identifier = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)

// Render turns a template into edits, or explains why it cannot be done
// without changing meaning or losing comments.
func (m *Match) Render(t CompiledTemplate) (Patch, error) {
	if m.pattern == nil {
		return nil, errors.New("a template needs a pattern match")
	}
	if err := t.check(m.pattern); err != nil {
		return nil, err
	}
	var parts []part
	text := func(s string) {
		if s == "" {
			return
		}
		if n := len(parts); n > 0 && parts[n-1].keep == nil && parts[n-1].imported == nil {
			parts[n-1].text += s
		} else {
			parts = append(parts, part{text: s})
		}
	}
	kept := map[string]bool{}
	pos := 0
	dropComma := false
	literal := func(end int) string {
		s := t.shape.text[pos:end]
		if dropComma {
			s = strings.TrimPrefix(strings.TrimLeft(s, " \t\r\n"), ",")
			s = strings.TrimLeft(s, " \t\r\n")
			dropComma = false
		}
		return s
	}
	slots, requests := t.slots(m.pattern)
	if len(t.bound) == 0 && len(requests) == 0 && len(m.pattern.imports) == 0 && len(t.retired) == 0 {
		if edit, ok := m.simpleEdit(t); ok {
			return Patch{edit}, nil
		}
	}
	if len(requests) > 0 && !m.unit.module {
		return nil, errors.New("the file is not an ES module, so it cannot import")
	}
	for _, h := range slots {
		before := literal(h.Start)
		pos = h.End
		if h.imported != nil {
			text(before)
			parts = append(parts, part{imported: h.imported})
			continue
		}
		if h.text != "" {
			text(before + h.text)
			continue
		}
		if s, ok := t.bound[h.name]; ok {
			if h.id && !identifier.MatchString(s) {
				return nil, fmt.Errorf("%q is not a property name", s)
			}
			text(before + s)
			continue
		}
		b := m.bound(h.name)
		if len(b.nodes) == 0 { // an empty list takes a separator with it
			trimmed := strings.TrimRight(before, " \t\r\n")
			if strings.HasSuffix(trimmed, ",") {
				before = strings.TrimSuffix(trimmed, ",")
			} else {
				dropComma = true
			}
			text(before)
			continue
		}
		first, last := b.nodes[0], b.nodes[len(b.nodes)-1]
		if h.id && !identifier.MatchString(m.Text(first)) {
			return nil, fmt.Errorf("$%s is not a property name", h.name)
		}
		if kept[h.name] && (b.rest || first.Kind != ast.KindIdentifier && first.Kind != ast.KindThisKeyword && !Literal(first)) {
			return nil, fmt.Errorf("$%s would be evaluated twice", h.name)
		}
		kept[h.name] = true
		text(before)
		keep := part{keep: &Span{m.Span(first).Start, last.End()}, prec: precPrimary, min: h.min}
		if !b.rest && !h.id {
			keep.prec = precedence(first)
		}
		parts = append(parts, keep)
	}
	text(literal(len(t.shape.text)))

	// `a?.b.old()` skips the whole call when a is missing. That only holds
	// after the rewrite if the chain still leads the expression.
	if h := m.pattern.shape.holes; len(h) > 0 && h[0].Start == 0 && h[0].min == precCall {
		if b := m.bound(h[0].name); b != nil && inChain(b.nodes[0]) {
			start := m.Span(b.nodes[0]).Start
			if parts[0].keep == nil || parts[0].keep.Start != start || parts[0].min != precCall {
				return nil, errors.New("moving an optional chain changes what it skips")
			}
			parts[0].min = 0
		}
	}

	root := m.Span(m.Root)
	// A bare capture inherits its value's precedence, even when another
	// rewrite changes that value. Keep the whole edit for statement checks.
	if len(parts) == 1 && parts[0].keep != nil {
		if !delimited(m.Source, root) {
			parts[0].min = precedence(m.Root)
		}
	}
	at := root.Start
	var spans []Span
	for _, p := range parts {
		if p.keep != nil {
			spans = append(spans, *p.keep)
		}
	}
	slices.SortFunc(spans, func(a, b Span) int { return a.Start - b.Start })
	for _, s := range append(spans, Span{root.End, root.End}) {
		if s.Start > at && hasComment(m.Source, at, s.Start) {
			return nil, errors.New("comments would be lost")
		}
		at = max(at, s.End)
	}
	e := Edit{Span: root, parts: parts, prec: t.shape.prec, old: precedence(m.Root), retire: t.retired}
	preview, err := (&composer{src: m.Source}).edit(&e, false)
	if err != nil {
		return nil, err
	}
	e.preview = preview
	e.requests = requests
	return Patch{e}, nil
}

// Only edit a single token when the rest of the template is identical.
// Any structural change goes through the fragment renderer.
func (m *Match) simpleEdit(t CompiledTemplate) (Edit, bool) {
	before, after := m.pattern.shape.text, t.shape.text
	if m.Key != nil && !m.Computed && m.pattern.name != "" {
		site, _ := describe(m.pattern.shape.root, everyOp)
		end := site.Key.End() - 1
		start := end - len(site.Name)
		if start >= 0 && before[start:end] == site.Name && !strings.HasPrefix(site.Name, "$") {
			if name, ok := strings.CutPrefix(after, before[:start]); ok {
				if name, ok = strings.CutSuffix(name, before[end:]); ok && identifier.MatchString(name) && !strings.HasPrefix(name, "$") {
					return textEdit(m.Span(m.Key), name), true
				}
			}
		}
	}
	// Appending a literal argument preserves comments before existing ones.
	if m.Op == Call && len(m.Args) > 0 && strings.HasSuffix(before, ")") && strings.HasSuffix(after, ")") {
		extra, ok := strings.CutPrefix(after[:len(after)-1], before[:len(before)-1])
		if ok && strings.HasPrefix(extra, ",") && !strings.Contains(extra, "$") {
			at := m.Args[len(m.Args)-1].End()
			return textEdit(Span{at, at}, extra), true
		}
	}
	return Edit{}, false
}

func wordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// Only check discarded text. A false positive just withholds a rewrite.
func hasComment(text string, start, end int) bool {
	gap := text[start:end]
	return strings.Contains(gap, "//") || strings.Contains(gap, "/*")
}

// Fixes selects patches without mutating the diagnostics.
func Fixes(findings []Finding, suggestions bool) Patch {
	var patch Patch
	for i := range findings {
		f := &findings[i]
		edits := f.Fix
		if suggestions {
			edits = f.Accepted()
		}
		patch = append(patch, edits...)
	}
	return patch
}

// Apply composes a patch against the original source.
// Edits inside a range that another edit keeps exactly once move with it.
// Anything else that overlaps is a conflict and leaves the file unchanged.
// Imports are then added, and those that lost their last use removed.
func Apply(file, src string, patch Patch) (string, error) {
	c := composer{src: src}
	var retired []string
	for _, e := range patch {
		retired = append(retired, e.retire...)
		duplicate := slices.ContainsFunc(c.edits, func(o Edit) bool {
			return o.Span == e.Span && o.preview == e.preview && slices.Equal(o.requests, e.requests)
		})
		if !duplicate || e.Start == e.End {
			c.edits = append(c.edits, e)
		}
	}
	slices.SortStableFunc(c.edits, func(a, b Edit) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		if (a.Start == a.End) != (b.Start == b.End) { // insertions go before the text they precede
			return a.End - b.End
		}
		return b.End - a.End
	})
	c.used = make([]int, len(c.edits))
	out, err := c.span(Span{0, len(src)})
	if err != nil {
		return "", err
	}
	for i, n := range c.used {
		if n != 1 {
			return "", fmt.Errorf("conflicting edits at byte %d", c.edits[i].Start)
		}
	}
	if len(c.edits) == 0 {
		return src, nil
	}
	return resolveImports(file, src, out, c.imports, retired)
}

type composer struct {
	src     string
	edits   []Edit
	used    []int
	imports []Export
}

func (c *composer) span(s Span) (string, error) {
	var b strings.Builder
	pos := s.Start
	first, _ := slices.BinarySearchFunc(c.edits, s.Start, func(e Edit, start int) int { return e.Start - start })
	for i := first; i < len(c.edits) && c.edits[i].Start <= s.End; i++ {
		e := &c.edits[i]
		if e.Start < pos || !s.contains(e.Span) || e.Start == e.End && (e.Start == s.Start && s.Start > 0 || e.Start == s.End && s.End < len(c.src)) {
			continue // nested or foreign; the use count exposes anything lost
		}
		text, err := c.edit(e, e.Span == s && (s.Start != 0 || s.End != len(c.src)))
		if err != nil {
			return "", err
		}
		c.used[i]++
		join(&b, c.src[pos:e.Start])
		join(&b, text)
		pos = e.End
	}
	join(&b, c.src[pos:s.End])
	return b.String(), nil
}

// join appends text, separating tokens that an edit would otherwise fuse, as
// in `return"a"` becoming `returnf("a")`.
func join(b *strings.Builder, text string) {
	if before := b.String(); before != "" && text != "" {
		last, next := before[len(before)-1], text[0]
		if wordByte(last) && wordByte(next) || last == next && (next == '+' || next == '-') {
			b.WriteByte(' ')
		}
	}
	b.WriteString(text)
}

// edit renders one edit. A slot decides on parentheses itself when the edit
// fills it exactly.
func (c *composer) edit(e *Edit, fills bool) (string, error) {
	var b strings.Builder
	for _, p := range e.parts {
		if p.imported != nil {
			if len(c.edits) == 0 {
				b.WriteString(p.imported.local)
			} else {
				c.imports = append(c.imports, *p.imported)
				b.WriteString(importMarker)
			}
			continue
		}
		if p.keep == nil {
			b.WriteString(p.text)
			continue
		}
		text, err := c.span(*p.keep)
		if err != nil {
			return "", err
		}
		prec := p.prec
		for i := range c.edits {
			if c.edits[i].Span == *p.keep && c.edits[i].prec > 0 {
				prec = c.edits[i].prec
			}
		}
		before := b.String()
		sign := before != "" && text != "" && (text[0] == '+' || text[0] == '-') && before[len(before)-1] == text[0]
		// A nested unwrap loses the delimiters of its original call.
		nestedBare := fills && len(e.parts) == 1 && (prec < precCall || startsStatement(text))
		if prec < p.min || sign || nestedBare {
			text = "(" + text + ")"
		}
		b.WriteString(text)
	}
	text := b.String()
	if e.prec == 0 || fills { // a name or gap edit, not a whole expression
		return text, nil
	}
	original := c.src[e.Start:e.End]
	if (e.prec < e.old || startsStatement(text) && !startsStatement(original)) && !delimited(c.src, e.Span) {
		text = "(" + text + ")"
	}
	if bracketStart(text) && !bracketStart(original) && continuesLine(c.src, e.Start) {
		return "", errors.New("the replacement would join the previous line")
	}
	return text, nil
}

// bracketStart reports whether text could continue the line before it.
func bracketStart(text string) bool {
	return text != "" && strings.IndexByte("([`/+-", text[0]) >= 0
}

func startsStatement(text string) bool {
	if text == "" || text[0] == '{' {
		return text != ""
	}
	i := 0
	for i < len(text) && wordByte(text[i]) {
		i++
	}
	switch text[:i] {
	case "function", "class", "async", "let":
		return true
	}
	return false
}

// delimited reports whether the neighbouring tokens already isolate a full
// assignment expression. False only costs a pair of parentheses.
func delimited(src string, s Span) bool {
	before := strings.TrimRight(src[:s.Start], " \t\r\n")
	after := strings.TrimLeft(src[s.End:], " \t\r\n")
	return before != "" && after != "" && strings.IndexByte("),];", after[0]) >= 0 &&
		(strings.IndexByte("([,", before[len(before)-1]) >= 0 || strings.HasSuffix(before, " ="))
}

// continuesLine reports whether text starting here with ( or [ could attach
// to an unterminated previous statement.
func continuesLine(src string, at int) bool {
	before := strings.TrimRight(src[:at], " \t\r\n")
	return before != "" && strings.Contains(src[len(before):at], "\n") &&
		strings.IndexByte(";{(,[=:?&|", before[len(before)-1]) < 0 && !strings.HasSuffix(before, "=>")
}
