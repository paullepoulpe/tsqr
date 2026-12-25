//! Structural patterns. Pattern text is parsed once by Oxc into a small owned
//! tree, then matched against any host's nodes.
use crate::imports::Export;
use crate::{Arc, Capture, Host, Match, Op, Span, View, is_assignment, oxc_host, site, strip};
use oxc::allocator::Allocator;
use oxc::ast::AstKind;
use oxc::ast::ast::{
    ArrayExpressionElement, BindingIdentifier, Expression, IdentifierName, IdentifierReference,
    ObjectProperty, ObjectPropertyKind, PropertyKey, Statement,
};
use oxc::ast_visit::Visit;
use oxc::parser::Parser;
use oxc::span::{GetSpan, SourceType};

// Expression precedence, low to high. Only the order matters.
pub const ASSIGN: u8 = 1;
pub const CONDITIONAL: u8 = 2;
const COALESCE: u8 = 3;
const OR: u8 = 4;
const BIT_OR: u8 = 6;
pub const RELATIONAL: u8 = 10;
const ADD: u8 = 12;
const EXPONENT: u8 = 14;
pub const UNARY: u8 = 15;
pub const POSTFIX: u8 = 16;
/// Optional chains, numbers and `new X` without arguments.
const CHAIN: u8 = 17;
pub const CALL: u8 = 18;
const MEMBER: u8 = 19;
pub const PRIMARY: u8 = 20;
/// A slot that always needs parentheses.
const ALWAYS: u8 = 21;

fn operator(op: &str) -> u8 {
    match op {
        _ if is_assignment(op) => ASSIGN,
        "??" => COALESCE,
        "||" => OR,
        "&&" => 5,
        "|" => BIT_OR,
        "^" => 7,
        "&" => 8,
        "==" | "!=" | "===" | "!==" => 9,
        "<<" | ">>" | ">>>" => 11,
        "+" | "-" => ADD,
        "*" | "/" | "%" => 13,
        "**" => EXPONENT,
        _ => RELATIONAL,
    }
}

/// How tightly a node binds, so a slot can decide on parentheses.
pub(crate) fn precedence<H: Host>(node: H::Node<'_>) -> u8 {
    match H::view(node) {
        View::Spread => 0,
        View::Function { arrow: true } => ASSIGN,
        View::Binary { op, .. } => operator(op),
        View::Unary { .. } => UNARY,
        View::Literal { numeric: true } => CHAIN,
        View::New { bare: true, .. } => CHAIN,
        View::New { .. } => CALL,
        View::Other(p) => p,
        _ if in_chain::<H>(node) => CHAIN,
        View::Call { .. } => CALL,
        View::Member { .. } | View::Index { .. } | View::NonNull(_) => MEMBER,
        _ => PRIMARY,
    }
}

/// Whether evaluating the node can short-circuit an optional chain.
pub(crate) fn in_chain<H: Host>(mut node: H::Node<'_>) -> bool {
    loop {
        let (next, optional) = match H::view(node) {
            View::Call {
                callee, optional, ..
            } => (callee, optional),
            View::Member {
                object, optional, ..
            }
            | View::Index {
                object, optional, ..
            } => (object, optional),
            View::NonNull(inner) => (inner, false),
            _ => return false,
        };
        if optional {
            return true;
        }
        node = next;
    }
}

/// One capture occurrence in pattern or template text.
#[derive(Debug, Clone)]
pub(crate) struct Hole {
    pub span: Span,
    pub name: String,
    /// `$$$name`
    pub rest: bool,
    /// A property name, where only an identifier fits.
    pub id: bool,
    /// The lowest precedence that fits without parentheses.
    pub min: u8,
}

/// An identifier the text means literally: a reference that an import can bind,
/// or a name written with doubled dollars.
#[derive(Debug, Clone)]
pub(crate) struct Word {
    pub span: Span,
    pub name: String,
    pub reference: bool,
    pub escaped: bool,
}

/// Parsed pattern or template text and its holes in source order.
#[derive(Debug)]
pub struct Shape {
    pub(crate) text: String,
    pub(crate) holes: Vec<Hole>,
    pub(crate) words: Vec<Word>,
    pub(crate) prec: u8,
    pub(crate) key: Option<Span>,
}

/// Counts the dollars before a name. None for other text.
fn dollars(text: &str) -> Option<(usize, &str)> {
    let name = text.trim_start_matches('$');
    let word = |c: char| c.is_ascii_alphanumeric() || c == '_';
    let valid = name.starts_with(|c| word(c) && !c.is_ascii_digit()) && name.chars().all(word);
    valid.then_some((text.len() - name.len(), name))
}

/// Splits `$name` and `$$$name`.
fn hole_name(text: &str) -> Option<(&str, bool)> {
    match dollars(text)? {
        (1, name) => Some((name, false)),
        (3, name) => Some((name, true)),
        _ => None,
    }
}

/// Reads `$$name` as the identifier `$name`, and `$$$$name` as `$$name`.
fn unescape(text: &str) -> &str {
    match dollars(text) {
        Some((n, _)) if n % 2 == 0 => &text[n / 2..],
        _ => text,
    }
}

fn hole_of<'a>(node: AstKind<'a>) -> Option<(&'a str, bool)> {
    match node {
        AstKind::IdentifierReference(x) => hole_name(x.name.as_str()),
        AstKind::IdentifierName(x) => hole_name(x.name.as_str()),
        _ => None,
    }
}

/// Parses text as one expression and passes it to `use_root`.
pub(crate) fn compile<T>(
    text: &str,
    use_root: impl FnOnce(AstKind<'_>, &str) -> Result<T, String>,
) -> Result<(Shape, T), String> {
    let arena = Allocator::default();
    // Parenthesized so that an object literal parses as an expression.
    let source = format!("({text}\n)");
    let parsed = Parser::new(&arena, &source, SourceType::ts())
        .with_config(oxc::parser::config::TokensParserConfig)
        .parse();
    let error = || format!("{text:?} is not a single expression");
    let ([Statement::ExpressionStatement(statement)], true) =
        (&parsed.program.body[..], parsed.diagnostics.is_empty())
    else {
        return Err(error());
    };
    let Expression::ParenthesizedExpression(outer) = &statement.expression else {
        return Err(error());
    };
    let root = AstKind::from_expression(&outer.expression);
    let mut shape = Shape {
        text: text.into(),
        holes: vec![],
        words: vec![],
        prec: precedence::<oxc_host::Oxc>(root),
        key: site::<oxc_host::Oxc>(root)
            .and_then(|site| site.key)
            .map(|k| Span {
                start: k.span().start as usize - 1,
                end: k.span().end as usize - 1,
            }),
    };
    shape.visit(root, 0);
    let mut declared = 0;
    for t in &parsed.tokens {
        match dollars(&source[t.start() as usize..t.end() as usize]) {
            Some((1 | 3, _)) => declared += 1,
            Some((n, _)) if n % 2 == 1 => {
                return Err(format!(
                    "{text:?} has {n} dollars before a name; use 1 or 3 for a capture and an even number for a literal"
                ));
            }
            _ => {}
        }
    }
    if declared != shape.holes.len()
        || (text.contains("${")
            && text
                .split("${")
                .skip(1)
                .any(|p| p.split('}').next().unwrap_or_default().contains('$')))
    {
        return Err(format!("{text:?} has a capture in an unsupported position"));
    }
    let mut words = Words(vec![]);
    words.visit_expression(&outer.expression);
    shape.words = words.0;
    let value = use_root(root, &source).map_err(|e| format!("{text:?}: {e}"))?;
    Ok((shape, value))
}

struct Words(Vec<Word>);

impl Words {
    fn add(&mut self, text: &str, span: oxc::span::Span, reference: bool) {
        let name = unescape(text);
        let escaped = name != text;
        if hole_name(text).is_none() && (reference || escaped) {
            self.0.push(Word {
                span: Span {
                    start: span.start as usize - 1,
                    end: span.end as usize - 1,
                },
                name: name.into(),
                reference,
                escaped,
            });
        }
    }
}

impl<'a> Visit<'a> for Words {
    fn visit_identifier_reference(&mut self, x: &IdentifierReference<'a>) {
        self.add(x.name.as_str(), x.span, true);
    }
    fn visit_identifier_name(&mut self, x: &IdentifierName<'a>) {
        self.add(x.name.as_str(), x.span, false);
    }
    fn visit_binding_identifier(&mut self, x: &BindingIdentifier<'a>) {
        self.add(x.name.as_str(), x.span, false);
    }
    fn visit_object_property(&mut self, x: &ObjectProperty<'a>) {
        if !x.shorthand {
            self.visit_property_key(&x.key);
        }
        self.visit_expression(&x.value);
    }
}

impl Shape {
    /// Adds the exports that names in the text stand for.
    pub(crate) fn bind(
        &self,
        old: &[Export],
        references: &[Export],
    ) -> Result<Arc<[Export]>, String> {
        let mut out = old.to_vec();
        for x in references {
            x.validate()?;
            if !self.words.iter().any(|w| w.reference && w.name == x.local) {
                return Err(format!(
                    "{:?} does not use the imported name {}",
                    self.text, x.local
                ));
            }
            out.retain(|o| o.local != x.local);
            out.push(x.clone());
        }
        Ok(out.into())
    }

    fn hole(&mut self, node: AstKind<'_>, min: u8, list: bool, id: bool) -> bool {
        match hole_of(node) {
            // An unsupported list capture is caught by the count in compile.
            Some((name, rest)) if list || !rest => {
                let s = node.span();
                self.holes.push(Hole {
                    span: Span {
                        start: s.start as usize - 1,
                        end: s.end as usize - 1,
                    },
                    name: name.into(),
                    rest,
                    id,
                    min,
                });
                true
            }
            _ => false,
        }
    }

    fn list(&mut self, nodes: Vec<AstKind<'_>>) {
        for n in nodes {
            if !self.hole(n, ASSIGN, true, false) {
                self.visit(n, ASSIGN);
            }
        }
    }

    /// Records holes with the precedence each surrounding slot needs.
    fn visit(&mut self, node: AstKind<'_>, min: u8) {
        use oxc_host::Oxc;
        if self.hole(node, min, false, false) {
            return;
        }
        let of = AstKind::from_expression;
        match Oxc::view(node) {
            View::Paren(inner) => self.visit(inner, 0),
            View::Member { object, key, .. } => {
                self.visit(object, CALL);
                self.hole(key, 0, false, true);
            }
            View::Index { object, index, .. } => {
                self.visit(object, CALL);
                self.visit(index, 0);
            }
            View::Call { callee, .. } => {
                self.visit(callee, CALL);
                self.list(Oxc::arguments(node));
            }
            View::New { callee, .. } => {
                self.visit(callee, PRIMARY);
                self.list(Oxc::arguments(node));
            }
            View::Binary { op, left, right } => {
                let (l, r) = match op {
                    _ if is_assignment(op) => (POSTFIX, ASSIGN),
                    "**" => (POSTFIX, EXPONENT),
                    "??" => (BIT_OR, BIT_OR), // cannot mix with || or &&
                    _ => (operator(op), operator(op) + 1),
                };
                self.visit(left, l);
                self.visit(right, r);
            }
            View::Unary { operand, .. } => self.visit(operand, UNARY),
            View::NonNull(inner) => self.visit(inner, CALL),
            _ => match node {
                AstKind::SpreadElement(x) => self.visit(of(&x.argument), ASSIGN),
                AstKind::ConditionalExpression(x) => {
                    self.visit(of(&x.test), COALESCE);
                    self.visit(of(&x.consequent), ASSIGN);
                    self.visit(of(&x.alternate), ASSIGN);
                }
                AstKind::ArrayExpression(x) => {
                    let element = |e| match e {
                        &ArrayExpressionElement::SpreadElement(ref x) => {
                            Some(AstKind::SpreadElement(x))
                        }
                        ArrayExpressionElement::Elision(_) => None,
                        e => Some(of(e.to_expression())),
                    };
                    self.list(x.elements.iter().filter_map(element).collect());
                }
                AstKind::ObjectExpression(x) => {
                    for p in &x.properties {
                        match p {
                            ObjectPropertyKind::SpreadProperty(x) => {
                                self.visit(of(&x.argument), ASSIGN)
                            }
                            ObjectPropertyKind::ObjectProperty(p) if !p.shorthand => {
                                if let PropertyKey::StaticIdentifier(key) = &p.key {
                                    self.hole(AstKind::IdentifierName(key), 0, false, true);
                                }
                                self.visit(of(&p.value), ASSIGN);
                            }
                            _ => {}
                        }
                    }
                }
                AstKind::ArrowFunctionExpression(x) => {
                    if let Some(body) = x.get_expression() {
                        self.visit(of(body), ALWAYS);
                    }
                }
                _ => {}
            },
        }
    }
}

/// An owned expression. Source parentheses are transparent.
#[derive(Debug)]
enum Tree {
    Capture(Option<String>),
    Ident(String),
    Str(String),
    Literal(String),
    Member {
        object: Box<Tree>,
        name: String,
        /// The name is itself a capture.
        capture: bool,
        optional: bool,
    },
    Index(Box<Tree>, Box<Tree>, bool),
    Call(Box<Tree>, Arguments, bool),
    New(Box<Tree>, Arguments),
    Binary(&'static str, Box<Tree>, Box<Tree>),
    Unary(&'static str, Box<Tree>),
}

#[derive(Debug)]
struct Arguments {
    include_type_arguments: bool,
    fixed: Vec<Tree>,
    rest: Option<String>,
}

fn arguments(nodes: Vec<AstKind<'_>>, source: &str) -> Result<Arguments, String> {
    let mut out = Arguments {
        include_type_arguments: false,
        fixed: vec![],
        rest: None,
    };
    for n in nodes {
        if out.rest.is_some() {
            return Err("a list capture must be the last argument".into());
        }
        match hole_of(n) {
            Some((name, true)) => out.rest = Some(name.into()),
            _ => out.fixed.push(tree(n, source)?),
        }
    }
    Ok(out)
}

fn tree(node: AstKind<'_>, source: &str) -> Result<Tree, String> {
    use oxc_host::Oxc;
    if let Some((name, _)) = hole_of(node) {
        return Ok(Tree::Capture((name != "_").then(|| name.into())));
    }
    let sub = |n| tree(n, source).map(Box::new);
    let node = strip::<Oxc>(node);
    let no_types = "type arguments are not supported in patterns";
    Ok(match Oxc::view(node) {
        View::Paren(_) => unreachable!(),
        View::Ident(name) => Tree::Ident(unescape(name).into()),
        View::Str(text) => Tree::Str(text.into()),
        View::Literal { .. } => Tree::Literal(node.span().source_text(source).into()),
        View::Member {
            object,
            name,
            private: false,
            optional,
            ..
        } => {
            let capture = hole_name(name);
            Tree::Member {
                object: sub(object)?,
                name: capture.map_or(unescape(name), |c| c.0).into(),
                capture: capture.is_some(),
                optional,
            }
        }
        View::Index {
            object,
            index,
            optional,
        } => Tree::Index(sub(object)?, sub(index)?, optional),
        View::Call { generic: true, .. } | View::New { generic: true, .. } => {
            return Err(no_types.into());
        }
        View::Call {
            callee, optional, ..
        } => Tree::Call(
            sub(callee)?,
            arguments(Oxc::arguments(node), source)?,
            optional,
        ),
        View::New { callee, .. } => {
            Tree::New(sub(callee)?, arguments(Oxc::arguments(node), source)?)
        }
        View::Binary { op, left, right } => Tree::Binary(op, sub(left)?, sub(right)?),
        View::Unary { op, operand } => Tree::Unary(op, sub(operand)?),
        _ => return Err("unsupported syntax in a pattern".into()),
    })
}

type Condition<H> = Box<dyn for<'m, 'a> Fn(&mut Match<'m, 'a, H>) -> bool + Send + Sync>;

/// A structural matcher for one host.
pub struct Pattern<H: Host> {
    pub(crate) shape: Arc<Shape>,
    pub(crate) op: Op,
    pub(crate) name: String,
    tree: Tree,
    conditions: Vec<Condition<H>>,
    /// The names that stand for exports instead of globals.
    imports: Arc<[Export]>,
    /// The name being called or written is an identifier, not a member.
    bare: bool,
}

impl<H: Host> Pattern<H> {
    /// Parses an expression with `$name` captures. `$_` matches without
    /// capturing. `$$$name` captures the remaining arguments of a call.
    pub fn new(text: &str) -> Result<Self, String> {
        let (shape, (tree, op, name, bare)) = compile(text, |root, source| {
            let site = site::<oxc_host::Oxc>(root)
                .ok_or("must be a call, new, assignment, binary or member expression")?;
            let name = if site.computed {
                site.name
            } else if hole_name(site.name).is_some() {
                ""
            } else {
                unescape(site.name)
            };
            Ok((
                tree(root, source)?,
                site.op,
                name.to_string(),
                site.receiver.is_none(),
            ))
        })?;
        for (i, h) in shape.holes.iter().enumerate() {
            if h.name != "_" && shape.holes[..i].iter().any(|o| o.name == h.name) {
                return Err(format!("{text:?} captures ${} twice", h.name));
            }
        }
        Ok(Pattern {
            shape: Arc::new(shape),
            op,
            name,
            tree,
            conditions: vec![],
            imports: Arc::new([]),
            bare,
        })
    }

    /// Also match calls and constructors with explicit type arguments at
    /// the pattern root. The type arguments are not captured.
    pub fn including_type_arguments(mut self) -> Self {
        if let Tree::Call(_, args, _) | Tree::New(_, args) = &mut self.tree {
            args.include_type_arguments = true;
        }
        self
    }

    /// Match references to the given exports under any local alias.
    pub fn import(mut self, references: &[Export]) -> Result<Self, String> {
        self.imports = self.shape.bind(&self.imports, references)?;
        if self.bare && self.imports.iter().any(|x| x.local == self.name) {
            self.name.clear(); // the source may use another local name
        }
        Ok(self)
    }

    pub fn captures(&self, name: &str) -> bool {
        name != "_" && self.shape.holes.iter().any(|h| h.name == name)
    }

    /// Adds a condition on every node of a capture. Panics on an undeclared
    /// name, so a typo surfaces when the rule is registered.
    pub fn filter(mut self, name: &str, predicate: crate::Predicate<H>) -> Self {
        assert!(self.captures(name), "no capture named {name}");
        let name = name.to_string();
        self.conditions.push(Box::new(move |m| {
            let nodes = m.nodes(&name).to_vec();
            nodes.into_iter().all(|n| predicate.test(m, n))
        }));
        self
    }

    /// Require positive evidence for a union of global types and module exports.
    pub fn assignable_to(self, name: &str, types: &[Export]) -> Self {
        self.filter(name, crate::assignable_to(types))
    }

    /// Compares the pattern with the root of `m` and, on success, replaces the
    /// captures of `m`. A failed attempt leaves the previous captures intact.
    pub fn matches<'a>(&self, m: &mut Match<'_, 'a, H>) -> bool {
        if m.site.op != self.op || !self.name.is_empty() && m.site.name != self.name {
            return false;
        }
        let previous = std::mem::take(&mut m.captures);
        let old_pattern = m.pattern.replace(self.shape.clone());
        let old_imports = m.imports.replace(self.imports.clone());
        if matches::<H>(&self.tree, m.site.root, &self.imports, m)
            && self.conditions.iter().all(|test| test(m))
        {
            return true;
        }
        m.captures = previous;
        m.pattern = old_pattern;
        m.imports = old_imports;
        false
    }
}

/// Optional calls must be explicit.
fn matches<'a, H: Host>(
    tree: &Tree,
    node: H::Node<'a>,
    imports: &[Export],
    m: &mut Match<'_, 'a, H>,
) -> bool {
    let bind = |m: &mut Match<'_, 'a, H>, name: &str, node| {
        if name != "_" {
            m.captures.push(Capture {
                name: name.into(),
                nodes: vec![node],
                rest: false,
            });
        }
        true
    };
    if let Tree::Capture(name) = tree {
        return !matches!(H::view(node), View::Spread)
            && bind(m, name.as_deref().unwrap_or("_"), node);
    }
    let node = strip::<H>(node);
    if let Tree::Ident(name) = tree
        && let Some(x) = imports.iter().find(|x| x.local == *name)
    {
        return m.refers(node, x);
    }
    match (tree, H::view(node)) {
        (Tree::Ident(a), View::Ident(b)) | (Tree::Str(a), View::Str(b)) => a == b,
        (Tree::Literal(a), View::Literal { .. }) => {
            let s = H::span(node, m.source);
            *a == m.source[s.start..s.end]
        }
        (
            Tree::Member {
                object: a,
                name,
                capture,
                optional,
            },
            View::Member {
                object: b,
                name: actual,
                key,
                private: false,
                optional: o,
            },
        ) => {
            *optional == o
                && (*capture || name == actual)
                && matches::<H>(a, b, imports, m)
                && (!capture || bind(m, name, key))
        }
        (
            Tree::Index(a, i, optional),
            View::Index {
                object,
                index,
                optional: o,
            },
        ) => {
            *optional == o
                && matches::<H>(a, object, imports, m)
                && matches::<H>(i, index, imports, m)
        }
        (
            Tree::Call(c, args, optional),
            View::Call {
                callee,
                optional: o,
                generic,
            },
        ) => {
            (!generic || args.include_type_arguments)
                && *optional == o
                && matches::<H>(c, callee, imports, m)
                && match_arguments::<H>(args, H::arguments(node), imports, m)
        }
        (
            Tree::New(c, args),
            View::New {
                callee, generic, ..
            },
        ) => {
            (!generic || args.include_type_arguments)
                && matches::<H>(c, callee, imports, m)
                && match_arguments::<H>(args, H::arguments(node), imports, m)
        }
        (Tree::Binary(a, l, r), View::Binary { op, left, right }) => {
            *a == op && matches::<H>(l, left, imports, m) && matches::<H>(r, right, imports, m)
        }
        (Tree::Unary(a, x), View::Unary { op, operand }) => {
            *a == op && matches::<H>(x, operand, imports, m)
        }
        _ => false,
    }
}

fn match_arguments<'a, H: Host>(
    want: &Arguments,
    got: Vec<H::Node<'a>>,
    imports: &[Export],
    m: &mut Match<'_, 'a, H>,
) -> bool {
    let n = want.fixed.len();
    if got.len() < n || want.rest.is_none() && got.len() != n {
        return false;
    }
    let mut pairs = want.fixed.iter().zip(&got);
    if !pairs.all(|(t, &node)| matches::<H>(t, node, imports, m)) {
        return false;
    }
    if let Some(name) = want.rest.as_deref().filter(|&name| name != "_") {
        m.captures.push(Capture {
            name: name.into(),
            nodes: got[n..].to_vec(),
            rest: true,
        });
    }
    true
}
