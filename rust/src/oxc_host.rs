//! Syntax-only host over Oxc.
use crate::names::{Binding, export_name, is_module, sources};
use crate::{Engine, Evidence, File, Host, Outcome, Span, View, finish, pattern};
use oxc::allocator::Allocator;
use oxc::ast::AstKind;
use oxc::ast::ast::{
    Argument, AssignmentTarget, ChainElement, ChainExpression, Expression, Program,
    TSModuleReference,
};
use oxc::ast_visit::Visit;
use oxc::parser::Parser;
use oxc::semantic::{Semantic, SemanticBuilder, SymbolFlags, SymbolId};
use oxc::span::{GetSpan, SourceType};

pub struct Oxc;

fn target<'a>(node: &'a AssignmentTarget<'a>) -> AstKind<'a> {
    match node {
        AssignmentTarget::AssignmentTargetIdentifier(x) => AstKind::IdentifierReference(x),
        AssignmentTarget::ComputedMemberExpression(x) => AstKind::ComputedMemberExpression(x),
        AssignmentTarget::StaticMemberExpression(x) => AstKind::StaticMemberExpression(x),
        AssignmentTarget::PrivateFieldExpression(x) => AstKind::PrivateFieldExpression(x),
        AssignmentTarget::TSNonNullExpression(x) => AstKind::TSNonNullExpression(x),
        AssignmentTarget::TSAsExpression(x) => AstKind::TSAsExpression(x),
        AssignmentTarget::TSSatisfiesExpression(x) => AstKind::TSSatisfiesExpression(x),
        AssignmentTarget::TSTypeAssertion(x) => AstKind::TSTypeAssertion(x),
        AssignmentTarget::ArrayAssignmentTarget(x) => AstKind::ArrayAssignmentTarget(x),
        AssignmentTarget::ObjectAssignmentTarget(x) => AstKind::ObjectAssignmentTarget(x),
    }
}

fn unwrap_chain<'a>(node: &'a ChainExpression<'a>) -> AstKind<'a> {
    match &node.expression {
        ChainElement::CallExpression(x) => AstKind::CallExpression(x),
        ChainElement::TSNonNullExpression(x) => AstKind::TSNonNullExpression(x),
        ChainElement::ComputedMemberExpression(x) => AstKind::ComputedMemberExpression(x),
        ChainElement::StaticMemberExpression(x) => AstKind::StaticMemberExpression(x),
        ChainElement::PrivateFieldExpression(x) => AstKind::PrivateFieldExpression(x),
    }
}

impl Host for Oxc {
    type Node<'a> = AstKind<'a>;
    type Context<'a> = Context<'a>;

    fn view<'a>(node: Self::Node<'a>) -> View<'a, Self::Node<'a>> {
        let of = AstKind::from_expression;
        // Text with lone surrogates has no UTF-8 form and never matches.
        let text = |t: Option<&'a str>| t.map_or(View::Other(pattern::PRIMARY), View::Str);
        match node {
            AstKind::IdentifierReference(x) => View::Ident(x.name.as_str()),
            AstKind::IdentifierName(x) => View::Ident(x.name.as_str()),
            AstKind::StringLiteral(x) => text(x.value.as_str()),
            AstKind::TemplateLiteral(x) => {
                match (
                    x.expressions.is_empty(),
                    x.quasis.first().map(|q| &q.value.cooked),
                ) {
                    (true, Some(Some(x))) => text(x.as_str()),
                    _ => View::Other(pattern::PRIMARY),
                }
            }
            AstKind::NumericLiteral(_) => View::Literal { numeric: true },
            AstKind::BigIntLiteral(_)
            | AstKind::RegExpLiteral(_)
            | AstKind::BooleanLiteral(_)
            | AstKind::NullLiteral(_)
            | AstKind::ThisExpression(_)
            | AstKind::Super(_) => View::Literal { numeric: false },
            AstKind::StaticMemberExpression(x) => View::Member {
                object: of(&x.object),
                name: x.property.name.as_str(),
                key: AstKind::IdentifierName(&x.property),
                private: false,
                optional: x.optional,
            },
            AstKind::PrivateFieldExpression(x) => View::Member {
                object: of(&x.object),
                name: x.field.name.as_str(),
                key: AstKind::PrivateIdentifier(&x.field),
                private: true,
                optional: x.optional,
            },
            AstKind::ComputedMemberExpression(x) => View::Index {
                object: of(&x.object),
                index: of(&x.expression),
                optional: x.optional,
            },
            AstKind::CallExpression(x) => View::Call {
                callee: of(&x.callee),
                optional: x.optional,
                generic: x.type_arguments.is_some(),
            },
            AstKind::NewExpression(x) => View::New {
                callee: of(&x.callee),
                generic: x.type_arguments.is_some(),
                // Only a constructor without parentheses ends with its callee.
                bare: x.arguments.is_empty()
                    && x.span.end
                        == x.type_arguments
                            .as_ref()
                            .map_or(x.callee.span().end, |t| t.span.end),
            },
            AstKind::AssignmentExpression(x) => View::Binary {
                op: x.operator.as_str(),
                left: target(&x.left),
                right: of(&x.right),
            },
            AstKind::BinaryExpression(x) => View::Binary {
                op: x.operator.as_str(),
                left: of(&x.left),
                right: of(&x.right),
            },
            AstKind::LogicalExpression(x) => View::Binary {
                op: x.operator.as_str(),
                left: of(&x.left),
                right: of(&x.right),
            },
            AstKind::UnaryExpression(x) => View::Unary {
                op: x.operator.as_str(),
                operand: of(&x.argument),
            },
            AstKind::AwaitExpression(x) => View::Unary {
                op: "await",
                operand: of(&x.argument),
            },
            AstKind::ParenthesizedExpression(x) => View::Paren(of(&x.expression)),
            AstKind::ChainExpression(x) => Self::view(unwrap_chain(x)),
            AstKind::TSNonNullExpression(x) => View::NonNull(of(&x.expression)),
            AstKind::SpreadElement(_) => View::Spread,
            AstKind::Function(_) => View::Function { arrow: false },
            AstKind::ArrowFunctionExpression(_) => View::Function { arrow: true },
            AstKind::SequenceExpression(_) => View::Other(0),
            AstKind::YieldExpression(_) => View::Other(pattern::ASSIGN),
            AstKind::ConditionalExpression(_) => View::Other(pattern::CONDITIONAL),
            AstKind::TSAsExpression(_)
            | AstKind::TSSatisfiesExpression(_)
            | AstKind::PrivateInExpression(_) => View::Other(pattern::RELATIONAL),
            AstKind::TSTypeAssertion(_) => View::Other(pattern::UNARY),
            AstKind::UpdateExpression(x) if x.prefix => View::Other(pattern::UNARY),
            AstKind::UpdateExpression(_) => View::Other(pattern::POSTFIX),
            AstKind::TaggedTemplateExpression(_) => View::Other(pattern::CALL),
            _ => View::Other(pattern::PRIMARY),
        }
    }

    fn uncast<'a>(mut node: Self::Node<'a>) -> Self::Node<'a> {
        loop {
            node = AstKind::from_expression(match node {
                AstKind::ParenthesizedExpression(x) => &x.expression,
                AstKind::TSAsExpression(x) => &x.expression,
                AstKind::TSSatisfiesExpression(x) => &x.expression,
                AstKind::TSNonNullExpression(x) => &x.expression,
                AstKind::TSTypeAssertion(x) => &x.expression,
                _ => return node,
            });
        }
    }

    fn arguments<'a>(node: Self::Node<'a>) -> Vec<Self::Node<'a>> {
        let arguments = match node {
            AstKind::CallExpression(x) => &x.arguments,
            AstKind::NewExpression(x) => &x.arguments,
            AstKind::ChainExpression(x) => return Self::arguments(unwrap_chain(x)),
            _ => return vec![],
        };
        let of = |a: &'a Argument<'a>| match a {
            Argument::SpreadElement(x) => AstKind::SpreadElement(x),
            _ => AstKind::from_expression(a.to_expression()),
        };
        arguments.iter().map(of).collect()
    }

    fn span(node: AstKind<'_>, _: &str) -> Span {
        let s = node.span();
        Span {
            start: s.start as usize,
            end: s.end as usize,
        }
    }

    fn relation<'a, 'b>(
        _: &mut Context<'a>,
        _: AstKind<'a>,
        _: impl Iterator<Item = (&'b str, &'b str)>,
    ) -> Evidence {
        Evidence::Unknown
    }

    fn stringy<'a>(_: &mut Context<'a>, _: AstKind<'a>) -> Evidence {
        Evidence::Unknown
    }

    fn lookup<'a>(cx: &mut Context<'a>, at: AstKind<'a>, name: &str) -> Binding {
        let semantic = cx.semantic.get_or_insert_with(|| {
            SemanticBuilder::new()
                .with_build_nodes(true)
                .build(cx.program)
                .semantic
        });
        let scoping = semantic.scoping();
        let AstKind::IdentifierReference(at) = at else {
            return Binding::Local;
        };
        let mut scope = scoping.get_reference(at.reference_id()).scope_id();
        loop {
            if let Some(symbol) = scoping.get_binding(scope, name.into())
                && let flags = scoping.symbol_flags(symbol)
                && flags
                    .intersects(SymbolFlags::Value | SymbolFlags::Import | SymbolFlags::TypeImport)
            {
                // A `declare` statement describes a global.
                return match flags.contains(SymbolFlags::Ambient) {
                    true => Binding::Free,
                    false => imported(semantic, symbol).unwrap_or(Binding::Local),
                };
            }
            match scoping.scope_parent_id(scope) {
                Some(parent) => scope = parent,
                None => return Binding::Free,
            }
        }
    }

    fn declares(_: &mut Context<'_>, _: &str) -> bool {
        false
    }

    fn consumed<'a>(cx: &Context<'a>, node: AstKind<'a>) -> bool {
        node.span() != cx.statement
    }
}

fn imported(semantic: &Semantic<'_>, symbol: SymbolId) -> Option<Binding> {
    let nodes = semantic.nodes();
    let id = semantic.scoping().symbol_declaration(symbol);
    let name = match nodes.kind(id) {
        AstKind::ImportSpecifier(x) => export_name(&x.imported).into(),
        AstKind::ImportDefaultSpecifier(_) => "default".into(),
        AstKind::ImportNamespaceSpecifier(_) => "*".into(),
        AstKind::TSImportEqualsDeclaration(d) => match &d.module_reference {
            TSModuleReference::ExternalModuleReference(m) => {
                let module = m.expression.value.as_str()?.to_string();
                return Some(Binding::Imported {
                    module,
                    name: "*".into(),
                });
            }
            _ => return None,
        },
        _ => return None,
    };
    let AstKind::ImportDeclaration(d) = nodes.parent_kind(id) else {
        return None;
    };
    let module = d.source.value.as_str()?.to_string();
    Some(Binding::Imported { module, name })
}

/// Bindings are resolved once a rule asks for one.
pub struct Context<'a> {
    program: &'a Program<'a>,
    semantic: Option<Semantic<'a>>,
    /// The expression of the statement last entered.
    statement: oxc::span::Span,
}

struct Visitor<'e, 'a> {
    engine: &'e Engine<Oxc>,
    file: File<'a>,
    context: Context<'a>,
    out: Outcome,
}

impl<'a> Visit<'a> for Visitor<'_, 'a> {
    #[inline]
    fn enter_node(&mut self, kind: AstKind<'a>) {
        // A chain is visited through the call or member it wraps.
        match kind {
            AstKind::CallExpression(_)
            | AstKind::NewExpression(_)
            | AstKind::AssignmentExpression(_)
            | AstKind::BinaryExpression(_)
            | AstKind::LogicalExpression(_)
            | AstKind::StaticMemberExpression(_)
            | AstKind::ComputedMemberExpression(_)
            | AstKind::PrivateFieldExpression(_) => {
                self.engine
                    .visit(kind, &self.file, &mut self.context, &mut self.out);
            }
            AstKind::ExpressionStatement(s) => {
                let mut e = &s.expression;
                while let Expression::ParenthesizedExpression(inner) = e {
                    e = &inner.expression;
                }
                self.context.statement = e.span();
            }
            _ => {}
        }
    }
}

/// Parses and scans one file. A file with syntax errors is an error.
pub fn scan(engine: &Engine<Oxc>, file: &str, source: &str) -> Result<Outcome, String> {
    let arena = Allocator::default();
    let kind = SourceType::from_path(file).map_err(|e| e.to_string())?;
    let parsed = Parser::new(&arena, source, kind).parse();
    if !parsed.diagnostics.is_empty() {
        return Err(format!("syntax error: {}", parsed.diagnostics[0]));
    }
    let program = &parsed.program;
    let mut visitor = Visitor {
        engine,
        file: File {
            path: file.into(),
            source,
            module: is_module(program),
            imports: sources(program),
        },
        context: Context {
            program,
            semantic: None,
            statement: oxc::span::Span::default(),
        },
        out: Outcome::default(),
    };
    visitor.visit_program(program);
    Ok(finish(visitor.out))
}

pub fn parses(file: &str, source: &str) -> bool {
    crate::names::survey(file, source).is_some()
}
