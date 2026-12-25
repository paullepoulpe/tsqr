//! Templates, and the composition of edits from independent matches.
use crate::imports::{self, Export, absolute};
use crate::pattern::{CALL, Hole, Shape, compile, in_chain, precedence};
use crate::*;

/// New text, or a retained source range. Retained ranges stay symbolic until
/// [`apply`] so that edits inside them survive being moved.
#[derive(Clone, Debug)]
enum Part {
    Text(String),
    Imported(Export),
    Keep {
        span: Span,
        /// Of the retained expression.
        prec: u8,
        /// Required by its new surroundings.
        min: u8,
    },
}

/// Replaces a source range.
#[derive(Clone, Debug, Serialize)]
pub struct Edit {
    #[serde(flatten)]
    pub span: Span,
    /// The replacement without edits from other findings.
    pub text: String,
    /// The exports the replacement needs.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub imports: Vec<String>,
    #[serde(skip)]
    requests: Vec<Export>,
    #[serde(skip)]
    parts: Vec<Part>,
    /// Precedence of the new and the replaced expression. Zero for an edit
    /// that is not a whole expression.
    #[serde(skip)]
    prec: u8,
    #[serde(skip)]
    old: u8,
    /// Modules to stop importing once unused.
    #[serde(skip)]
    retire: Vec<String>,
}

fn text_edit(span: Span, text: &str) -> Edit {
    Edit {
        span,
        text: text.into(),
        imports: vec![],
        requests: vec![],
        parts: vec![Part::Text(text.into())],
        prec: 0,
        old: 0,
        retire: vec![],
    }
}

/// Replacement text whose captures refer to pattern captures or to names given
/// to [`Template::bind`].
#[derive(Clone)]
pub struct Template {
    shape: Arc<Shape>,
    bound: Vec<(String, String)>,
    imports: Arc<[Export]>,
    retired: Vec<String>,
}

/// Template text to fill in, in order.
enum Slot<'t> {
    Hole(&'t Hole),
    Fixed(Span, Part),
}

impl Template {
    pub fn new(text: &str) -> Result<Self, String> {
        let (shape, ()) = compile(text, |_, _| Ok(()))?;
        if shape.prec == 0 {
            return Err(format!("{text:?} is a comma expression"));
        }
        Ok(Template {
            shape: Arc::new(shape),
            bound: vec![],
            imports: Arc::new([]),
            retired: vec![],
        })
    }

    /// Bind template names to module exports. Applying the patch resolves aliases.
    pub fn import(mut self, references: &[Export]) -> Result<Self, String> {
        self.imports = self.shape.bind(&self.imports, references)?;
        Ok(self)
    }

    /// Removes the import of a module entirely when the edits leave none of its
    /// names in use. Otherwise `import "module"` stays for its side effects.
    pub fn retire(mut self, modules: &[&str]) -> Self {
        self.retired.extend(modules.iter().map(|m| absolute(m)));
        self
    }

    /// Names the pattern imports mean the same in the template.
    fn slots(&self, pattern: &[Export]) -> (Vec<(usize, Slot<'_>)>, Vec<Export>) {
        let mut out: Vec<_> = self
            .shape
            .holes
            .iter()
            .map(|h| (h.span.start, Slot::Hole(h)))
            .collect();
        let mut requests = vec![];
        for w in &self.shape.words {
            let x = self
                .imports
                .iter()
                .chain(pattern)
                .find(|x| x.local == w.name);
            let text = match x {
                Some(x) if w.reference => {
                    if !requests.contains(x) {
                        requests.push(x.clone());
                    }
                    Part::Imported(x.clone())
                }
                _ if w.escaped => Part::Text(w.name.clone()),
                _ => continue,
            };
            out.push((w.span.start, Slot::Fixed(w.span, text)));
        }
        out.sort_by_key(|(start, _)| *start);
        (out, requests)
    }

    /// Supplies computed text. The author is responsible for its syntax,
    /// except that a property name must be an identifier.
    pub fn bind(&self, name: &str, text: impl Into<String>) -> Self {
        let mut out = self.clone();
        out.bound.retain(|(n, _)| n != name);
        out.bound.push((name.into(), text.into()));
        out
    }

    fn bound(&self, name: &str) -> Option<&str> {
        self.bound
            .iter()
            .find(|(n, _)| n == name)
            .map(|(_, t)| t.as_str())
    }

    pub(crate) fn check(&self, pattern: &Shape) -> Result<(), String> {
        for h in &self.shape.holes {
            if self.bound(&h.name).is_some() && !h.rest {
                continue;
            }
            match pattern.holes.iter().find(|o| o.name == h.name) {
                Some(o) if h.name != "_" && o.rest == h.rest => {}
                Some(_) if h.name != "_" => {
                    return Err(format!(
                        "${} must be a list capture in both the pattern and the template",
                        h.name
                    ));
                }
                _ => {
                    return Err(format!(
                        "template uses ${}, which the pattern does not capture",
                        h.name
                    ));
                }
            }
        }
        Ok(())
    }
}

pub(crate) fn is_word(c: u8) -> bool {
    c == b'_' || c == b'$' || c >= 0x80 || c.is_ascii_alphanumeric()
}

fn is_identifier(text: &str) -> bool {
    let ascii = |c: u8| is_word(c) && c < 0x80;
    !text.is_empty() && !text.as_bytes()[0].is_ascii_digit() && text.bytes().all(ascii)
}

const LOST: &str = "comments would be lost";

fn push_text(parts: &mut Vec<Part>, text: &str) {
    match parts.last_mut() {
        _ if text.is_empty() => {}
        Some(Part::Text(last)) => last.push_str(text),
        _ => parts.push(Part::Text(text.into())),
    }
}

impl<'a, H: Host> Match<'_, 'a, H> {
    /// Literal source edits. Callers own grouping and trivia. Use render for templates.
    pub fn replace_node(&self, node: H::Node<'a>, text: &str) -> Edit {
        text_edit(self.span(node), text)
    }
    pub fn insert_before(&self, node: H::Node<'a>, text: &str) -> Edit {
        let at = self.span(node).start;
        text_edit(Span { start: at, end: at }, text)
    }
    pub fn insert_after(&self, node: H::Node<'a>, text: &str) -> Edit {
        let at = self.span(node).end;
        text_edit(Span { start: at, end: at }, text)
    }

    /// Replaces the called, written or read name.
    pub fn rename(&self, name: &str) -> Patch {
        let key = self.site.key.expect("the match has no name");
        vec![text_edit(self.span(key), name)]
    }

    /// Turns a template into edits, or explains why it cannot be done without
    /// changing meaning or losing comments.
    pub fn render(&self, template: &Template) -> Result<Patch, String> {
        let pattern = self
            .pattern
            .as_ref()
            .ok_or("a template needs a pattern match")?;
        template.check(pattern)?;
        let shape = &template.shape;
        let mut parts = vec![];
        let mut kept: Vec<&str> = vec![];
        let mut pos = 0;
        let mut drop_comma = false;
        let (slots, requests) = template.slots(self.imports.as_deref().unwrap_or_default());
        if template.bound.is_empty()
            && requests.is_empty()
            && self.imports.as_deref().unwrap_or_default().is_empty()
            && template.retired.is_empty()
            && let Some(edit) = self.simple_edit(pattern, shape)
        {
            return Ok(vec![edit]);
        }
        if !requests.is_empty() && !self.is_module() {
            return Err("the file is not an ES module, so it cannot import".into());
        }
        for (_, slot) in &slots {
            let h = match slot {
                Slot::Hole(h) => h,
                Slot::Fixed(span, text) => {
                    push_text(
                        &mut parts,
                        gap(&shape.text[pos..span.start], &mut drop_comma),
                    );
                    parts.push(text.clone());
                    pos = span.end;
                    continue;
                }
            };
            let mut before = gap(&shape.text[pos..h.span.start], &mut drop_comma);
            pos = h.span.end;
            if let Some(text) = template.bound(&h.name) {
                if h.id && !is_identifier(text) {
                    return Err(format!("{text:?} is not a property name"));
                }
                push_text(&mut parts, before);
                push_text(&mut parts, text);
                continue;
            }
            let b = self.bound(&h.name).unwrap();
            let (Some(&first), Some(&last)) = (b.nodes.first(), b.nodes.last()) else {
                // An empty list takes a separator with it.
                match before.trim_end().strip_suffix(',') {
                    Some(trimmed) => before = trimmed,
                    None => drop_comma = true,
                }
                push_text(&mut parts, before);
                continue;
            };
            if h.id && !is_identifier(self.text(first)) {
                return Err(format!("${} is not a property name", h.name));
            }
            let pure = match H::view(first) {
                View::Ident(_) | View::Str(_) => true,
                View::Literal { .. } => self.text(first) == "this",
                _ => false,
            };
            if kept.contains(&h.name.as_str()) && (b.rest || !pure) {
                return Err(format!("${} would be evaluated twice", h.name));
            }
            kept.push(&h.name);
            push_text(&mut parts, before);
            parts.push(Part::Keep {
                span: Span {
                    start: self.span(first).start,
                    end: self.span(last).end,
                },
                prec: if b.rest || h.id {
                    pattern::PRIMARY
                } else {
                    precedence::<H>(first)
                },
                min: h.min,
            });
        }
        push_text(&mut parts, gap(&shape.text[pos..], &mut drop_comma));

        // `a?.b.old()` skips the whole call when a is missing. That only holds
        // after the rewrite if the chain still leads the expression.
        if let Some(h) = pattern.holes.first()
            && h.span.start == 0
            && h.min == CALL
            && let Some(b) = self.bound(&h.name)
            && in_chain::<H>(b.nodes[0])
        {
            let start = self.span(b.nodes[0]).start;
            match parts.first_mut() {
                Some(Part::Keep { span, min, .. }) if span.start == start && *min == CALL => {
                    *min = 0
                }
                _ => return Err("moving an optional chain changes what it skips".into()),
            }
        }

        let root = self.span(self.site.root);
        // A bare capture inherits its value's precedence, including nested edits.
        // Keep the whole edit for statement checks.
        if let [Part::Keep { min, .. }] = parts.as_mut_slice() {
            if !delimited(self.source, root) {
                *min = precedence::<H>(self.site.root);
            }
        }
        let mut spans: Vec<Span> = vec![];
        for p in &parts {
            if let Part::Keep { span, .. } = p {
                spans.push(*span);
            }
        }
        spans.sort_by_key(|s| s.start);
        spans.push(Span {
            start: root.end,
            end: root.end,
        });
        let mut at = root.start;
        for s in spans {
            if s.start > at && has_comment(self.source, at, s.start) {
                return Err(LOST.into());
            }
            at = at.max(s.end);
        }
        let mut edit = Edit {
            span: root,
            text: String::new(),
            imports: requests
                .iter()
                .map(|x| format!("{}#{}", x.module, x.name))
                .collect(),
            requests,
            retire: template.retired.clone(),
            parts,
            prec: shape.prec,
            old: precedence::<H>(self.site.root),
        };
        let preview = Composer::new(self.source, vec![]).edit(&edit, false)?;
        edit.text = preview;
        Ok(vec![edit])
    }

    /// Keep original formatting for a single name change or a literal argument
    /// appended to an existing call. Render structural changes as fragments.
    fn simple_edit(&self, pattern: &Shape, template: &Shape) -> Option<Edit> {
        let before = &pattern.text;
        let after = &template.text;
        if !self.site.computed
            && let (Some(key), Some(span)) = (self.site.key, pattern.key)
            && !before[span.start..span.end].starts_with('$')
            && let Some(rest) = after.strip_prefix(&before[..span.start])
            && let Some(name) = rest.strip_suffix(&before[span.end..])
            && !name.starts_with('$')
            && is_identifier(name)
        {
            return Some(text_edit(self.span(key), name));
        }
        if self.site.op == Op::Call
            && let Some(&last) = self.site.args.last()
            && let Some(extra) = after
                .strip_suffix(')')?
                .strip_prefix(before.strip_suffix(')')?)
            && extra.starts_with(',')
            && !extra.contains('$')
        {
            let at = self.span(last).end;
            return Some(text_edit(Span { start: at, end: at }, extra));
        }
        None
    }
}

/// Template text between holes, minus a separator orphaned by an empty list.
fn gap<'t>(text: &'t str, drop_comma: &mut bool) -> &'t str {
    if !std::mem::take(drop_comma) {
        return text;
    }
    let text = text.trim_start();
    text.strip_prefix(',').unwrap_or(text).trim_start()
}

/// Only check discarded text. A false positive just withholds a rewrite.
pub(crate) fn has_comment(text: &str, start: usize, end: usize) -> bool {
    let gap = &text[start..end];
    gap.contains("//") || gap.contains("/*")
}

/// A set of edits applied together to one source snapshot.
pub type Patch = Vec<Edit>;

/// Select patches without mutating the diagnostics.
pub fn fixes(findings: &[Finding], suggestions: bool) -> Patch {
    findings
        .iter()
        .flat_map(|f| if suggestions { f.accepted() } else { &f.fix })
        .cloned()
        .collect()
}

/// Compose a patch against the original source.
///
/// Edits inside a range that another edit keeps exactly once move with it.
/// Anything else that overlaps is a conflict and leaves the file unchanged.
/// Imports are then added, and those that lost their last use removed.
pub fn apply(file: &str, src: &str, patch: Patch) -> Result<String, String> {
    let mut edits: Vec<Edit> = vec![];
    let mut retired = vec![];
    for e in patch {
        retired.extend_from_slice(&e.retire);
        let empty = e.span.start == e.span.end;
        if empty
            || !edits
                .iter()
                .any(|o| o.span == e.span && o.text == e.text && o.requests == e.requests)
        {
            edits.push(e);
        }
    }
    // Insertions go before the text they precede, then outer before inner.
    let order = |e: &Edit| {
        let empty = e.span.start == e.span.end;
        (e.span.start, !empty, std::cmp::Reverse(e.span.end))
    };
    edits.sort_by_key(order);
    if edits.is_empty() {
        return Ok(src.into());
    }
    let mut composer = Composer::new(src, edits);
    let out = composer.span(Span {
        start: 0,
        end: src.len(),
    })?;
    match composer.used.iter().position(|&n| n != 1) {
        Some(i) => Err(format!(
            "conflicting edits at byte {}",
            composer.edits[i].span.start
        )),
        None => imports::resolve(file, src, &out, &composer.imports, &retired),
    }
}

struct Composer<'s> {
    src: &'s str,
    edits: Arc<[Edit]>,
    used: Vec<usize>,
    imports: Vec<Export>,
}

impl<'s> Composer<'s> {
    fn new(src: &'s str, edits: Vec<Edit>) -> Self {
        Composer {
            src,
            used: vec![0; edits.len()],
            imports: vec![],
            edits: edits.into(),
        }
    }

    fn span(&mut self, s: Span) -> Result<String, String> {
        let edits = self.edits.clone();
        let mut out = String::new();
        let mut pos = s.start;
        let first = edits.partition_point(|e| e.span.start < s.start);
        for (i, e) in edits.iter().enumerate().skip(first) {
            let Span { start, end } = e.span;
            if start > s.end {
                break;
            }
            let at_edge = start == s.start && start > 0 || end == s.end && end < self.src.len();
            if start < pos || end > s.end || start == end && at_edge {
                continue; // nested or foreign; the use count exposes anything lost
            }
            let text = self.edit(e, e.span == s && (s.start != 0 || s.end != self.src.len()))?;
            self.used[i] += 1;
            join(&mut out, &self.src[pos..start]);
            join(&mut out, &text);
            pos = end;
        }
        join(&mut out, &self.src[pos..s.end]);
        Ok(out)
    }

    /// Renders one edit. A slot decides on parentheses itself when the edit
    /// fills it exactly.
    fn edit(&mut self, e: &Edit, fills: bool) -> Result<String, String> {
        let mut out = String::new();
        for part in &e.parts {
            let (span, mut prec, min) = match part {
                Part::Imported(x) => {
                    if self.edits.is_empty() {
                        out.push_str(&x.local)
                    } else {
                        self.imports.push(x.clone());
                        out.push_str(imports::IMPORT_MARKER);
                    }
                    continue;
                }
                Part::Text(text) => {
                    out.push_str(text);
                    continue;
                }
                Part::Keep { span, prec, min } => (*span, *prec, *min),
            };
            let text = self.span(span)?;
            if let Some(inner) = self.edits.iter().find(|i| i.span == span && i.prec > 0) {
                prec = inner.prec;
            }
            let sign = text.starts_with(['+', '-']) && out.bytes().last() == text.bytes().next();
            // A nested unwrap loses the delimiters of its original call.
            let nested_bare =
                fills && e.parts.len() == 1 && (prec < CALL || starts_statement(&text));
            if prec < min || sign || nested_bare {
                out.push('(');
                out.push_str(&text);
                out.push(')');
            } else {
                out.push_str(&text);
            }
        }
        if e.prec == 0 || fills {
            return Ok(out);
        }
        let original = &self.src[e.span.start..e.span.end];
        let statement = starts_statement(&out) && !starts_statement(original);
        if (e.prec < e.old || statement) && !delimited(self.src, e.span) {
            out = format!("({out})");
        }
        if bracket_start(&out) && !bracket_start(original) && continues_line(self.src, e.span.start)
        {
            return Err("the replacement would join the previous line".into());
        }
        Ok(out)
    }
}

/// Appends text, separating tokens that an edit would otherwise fuse, as in
/// `return"a"` becoming `returnf("a")`.
fn join(out: &mut String, text: &str) {
    if let (Some(last), Some(next)) = (out.bytes().last(), text.bytes().next())
        && (is_word(last) && is_word(next) || last == next && matches!(next, b'+' | b'-'))
    {
        out.push(' ');
    }
    out.push_str(text);
}

/// Whether text could continue the line before it.
fn bracket_start(text: &str) -> bool {
    text.starts_with(['(', '[', '`', '/', '+', '-'])
}

fn starts_statement(text: &str) -> bool {
    let word = text.bytes().take_while(|&c| is_word(c)).count();
    text.starts_with('{') || matches!(&text[..word], "function" | "class" | "async" | "let")
}

const SPACE: [char; 4] = [' ', '\t', '\r', '\n'];

/// Whether the neighbouring tokens already isolate a full assignment
/// expression. False only costs a pair of parentheses.
fn delimited(src: &str, s: Span) -> bool {
    let before = src[..s.start].trim_end_matches(SPACE);
    let after = src[s.end..].trim_start_matches(SPACE);
    after.starts_with([')', ',', ']', ';'])
        && (before.ends_with(['(', ',', '[']) || before.ends_with(" ="))
}

/// Whether text starting here with ( or [ could attach to an unterminated
/// previous statement.
fn continues_line(src: &str, at: usize) -> bool {
    let before = src[..at].trim_end_matches(SPACE);
    !before.is_empty()
        && src[before.len()..at].contains('\n')
        && !before.ends_with([';', '{', '(', ',', '[', '=', ':', '?', '&', '|'])
        && !before.ends_with("=>")
}
