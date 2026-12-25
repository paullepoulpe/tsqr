//! Where names come from, and how a file uses them. Works without types.
use oxc::allocator::Allocator;
use oxc::ast::AstKind;
use oxc::ast::ast::{
    BindingIdentifier, IdentifierReference, ImportDeclaration, ImportDeclarationSpecifier,
    ImportOrExportKind, JSXElement, JSXFragment, ModuleExportName, Program, Statement,
    TSIndexSignatureName, TSModuleReference,
};
use oxc::ast_visit::{Visit, walk};
use oxc::parser::Parser;
use oxc::semantic::{SemanticBuilder, SymbolFlags};
use oxc::span::{GetSpan, SourceType};
use rustc_hash::{FxHashMap, FxHashSet};

/// Where a name comes from.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Binding {
    /// Declared by no code in the file.
    Free,
    /// Declared in the file.
    Local,
    /// `name` is `default` for a default import and `*` for a namespace.
    Imported { module: String, name: String },
}

#[derive(Debug)]
pub(crate) struct ImportName {
    pub start: usize,
    pub end: usize,
    pub name: String,
    pub local: String,
    pub type_only: bool,
}

/// One import declaration.
#[derive(Debug)]
pub(crate) struct Import {
    pub start: usize,
    pub end: usize,
    pub module: String,
    pub module_start: usize,
    pub clause: Option<usize>,
    pub braces: Option<(usize, usize)>,
    pub type_only: bool,
    pub attributes: bool,
    pub default: Option<ImportName>,
    pub namespace: Option<ImportName>,
    pub named: Vec<ImportName>,
}

/// How a file uses names by text, which tells when a name is certainly
/// available. `uses` leaves out an imported name when an inner declaration
/// hides it from every use, so it also tells when an import is unused.
#[derive(Default, Debug)]
pub(crate) struct Names {
    pub imports: Vec<Import>,
    pub uses: FxHashSet<String>,
    declarations: FxHashMap<String, usize>,
    pub jsx: bool,
    /// The end of the directives and the start of the first statement.
    pub prologue: usize,
    pub body: usize,
}

impl Names {
    pub fn declared(&self, name: &str) -> usize {
        self.declarations.get(name).copied().unwrap_or(0)
    }

    fn declare(&mut self, name: &str) {
        *self.declarations.entry(name.into()).or_default() += 1;
    }

    fn discount_hidden(&mut self, program: &Program<'_>) {
        let locals = |d: &Import| -> Vec<String> {
            let names = d.default.iter().chain(&d.namespace).chain(&d.named);
            names.map(|n| n.local.clone()).collect()
        };
        let mut hidden: Vec<String> = self.imports.iter().flat_map(locals).collect();
        hidden.retain(|n| self.declared(n) > 1 && self.uses.contains(n));
        if hidden.is_empty() {
            return;
        }
        let semantic = SemanticBuilder::new()
            .with_build_nodes(true)
            .build(program)
            .semantic;
        let scoping = semantic.scoping();
        let mut used = FxHashSet::default();
        for node in semantic.nodes().iter() {
            let AstKind::IdentifierReference(x) = node.kind() else {
                continue;
            };
            let reference = scoping.get_reference(x.reference_id());
            // A type may refer to an import that a variable of the same name
            // does not hide.
            let flags = reference.flags();
            let value = flags.is_value() && !flags.is_type() && !flags.is_value_as_type();
            let import = reference
                .symbol_id()
                .is_some_and(|s| scoping.symbol_flags(s).contains(SymbolFlags::Import));
            if !value || import {
                used.insert(x.name.as_str());
            }
        }
        for name in hidden.iter().filter(|n| !used.contains(n.as_str())) {
            self.uses.remove(name);
        }
    }
}

impl<'a> Visit<'a> for Names {
    fn visit_identifier_reference(&mut self, x: &IdentifierReference<'a>) {
        self.uses.insert(x.name.to_string());
    }
    fn visit_binding_identifier(&mut self, x: &BindingIdentifier<'a>) {
        self.declare(x.name.as_str());
    }
    fn visit_ts_index_signature_name(&mut self, x: &TSIndexSignatureName<'a>) {
        self.declare(x.name.as_str());
        walk::walk_ts_index_signature_name(self, x);
    }
    fn visit_jsx_element(&mut self, x: &JSXElement<'a>) {
        self.jsx = true;
        walk::walk_jsx_element(self, x);
    }
    fn visit_jsx_fragment(&mut self, x: &JSXFragment<'a>) {
        self.jsx = true;
        walk::walk_jsx_fragment(self, x);
    }
}

/// Whether the program has an import or export statement.
pub(crate) fn is_module(program: &Program<'_>) -> bool {
    program.body.iter().any(|s| match s {
        Statement::TSImportEqualsDeclaration(d) => {
            matches!(
                d.module_reference,
                TSModuleReference::ExternalModuleReference(_)
            )
        }
        Statement::TSNamespaceExportDeclaration(_) => false,
        s => s.is_module_declaration(),
    })
}

/// One name imported with a declaration.
pub(crate) struct Source<'a> {
    pub module: &'a str,
    /// As in [`Binding::Imported`].
    pub name: &'a str,
    pub local: &'a str,
}

/// The names a program imports with declarations.
pub(crate) fn sources<'a>(program: &'a Program<'a>) -> Vec<Source<'a>> {
    let mut out = vec![];
    for s in &program.body {
        match s {
            Statement::ImportDeclaration(d) => {
                let Some(module) = d.source.value.as_str() else {
                    continue;
                };
                for s in d.specifiers.iter().flatten() {
                    let (name, local) = match s {
                        ImportDeclarationSpecifier::ImportDefaultSpecifier(x) => {
                            ("default", &x.local)
                        }
                        ImportDeclarationSpecifier::ImportNamespaceSpecifier(x) => ("*", &x.local),
                        ImportDeclarationSpecifier::ImportSpecifier(x) => {
                            (export_name(&x.imported), &x.local)
                        }
                    };
                    let local = local.name.as_str();
                    out.push(Source {
                        module,
                        name,
                        local,
                    });
                }
            }
            Statement::TSImportEqualsDeclaration(d) => {
                if let TSModuleReference::ExternalModuleReference(m) = &d.module_reference
                    && let Some(module) = m.expression.value.as_str()
                {
                    let local = d.id.name.as_str();
                    out.push(Source {
                        module,
                        name: "*",
                        local,
                    });
                }
            }
            _ => {}
        }
    }
    out
}

pub(crate) fn export_name<'a>(name: &'a ModuleExportName<'a>) -> &'a str {
    match name {
        ModuleExportName::IdentifierName(x) => x.name.as_str(),
        ModuleExportName::IdentifierReference(x) => x.name.as_str(),
        ModuleExportName::StringLiteral(x) => x.value.as_str().unwrap_or_default(),
    }
}

/// Parses text and lists its imports and names. None on a syntax error.
pub(crate) fn survey(file: &str, text: &str) -> Option<Names> {
    let arena = Allocator::default();
    let parsed = Parser::new(&arena, text, SourceType::from_path(file).ok()?).parse();
    if !parsed.diagnostics.is_empty() {
        return None;
    }
    let program = &parsed.program;
    let mut names = Names {
        prologue: program.directives.last().map_or(0, |d| d.span.end as usize),
        body: program
            .body
            .first()
            .map_or(text.len(), |s| s.span().start as usize),
        ..Names::default()
    };
    for s in &program.body {
        if let Statement::ImportDeclaration(d) = s {
            names.imports.push(describe(text, d));
        }
    }
    names.visit_program(program);
    names.discount_hidden(program);
    Some(names)
}

fn describe(text: &str, d: &ImportDeclaration<'_>) -> Import {
    let is_type = |k: &ImportOrExportKind| *k == ImportOrExportKind::Type;
    let name =
        |node: AstKind<'_>, name: &str, local: &BindingIdentifier<'_>, type_only| ImportName {
            start: node.span().start as usize,
            end: node.span().end as usize,
            name: name.into(),
            local: local.name.to_string(),
            type_only,
        };
    let mut out = Import {
        start: d.span.start as usize,
        end: d.span.end as usize,
        module: d.source.value.as_str().unwrap_or_default().to_string(),
        module_start: d.source.span.start as usize,
        clause: None,
        braces: None,
        // `import type` and `import defer` change what the names mean.
        type_only: is_type(&d.import_kind) || d.phase.is_some(),
        attributes: d.with_clause.is_some(),
        default: None,
        namespace: None,
        named: vec![],
    };
    let Some(specifiers) = &d.specifiers else {
        return out;
    };
    for s in specifiers {
        match s {
            ImportDeclarationSpecifier::ImportDefaultSpecifier(x) => {
                out.default = Some(name(
                    AstKind::ImportDefaultSpecifier(x),
                    "default",
                    &x.local,
                    false,
                ));
            }
            ImportDeclarationSpecifier::ImportNamespaceSpecifier(x) => {
                out.namespace = Some(name(
                    AstKind::ImportNamespaceSpecifier(x),
                    "*",
                    &x.local,
                    false,
                ));
            }
            ImportDeclarationSpecifier::ImportSpecifier(x) => {
                let export = export_name(&x.imported);
                out.named.push(name(
                    AstKind::ImportSpecifier(x),
                    export,
                    &x.local,
                    is_type(&x.import_kind),
                ));
            }
        }
    }
    // Import clauses containing comments are never modified.
    let from = out.default.as_ref().map_or(out.start, |n| n.end);
    let to = out.named.first().map_or(out.module_start, |n| n.start);
    let brace =
        |start: usize, end: usize, c: char| text[start..end].find(c).map(|offset| start + offset);
    if out.namespace.is_none()
        && let Some(open) = brace(from, to, '{')
    {
        let after = out.named.last().map_or(open + 1, |n| n.end);
        out.braces = brace(after, out.module_start, '}').map(|close| (open, close));
    }
    let first = out
        .default
        .as_ref()
        .or(out.namespace.as_ref())
        .map(|n| n.start);
    out.clause = first.or(out.braces.map(|b| b.0));
    out
}
