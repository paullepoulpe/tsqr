//! Type-aware host over tsrs, the Rust port of the TypeScript compiler.
use crate::names::Source;
use crate::*;
use rustc_hash::{FxHashMap, FxHashSet};
use std::sync::Arc;
use std::sync::OnceLock;
use tsrs_ast::{Kind as K, Node, NodeFlags, SourceFile, Symbol, SymbolFlags};
use tsrs_checker::{Checker, ObjectFlags, Type, TypeFlags as F};
use tsrs_compiler::{Program, ProgramOptions, new_compiler_host, new_program};
use tsrs_core::{CompilerOptions, P};
use tsrs_tsoptions::{ParseConfigHost, get_parsed_command_line_of_config_file, parse_command_line};
use tsrs_vfs::{FS, bundled, osvfs};

pub struct Tsrs;

impl Host for Tsrs {
    type Node<'a> = P<Node>;
    type Context<'a> = Context<'a>;

    fn view<'a>(n: Self::Node<'a>) -> View<'a, Self::Node<'a>> {
        let unary = |op, operand| View::Unary { op, operand };
        match n.kind() {
            K::Identifier => View::Ident(n.text()),
            K::StringLiteral | K::NoSubstitutionTemplateLiteral => View::Str(n.text()),
            K::NumericLiteral => View::Literal { numeric: true },
            K::BigIntLiteral
            | K::RegularExpressionLiteral
            | K::TrueKeyword
            | K::FalseKeyword
            | K::NullKeyword
            | K::ThisKeyword
            | K::SuperKeyword => View::Literal { numeric: false },
            K::PropertyAccessExpression => {
                let v = n.as_property_access_expression();
                View::Member {
                    object: v.expression,
                    name: v.name.text(),
                    key: v.name,
                    private: v.name.kind() != K::Identifier,
                    optional: v.question_dot_token().is_some(),
                }
            }
            K::ElementAccessExpression => {
                let v = n.as_element_access_expression();
                View::Index {
                    object: v.expression,
                    index: v.argument_expression,
                    optional: v.question_dot_token().is_some(),
                }
            }
            K::CallExpression => {
                let v = n.as_call_expression();
                View::Call {
                    callee: v.expression,
                    optional: v.question_dot_token().is_some(),
                    generic: v.type_arguments().is_some(),
                }
            }
            K::NewExpression => {
                let v = n.as_new_expression();
                View::New {
                    callee: v.expression,
                    generic: v.type_arguments().is_some(),
                    bare: v.arguments.is_none(),
                }
            }
            K::BinaryExpression => {
                let v = n.as_binary_expression();
                match v.operator_token.kind() {
                    K::CommaToken => View::Other(0),
                    op => View::Binary {
                        op: tsrs_scanner::token_to_string(op),
                        left: v.left,
                        right: v.right.get(),
                    },
                }
            }
            K::PrefixUnaryExpression => {
                let v = n.as_prefix_unary_expression();
                match v.operator {
                    K::PlusPlusToken | K::MinusMinusToken => View::Other(pattern::UNARY),
                    op => unary(tsrs_scanner::token_to_string(op), v.operand),
                }
            }
            K::TypeOfExpression => unary("typeof", n.expression().unwrap()),
            K::VoidExpression => unary("void", n.expression().unwrap()),
            K::DeleteExpression => unary("delete", n.expression().unwrap()),
            K::AwaitExpression => unary("await", n.expression().unwrap()),
            K::ParenthesizedExpression => {
                View::Paren(n.as_parenthesized_expression().expression.get())
            }
            K::NonNullExpression => View::NonNull(n.as_non_null_expression().expression()),
            K::SpreadElement => View::Spread,
            K::ArrowFunction => View::Function { arrow: true },
            K::FunctionExpression => View::Function { arrow: false },
            K::YieldExpression => View::Other(pattern::ASSIGN),
            K::ConditionalExpression => View::Other(pattern::CONDITIONAL),
            K::AsExpression | K::SatisfiesExpression => View::Other(pattern::RELATIONAL),
            K::TypeAssertionExpression => View::Other(pattern::UNARY),
            K::PostfixUnaryExpression => View::Other(pattern::POSTFIX),
            K::TaggedTemplateExpression => View::Other(pattern::CALL),
            _ => View::Other(pattern::PRIMARY),
        }
    }

    fn uncast<'a>(mut n: Self::Node<'a>) -> Self::Node<'a> {
        while matches!(
            n.kind(),
            K::ParenthesizedExpression
                | K::AsExpression
                | K::SatisfiesExpression
                | K::NonNullExpression
                | K::TypeAssertionExpression
        ) {
            n = n.expression().unwrap();
        }
        n
    }

    fn arguments<'a>(n: Self::Node<'a>) -> Vec<Self::Node<'a>> {
        match n.kind() {
            K::CallExpression => n.as_call_expression().arguments.nodes().to_vec(),
            K::NewExpression => match n.as_new_expression().arguments {
                Some(list) => list.nodes().to_vec(),
                None => vec![],
            },
            _ => vec![],
        }
    }

    fn span(n: P<Node>, source: &str) -> Span {
        let offset = |p: tsrs_core::TextPos| p.expect_source("a parsed node has a position");
        Span {
            start: tsrs_scanner::skip_trivia(source, offset(n.pos())) as usize,
            end: offset(n.end()) as usize,
        }
    }

    fn relation<'a, 'b>(
        cx: &mut Context<'a>,
        n: P<Node>,
        names: impl Iterator<Item = (&'b str, &'b str)>,
    ) -> Evidence {
        let targets: Vec<_> = names
            .flat_map(|(module, name)| cx.named(module, name))
            .collect();
        if targets.is_empty() {
            return Evidence::Unknown;
        }
        let c = &mut *cx.checker;
        let t = c.get_type_at_location(n);
        let parts = members(&t);
        let (mut yes, mut total, mut unknown, mut broad) = (0, 0, false, false);
        for &part in parts {
            if part.flags().intersects(F::Undefined | F::Null) && parts.len() > 1 {
                continue; // a nullish receiver cannot reach the operation
            }
            total += 1;
            if part.flags().intersects(F::Any | F::Unknown | F::Never) {
                unknown = true;
                continue;
            }
            for &target in &targets {
                if fits(c, part, target) {
                    yes += 1;
                    break;
                }
                broad = broad || c.is_type_assignable_to_exported(target, part);
            }
        }
        summarize(total, yes, unknown, broad)
    }

    fn stringy<'a>(cx: &mut Context<'a>, n: P<Node>) -> Evidence {
        let t = cx.checker.get_type_at_location(n);
        let parts = members(&t);
        let (mut yes, mut unknown) = (0, false);
        for part in parts {
            if part.flags().intersects(F::Any | F::Unknown | F::Never) {
                unknown = true;
            } else if part.flags().intersects(F::StringLike) {
                yes += 1;
            }
        }
        summarize(parts.len(), yes, unknown, false)
    }

    fn lookup<'a>(cx: &mut Context<'a>, at: P<Node>, name: &str) -> Binding {
        let meaning = SymbolFlags::Value | SymbolFlags::Alias;
        let file = cx.file.as_node();
        let mut symbol = cx
            .checker
            .resolve_name_exported(name, Some(at), meaning, true);
        if symbol.is_none() && tsrs_ast::is_global_source_file(file) {
            let top = file.locals().and_then(|t| t.lookup(name));
            symbol = top.filter(|s| s.flags().intersects(meaning));
        }
        let Some(symbol) = symbol else {
            return Binding::Free;
        };
        let declarations = symbol.declarations();
        // A `declare` statement describes a global.
        let ambient = |d: &P<Node>| d.flags().contains(NodeFlags::Ambient);
        if !declarations.is_empty() && declarations.iter().all(ambient) {
            return Binding::Free;
        }
        declarations
            .iter()
            .find_map(|&d| imported(d))
            .unwrap_or(Binding::Local)
    }

    fn declares(cx: &mut Context<'_>, name: &str) -> bool {
        cx.checker
            .resolve_name_exported(name, None, SymbolFlags::Value, false)
            .is_some()
    }

    fn consumed<'a>(_: &Context<'a>, n: P<Node>) -> bool {
        let mut parent = n.parent();
        while let Some(p) = parent
            && p.kind() == K::ParenthesizedExpression
        {
            parent = p.parent();
        }
        parent.is_none_or(|p| p.kind() != K::ExpressionStatement)
    }
}

fn imported(d: P<Node>) -> Option<Binding> {
    let name = match d.kind() {
        K::ImportSpecifier => d.property_name().or(d.name())?.text().to_string(),
        K::ImportClause => "default".into(),
        K::NamespaceImport => "*".into(),
        K::ImportEqualsDeclaration => {
            let m = d.as_import_equals_declaration().module_reference;
            if m.kind() != K::ExternalModuleReference {
                return None;
            }
            let module = m.expression()?.text().to_string();
            return Some(Binding::Imported {
                module,
                name: "*".into(),
            });
        }
        _ => return None,
    };
    let import = tsrs_ast::find_ancestor_kind(d, K::ImportDeclaration)?;
    let module = import.module_specifier()?.text().to_string();
    Some(Binding::Imported { module, name })
}

/// Every file each specifier resolves to in the program, once a rule names a
/// type by its module.
#[derive(Default)]
struct Modules(OnceLock<FxHashMap<&'static str, Vec<P<SourceFile>>>>);

impl Modules {
    fn get(&self, program: &Program, name: &str) -> &[P<SourceFile>] {
        let index = self.0.get_or_init(|| {
            let mut seen = FxHashSet::default();
            let mut index: FxHashMap<_, Vec<_>> = FxHashMap::default();
            for (key, m) in program.get_resolved_modules().values().flatten() {
                if m.is_resolved()
                    && seen.insert((key.name(), m.resolved_file_name))
                    && let Some(f) = program.get_source_file(m.resolved_file_name)
                {
                    index.entry(key.name()).or_default().push(f);
                }
            }
            index
        });
        index.get(name).map_or(&[], Vec::as_slice)
    }
}

/// A checker, and the program and file it is working on.
pub struct Context<'a> {
    pub checker: &'a mut Checker,
    file: P<SourceFile>,
    program: &'a Program,
    modules: &'a Modules,
    types: FxHashMap<String, FxHashMap<String, Vec<P<Type>>>>,
}

impl Context<'_> {
    fn named(&mut self, module: &str, name: &str) -> Vec<P<Type>> {
        if let Some(found) = self.types.get(module).and_then(|types| types.get(name)) {
            return found.clone();
        }
        let mut symbols = vec![];
        if module.is_empty() {
            symbols.extend(self.checker.resolve_name_exported(
                name,
                None,
                SymbolFlags::Type,
                false,
            ));
        } else {
            for m in self.module(module) {
                let c = &mut *self.checker;
                let mut s = c.try_get_member_in_module_exports(name, m);
                if s.is_none() && name == "default" {
                    s = c.try_get_member_in_module_exports("export=", m);
                }
                symbols.extend(s);
            }
        }
        let mut out = vec![];
        for s in symbols {
            let s = self.checker.skip_alias(s);
            if s.flags().intersects(SymbolFlags::Type) {
                out.push(self.checker.get_declared_type_of_symbol_exported(s));
            }
        }
        self.types
            .entry(module.into())
            .or_default()
            .insert(name.into(), out.clone());
        out
    }

    fn module(&mut self, name: &str) -> Vec<P<Symbol>> {
        let mut out = vec![];
        let at;
        let files = if name.starts_with('/') {
            at = file_at(self.program, name);
            at.as_slice()
        } else {
            out.extend(self.checker.try_find_ambient_module_exported(name));
            self.modules.get(self.program, name)
        };
        for f in files {
            if let Some(s) = f.as_node().symbol() {
                out.push(self.checker.get_merged_symbol_exported(s));
            }
        }
        out
    }
}

fn file_at(program: &Program, name: &str) -> Option<P<SourceFile>> {
    let stem = match name.rsplit_once('.') {
        Some((stem, e)) if !e.contains('/') => stem,
        _ => name,
    };
    let mut candidates = vec![name.to_string()];
    for base in [name, stem] {
        candidates.extend([".ts", ".tsx", ".d.ts"].map(|e| format!("{base}{e}")));
    }
    candidates.extend(["/index.ts", "/index.d.ts"].map(|e| format!("{name}{e}")));
    candidates.iter().find_map(|c| program.get_source_file(c))
}

/// Whether a type is assignable to the target. A generic target such as
/// `Promise` has no arguments to compare, so any instance or subclass fits.
fn fits(c: &mut Checker, t: P<Type>, target: P<Type>) -> bool {
    if c.is_type_assignable_to_exported(t, target) {
        return true;
    }
    if !target
        .object_flags()
        .intersects(ObjectFlags::ClassOrInterface)
        || target.as_interface_type().type_parameters().is_empty()
    {
        return false;
    }
    let apparent = c.get_apparent_type_exported(t);
    derives(c, apparent, target.symbol(), 0)
}

fn derives(c: &mut Checker, t: P<Type>, from: Option<P<Symbol>>, depth: usize) -> bool {
    if t.flags().intersects(F::Intersection) {
        return t.types().iter().any(|&part| derives(c, part, from, depth));
    }
    if !t.flags().intersects(F::Object) || depth > 50 {
        return false;
    }
    if t.symbol() == from {
        return true;
    }
    let class = if t.object_flags().intersects(ObjectFlags::Reference) {
        t.target().unwrap()
    } else {
        t
    };
    class
        .object_flags()
        .intersects(ObjectFlags::ClassOrInterface)
        && c.get_base_types_exported(class)
            .iter()
            .any(|&base| derives(c, base, from, depth + 1))
}

fn members(t: &P<Type>) -> &[P<Type>] {
    if t.flags().contains(F::Union) {
        t.types()
    } else {
        std::slice::from_ref(t)
    }
}

fn summarize(total: usize, yes: usize, unknown: bool, broad: bool) -> Evidence {
    match () {
        _ if yes == total => Evidence::Typed,
        _ if yes > 0 => Evidence::Partial,
        _ if unknown => Evidence::Unknown,
        _ if broad => Evidence::Broad,
        _ => Evidence::Unrelated,
    }
}

struct ConfigHost {
    fs: Arc<dyn FS>,
    cwd: String,
}

impl ParseConfigHost for ConfigHost {
    fn fs(&self) -> &dyn FS {
        &*self.fs
    }
    fn get_current_directory(&self) -> &str {
        &self.cwd
    }
}

/// Builds a program from a tsconfig file, or from files with browser defaults.
pub fn open(
    project: Option<&str>,
    files: &[String],
    checkers: usize,
) -> Result<&'static Program, String> {
    let cwd = std::env::current_dir().map_err(|e| e.to_string())?;
    let cwd = cwd.to_string_lossy().into_owned();
    let fs: Arc<dyn FS> = Arc::new(bundled::wrap_fs(osvfs::fs()));
    let sys = ConfigHost {
        fs: fs.clone(),
        cwd: cwd.clone(),
    };
    let config = if let Some(project) = project {
        let overrides = CompilerOptions {
            checkers: Some(checkers as i64),
            ..Default::default()
        };
        let (config, errors) =
            get_parsed_command_line_of_config_file(project, Some(&overrides), None, &sys, None);
        config.ok_or_else(|| format!("cannot read {project}: {} errors", errors.len()))?
    } else {
        let count = checkers.to_string();
        let flags = [
            "--target",
            "es2022",
            "--allowJs",
            "--strict",
            "--checkers",
            &count,
        ];
        let mut args: Vec<String> = flags.into_iter().map(String::from).collect();
        args.extend_from_slice(files);
        parse_command_line(&args, &sys)
    };
    let host = new_compiler_host(&cwd, fs, &bundled::lib_path(), None, None, None);
    new_program(
        &tsrs_compiler::Context::background(),
        ProgramOptions::new(P::new(config), host),
    )
    .map_err(|_| "cannot build the program".into())
}

/// The project's own code, without libraries and declarations.
pub fn source_files(program: &Program) -> Vec<String> {
    let own = |f: &&P<tsrs_ast::SourceFile>| {
        let name = f.file_name();
        !f.is_declaration_file.get()
            && !name.ends_with(".json")
            && !name.contains("/node_modules/")
            && !program.is_source_file_from_external_library(**f)
    };
    let files = program.get_source_files().iter().filter(own);
    files.map(|f| f.file_name().to_string()).collect()
}

/// Scans files, one thread per checker, and passes on each result.
pub fn scan(
    engine: &Engine<Tsrs>,
    program: &Program,
    files: &[String],
    done: impl Fn(usize, &'static str, Result<Outcome, String>) + Sync,
) {
    let found: Vec<_> = files
        .iter()
        .enumerate()
        .filter_map(|(i, name)| Some((i, program.get_source_file(name)?)))
        .collect();
    let list: Vec<_> = found.iter().map(|(_, f)| *f).collect();
    let modules = Modules::default();
    program.for_each_checker_group(
        &tsrs_compiler::Context::background(),
        &list,
        |checker, i, file| {
            let mut context = Context {
                checker,
                file,
                program,
                modules: &modules,
                types: FxHashMap::default(),
            };
            done(found[i].0, file.text(), scan_file(engine, &mut context));
        },
    );
}

fn scan_file(engine: &Engine<Tsrs>, context: &mut Context<'_>) -> Result<Outcome, String> {
    let f = context.file;
    if !f.diagnostics().is_empty() {
        return Err("syntax error".into());
    }
    let (mut module, mut imports) = (false, vec![]);
    for s in f.statements.nodes() {
        match s.kind() {
            K::ImportDeclaration => {
                module = true;
                names_of(*s, &mut imports);
            }
            K::ImportEqualsDeclaration => {
                let m = s.as_import_equals_declaration().module_reference;
                if m.kind() == K::ExternalModuleReference {
                    module = true;
                    imports.extend(source(m.expression(), "*", s.name()));
                }
            }
            K::ExportDeclaration | K::ExportAssignment => module = true,
            _ => module |= tsrs_ast::has_syntactic_modifier(*s, tsrs_ast::ModifierFlags::Export),
        }
    }
    let file = File {
        path: f.file_name().to_string(),
        source: f.text(),
        module,
        imports,
    };
    let mut out = Outcome::default();
    walk(engine, f.as_node(), &file, context, &mut out);
    Ok(finish(out))
}

fn source(
    module: Option<P<Node>>,
    name: &'static str,
    local: Option<P<Node>>,
) -> Option<Source<'static>> {
    Some(Source {
        module: module?.text(),
        name,
        local: local?.text(),
    })
}

fn names_of(d: P<Node>, out: &mut Vec<Source<'static>>) {
    let Some(clause) = d.as_import_declaration().import_clause() else {
        return;
    };
    let module = d.module_specifier();
    out.extend(source(module, "default", clause.name()));
    let Some(bindings) = clause.as_import_clause().named_bindings() else {
        return;
    };
    if bindings.kind() == K::NamespaceImport {
        out.extend(source(module, "*", bindings.name()));
        return;
    }
    for e in bindings.elements() {
        if let Some(name) = e.property_name().or(e.name()) {
            out.extend(source(module, name.text(), e.name()));
        }
    }
}

fn walk<'a>(
    engine: &Engine<Tsrs>,
    n: P<Node>,
    file: &File<'a>,
    context: &mut Context<'a>,
    out: &mut Outcome,
) {
    engine.visit(n, file, context, out);
    n.for_each_child(&mut |child| {
        walk(engine, child, file, context, out);
        false
    });
}
