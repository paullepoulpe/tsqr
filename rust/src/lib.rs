//! Native tsqr over Rust compilers.
//!
//! Rules are generic over a [`Host`]: [`oxc_host::Oxc`] for fast syntax-only
//! runs and [`tsrs_host::Tsrs`] for type-aware ones. Handlers receive the
//! host's own nodes. Matching and editing are shared.
use rustc_hash::FxHashMap;
use serde::Serialize;
use std::sync::Arc;

pub mod console;
mod edits;
mod imports;
mod matcher;
mod names;
pub mod oxc_host;
mod pattern;
pub mod tsrs_host;

pub use edits::{Edit, Patch, Template, apply, fixes};
pub use imports::{Export, Module};
pub use matcher::{Predicate, all_of, any_of, assignable_to, not, string_literal};
pub use names::Binding;
pub use pattern::Pattern;

/// A half-open UTF-8 byte range.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
pub struct Span {
    pub start: usize,
    pub end: usize,
}

/// The kind of expression at the root of a match.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Op {
    Call,
    New,
    Write,
    Binary,
    Member,
}

/// What a type checker knows about an expression, weakest first.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd)]
pub enum Evidence {
    /// No checker, `any`, `unknown`, or no declaration.
    Unknown,
    /// Definitely something else.
    Unrelated,
    /// Only a supertype of a target.
    Broad,
    /// Some union members qualify.
    Partial,
    /// Every possible value qualifies.
    Typed,
}

/// The expression forms patterns understand, over a host's nodes.
pub enum View<'a, N> {
    Ident(&'a str),
    Str(&'a str),
    /// Any other literal or keyword, compared by its source text.
    Literal {
        numeric: bool,
    },
    Member {
        object: N,
        name: &'a str,
        key: N,
        private: bool,
        optional: bool,
    },
    Index {
        object: N,
        index: N,
        optional: bool,
    },
    Call {
        callee: N,
        optional: bool,
        generic: bool,
    },
    New {
        callee: N,
        generic: bool,
        bare: bool,
    },
    /// Assignments and logical operators included.
    Binary {
        op: &'static str,
        left: N,
        right: N,
    },
    Unary {
        op: &'static str,
        operand: N,
    },
    Paren(N),
    NonNull(N),
    Spread,
    Function {
        arrow: bool,
    },
    /// Anything else, with its precedence.
    Other(u8),
}

/// A compiler whose nodes rules can inspect directly.
pub trait Host: 'static {
    type Node<'a>: Copy;
    /// What the host knows about a file beyond its nodes.
    type Context<'a>;

    fn view<'a>(node: Self::Node<'a>) -> View<'a, Self::Node<'a>>;
    /// The expression under parentheses and type assertions.
    fn uncast<'a>(node: Self::Node<'a>) -> Self::Node<'a>;
    fn arguments<'a>(node: Self::Node<'a>) -> Vec<Self::Node<'a>>;
    fn span(node: Self::Node<'_>, source: &str) -> Span;
    /// Each pair is a module and type name. An empty module denotes a global.
    fn relation<'a, 'b>(
        cx: &mut Self::Context<'a>,
        node: Self::Node<'a>,
        names: impl Iterator<Item = (&'b str, &'b str)>,
    ) -> Evidence;
    /// Whether the node can evaluate to a string.
    fn stringy<'a>(cx: &mut Self::Context<'a>, node: Self::Node<'a>) -> Evidence;
    /// What a value name means at an identifier.
    fn lookup<'a>(cx: &mut Self::Context<'a>, at: Self::Node<'a>, name: &str) -> Binding;
    /// Whether the program declares a global value of this name.
    fn declares(cx: &mut Self::Context<'_>, name: &str) -> bool;
    /// Whether anything uses the value of the expression being visited.
    fn consumed<'a>(cx: &Self::Context<'a>, node: Self::Node<'a>) -> bool;
}

pub(crate) fn strip<H: Host>(mut node: H::Node<'_>) -> H::Node<'_> {
    while let View::Paren(inner) = H::view(node) {
        node = inner;
    }
    node
}

/// The text of a string with no interpolation.
pub fn literal<H: Host>(node: H::Node<'_>) -> Option<&str> {
    match H::view(node) {
        View::Str(text) => Some(text),
        _ => None,
    }
}

/// A candidate expression. `name` is the called, constructed, written or read
/// identifier, with literal bracket access normalized. It is empty when the
/// target has no fixed name.
pub struct Site<'a, H: Host> {
    pub op: Op,
    pub name: &'a str,
    pub root: H::Node<'a>,
    pub receiver: Option<H::Node<'a>>,
    pub key: Option<H::Node<'a>>,
    /// Call arguments, or the single assigned value.
    pub args: Vec<H::Node<'a>>,
    /// A plain `=` assignment.
    pub simple: bool,
    pub computed: bool,
}

pub(crate) struct Capture<'a, H: Host> {
    pub name: String,
    pub nodes: Vec<H::Node<'a>>,
    pub rest: bool,
}

/// The file being scanned.
pub(crate) struct File<'a> {
    pub path: String,
    pub source: &'a str,
    /// Has an import or export statement, so it can take more.
    pub module: bool,
    pub imports: Vec<names::Source<'a>>,
}

/// Valid only during the handler call it is passed to.
pub struct Match<'m, 'a, H: Host> {
    rule: &'m str,
    order: usize,
    pub site: Site<'a, H>,
    pub source: &'a str,
    pub context: &'m mut H::Context<'a>,
    file: &'m File<'a>,
    out: &'m mut Outcome,
    pub(crate) pattern: Option<Arc<pattern::Shape>>,
    /// The names the pattern imports.
    pub(crate) imports: Option<Arc<[imports::Export]>>,
    pub(crate) captures: Vec<Capture<'a, H>>,
}

/// A change that needs review before it is applied.
#[derive(Serialize, Clone, Debug)]
pub struct Suggestion {
    pub title: String,
    /// The one to take when several are offered.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub preferred: bool,
    pub edits: Patch,
}

#[derive(Serialize, Clone, Debug)]
pub struct Finding {
    #[serde(skip)]
    order: usize,
    #[serde(flatten)]
    pub span: Span,
    pub rule: String,
    pub confidence: &'static str,
    #[serde(skip_serializing_if = "str::is_empty")]
    pub help: &'static str,
    /// Why a requested rewrite produced no fix.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub withheld: Option<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub fix: Patch,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub suggestions: Vec<Suggestion>,
}

impl Finding {
    /// The edits to make when suggestions are allowed: the fix, or else the
    /// only or the one preferred suggestion.
    pub fn accepted(&self) -> &[Edit] {
        let mut preferred = self.suggestions.iter().filter(|s| s.preferred);
        match (&self.suggestions[..], preferred.next(), preferred.next()) {
            _ if !self.fix.is_empty() => &self.fix,
            ([only], ..) => &only.edits,
            (_, Some(one), None) => &one.edits,
            _ => &[],
        }
    }
}

/// What one file produced. `skipped` counts candidates that a rule declined
/// to report because it lacked the type evidence it requires.
#[derive(Serialize, Default, Debug)]
pub struct Outcome {
    pub findings: Vec<Finding>,
    pub skipped: usize,
}

impl<'a, H: Host> Match<'_, 'a, H> {
    pub fn span(&self, node: H::Node<'a>) -> Span {
        H::span(node, self.source)
    }

    pub fn text(&self, node: H::Node<'a>) -> &'a str {
        let s = self.span(node);
        &self.source[s.start..s.end]
    }

    pub(crate) fn bound(&self, name: &str) -> Option<&Capture<'a, H>> {
        self.captures.iter().find(|b| b.name == name)
    }

    /// Every node bound to a capture. Panics on an undeclared name.
    pub fn nodes(&self, name: &str) -> &[H::Node<'a>] {
        match self.bound(name) {
            Some(b) => &b.nodes,
            None => panic!(
                "{}: no capture named {name}, available captures: {:?}",
                self.rule,
                self.captures.iter().map(|c| &c.name).collect::<Vec<_>>()
            ),
        }
    }

    pub fn node(&self, name: &str) -> H::Node<'a> {
        self.nodes(name)[0]
    }

    pub fn relation(&mut self, node: H::Node<'a>, names: &[&str]) -> Evidence {
        H::relation(self.context, node, names.iter().map(|&name| ("", name)))
    }

    pub fn stringy(&mut self, node: H::Node<'a>) -> Evidence {
        H::stringy(self.context, node)
    }

    pub fn consumed(&self) -> bool {
        H::consumed(self.context, self.site.root)
    }

    /// Where the name of an identifier comes from, or of `member` in
    /// `ns.member` when `ns` is a namespace import. Anything else is local.
    pub fn binding(&mut self, node: H::Node<'a>) -> Binding {
        match H::view(strip::<H>(node)) {
            View::Ident(name) => H::lookup(self.context, strip::<H>(node), name),
            View::Member {
                object,
                name: member,
                private: false,
                ..
            } if matches!(H::view(object), View::Ident(_)) => match self.binding(object) {
                Binding::Imported { module, name } if name == "*" => Binding::Imported {
                    module,
                    name: member.into(),
                },
                _ => Binding::Local,
            },
            _ => Binding::Local,
        }
    }

    /// What a name would mean at an identifier.
    pub fn lookup(&mut self, at: H::Node<'a>, name: &str) -> Binding {
        H::lookup(self.context, at, name)
    }

    /// Whether an identifier is the global of that name.
    pub fn global(&mut self, node: H::Node<'a>) -> Evidence {
        let View::Ident(name) = H::view(node) else {
            return Evidence::Unrelated;
        };
        match H::lookup(self.context, node, name) {
            Binding::Free if H::declares(self.context, name) => Evidence::Typed,
            Binding::Free => Evidence::Unknown,
            _ => Evidence::Unrelated,
        }
    }

    /// Whether a node is the export, under whatever local name.
    pub(crate) fn refers(&mut self, node: H::Node<'a>, x: &imports::Export) -> bool {
        let (name, object) = match H::view(node) {
            View::Member {
                object,
                name: member,
                ..
            } if member == x.name => ("*", object),
            _ => (x.name.as_str(), node),
        };
        let View::Ident(local) = H::view(object) else {
            return false;
        };
        let file = self.file;
        let mut imports = file.imports.iter();
        imports.any(|i| i.local == local && i.name == name && imports::same_module(&file.path, i.module, &x.module))
            // and not a local that hides it
            && matches!(self.binding(object), Binding::Imported { .. })
    }

    pub(crate) fn is_module(&self) -> bool {
        self.file.module
    }

    pub fn report(&mut self, help: &'static str) -> &mut Finding {
        self.report_at(self.site.root, help)
    }

    /// Anchor the diagnostic to a specific node, independently of its fix.
    pub fn report_at(&mut self, node: H::Node<'a>, help: &'static str) -> &mut Finding {
        self.out.findings.push(Finding {
            span: H::span(node, self.source),
            rule: self.rule.to_owned(),
            order: self.order,
            confidence: "syntax",
            help,
            withheld: None,
            fix: vec![],
            suggestions: vec![],
        });
        self.out.findings.last_mut().unwrap()
    }

    /// Reports the match with a rendered template as its fix. When the rewrite
    /// cannot be done safely the finding says why and carries no fix.
    pub fn replace(&mut self, template: &Template) {
        let edits = self.render(template);
        let finding = self.report("");
        match edits {
            Ok(fix) => finding.fix = fix,
            Err(reason) => finding.withheld = Some(reason),
        }
    }

    /// Records a candidate that needs type evidence this run does not have.
    pub fn skip(&mut self) {
        self.out.skipped += 1;
    }
}

type Handler<H> = (
    String,
    usize,
    Box<dyn for<'m, 'a> Fn(&mut Match<'m, 'a, H>) + Send + Sync>,
);

/// Immutable once scanning starts and shared between threads.
pub struct Engine<H: Host> {
    next: usize,
    rules: [FxHashMap<String, Vec<Handler<H>>>; 5],
}

impl<H: Host> Default for Engine<H> {
    fn default() -> Self {
        Engine {
            next: 0,
            rules: Default::default(),
        }
    }
}

/// A group of handlers sharing a diagnostic name.
pub struct Rule<'e, H: Host> {
    engine: &'e mut Engine<H>,
    name: String,
}

impl<H: Host> Rule<'_, H> {
    /// Visits every `op` on `name`. An empty name visits all of them.
    pub fn at(
        &mut self,
        op: Op,
        name: &str,
        handler: impl for<'m, 'a> Fn(&mut Match<'m, 'a, H>) + Send + Sync + 'static,
    ) {
        self.engine.rules[op as usize]
            .entry(name.into())
            .or_default()
            .push((self.name.clone(), self.engine.next, Box::new(handler)));
        self.engine.next += 1;
    }

    pub fn on(
        &mut self,
        pattern: Pattern<H>,
        handler: impl for<'m, 'a> Fn(&mut Match<'m, 'a, H>) + Send + Sync + 'static,
    ) {
        let (op, name) = (pattern.op, pattern.name.clone());
        self.at(op, &name, move |m| {
            if pattern.matches(m) {
                handler(m);
            }
        });
    }

    /// Replaces every match with the template.
    pub fn rewrite(&mut self, pattern: Pattern<H>, template: Template) -> Result<(), String> {
        template.check(&pattern.shape)?;
        self.on(pattern, move |m| m.replace(&template));
        Ok(())
    }
}

impl<H: Host> Engine<H> {
    /// Register handlers under a name that all their findings inherit.
    pub fn rule(&mut self, name: impl Into<String>) -> Rule<'_, H> {
        let name = name.into();
        assert!(!name.is_empty(), "empty rule name");
        Rule { engine: self, name }
    }

    pub(crate) fn visit<'a>(
        &self,
        node: H::Node<'a>,
        file: &File<'a>,
        context: &mut H::Context<'a>,
        out: &mut Outcome,
    ) {
        let Some((op, target)) = target::<H>(node) else {
            return;
        };
        let rules = &self.rules[op as usize];
        if rules.is_empty() {
            return;
        }
        let (name, ..) = name_of::<H>(target);
        self.run(rules.get(name), node, file, context, out);
        if !name.is_empty() {
            self.run(rules.get(""), node, file, context, out);
        }
    }

    fn run<'a>(
        &self,
        handlers: Option<&Vec<Handler<H>>>,
        node: H::Node<'a>,
        file: &File<'a>,
        context: &mut H::Context<'a>,
        out: &mut Outcome,
    ) {
        for (rule, order, handler) in handlers.into_iter().flatten() {
            handler(&mut Match {
                rule,
                order: *order,
                site: site::<H>(node).unwrap(),
                source: file.source,
                context,
                file,
                out,
                pattern: None,
                imports: None,
                captures: vec![],
            });
        }
    }
}

pub(crate) fn is_assignment(op: &str) -> bool {
    op.ends_with('=') && !matches!(op, "==" | "===" | "!=" | "!==" | "<=" | ">=")
}

/// The operation at a node and the expression that names it.
fn target<H: Host>(node: H::Node<'_>) -> Option<(Op, Option<H::Node<'_>>)> {
    Some(match H::view(node) {
        View::Call { callee, .. } => (Op::Call, Some(callee)),
        View::New { callee, .. } => (Op::New, Some(callee)),
        View::Binary { op, left, .. } if is_assignment(op) => (Op::Write, Some(left)),
        View::Binary { .. } => (Op::Binary, None),
        View::Member { .. } | View::Index { .. } => (Op::Member, Some(node)),
        _ => return None,
    })
}

type Name<'a, N> = (&'a str, Option<N>, Option<N>, bool);

fn name_of<'a, H: Host>(target: Option<H::Node<'a>>) -> Name<'a, H::Node<'a>> {
    let Some(target) = target else {
        return ("", None, None, false);
    };
    let target = strip::<H>(target);
    match H::view(target) {
        View::Ident(name) => (name, None, Some(target), false),
        View::Member {
            object,
            name,
            key,
            private,
            ..
        } => (
            if private { "" } else { name },
            Some(object),
            Some(key),
            false,
        ),
        View::Index { object, index, .. } => (
            literal::<H>(index).unwrap_or(""),
            Some(object),
            Some(index),
            true,
        ),
        _ => ("", None, None, false),
    }
}

pub(crate) fn site<H: Host>(root: H::Node<'_>) -> Option<Site<'_, H>> {
    let (op, target) = target::<H>(root)?;
    let (name, receiver, key, computed) = name_of::<H>(target);
    let mut simple = false;
    let args = match H::view(root) {
        View::Binary {
            op: token, right, ..
        } if op == Op::Write => {
            simple = token == "=";
            vec![right]
        }
        View::Call { .. } | View::New { .. } => H::arguments(root),
        _ => vec![],
    };
    Some(Site {
        op,
        name,
        root,
        receiver,
        key,
        args,
        simple,
        computed,
    })
}

pub(crate) fn finish(mut out: Outcome) -> Outcome {
    out.findings
        .sort_by_key(|f| (f.span.start, f.span.end, f.order));
    out
}
