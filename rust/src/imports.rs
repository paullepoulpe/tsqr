//! Import declarations: matching exports by name and adding, reusing or
//! removing imports when edits are applied.
use crate::edits::{has_comment, is_word};
use crate::names::{Import, ImportName, Names, survey};
use std::collections::BTreeSet;

/// A package or a file path relative to the working directory.
pub struct Module<'a>(pub &'a str);

impl Module<'_> {
    pub fn export(self, name: &str) -> Export {
        Export {
            module: absolute(self.0),
            name: name.into(),
            local: name.into(),
        }
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Export {
    pub(crate) module: String,
    pub(crate) name: String,
    pub(crate) local: String,
}

const RESERVED: &[&str] = &[
    "arguments",
    "await",
    "break",
    "case",
    "catch",
    "class",
    "const",
    "continue",
    "debugger",
    "default",
    "delete",
    "do",
    "else",
    "enum",
    "eval",
    "export",
    "extends",
    "false",
    "finally",
    "for",
    "function",
    "if",
    "implements",
    "import",
    "in",
    "instanceof",
    "interface",
    "let",
    "new",
    "null",
    "package",
    "private",
    "protected",
    "public",
    "return",
    "static",
    "super",
    "switch",
    "this",
    "throw",
    "true",
    "try",
    "typeof",
    "var",
    "void",
    "while",
    "with",
    "yield",
];

fn is_name(text: &str) -> bool {
    text.bytes().all(|c| is_word(c) && c < 0x80) && text.starts_with(|c: char| !c.is_ascii_digit())
}

impl Export {
    pub fn alias(mut self, local: &str) -> Self {
        self.local = local.into();
        self
    }

    pub fn global(name: &str) -> Self {
        Module("").export(name)
    }

    pub(crate) fn validate(&self) -> Result<(), String> {
        if self.module.is_empty()
            || self.module.contains(['"', '\\', '\n', '\r', '\''])
            || self.name != "*" && !is_name(&self.name)
            || !is_name(&self.local)
            || RESERVED.contains(&self.local.as_str())
        {
            return Err(format!("invalid import {:?}", self));
        }
        Ok(())
    }
}

// The composer records the exports in output order, including nested edits.
// This temporary identifier keeps the file parseable until aliases are known.
pub(crate) const IMPORT_MARKER: &str = "$$tsqr_import_";

fn is_path(module: &str) -> bool {
    module.starts_with('/')
        || module == "."
        || module == ".."
        || module.starts_with("./")
        || module.starts_with("../")
}

fn clean(path: &str) -> String {
    let mut out: Vec<&str> = vec![];
    for part in path.split('/') {
        match part {
            "" | "." => {}
            ".." => {
                out.pop();
            }
            part => out.push(part),
        }
    }
    format!("/{}", out.join("/"))
}

/// Anchors a rule's file path to the working directory.
pub(crate) fn absolute(module: &str) -> String {
    match std::env::current_dir() {
        Ok(cwd) if is_path(module) && module.starts_with('.') => {
            clean(&format!("{}/{module}", cwd.display()))
        }
        _ => module.into(),
    }
}

fn directory(file: &str) -> &str {
    file.rsplit_once('/').map_or("", |(d, _)| d)
}

/// Whether an import of `specifier` in `file` is the module a rule names.
/// Files are compared without their extension.
pub(crate) fn same_module(file: &str, specifier: &str, module: &str) -> bool {
    if specifier == module {
        return true;
    }
    if !is_path(module) || !is_path(specifier) {
        return false;
    }
    let path = if specifier.starts_with('.') {
        clean(&format!("{}/{specifier}", directory(file)))
    } else {
        specifier.into()
    };
    stem(&path) == stem(module)
}

fn stem(path: &str) -> &str {
    let known = ["ts", "tsx", "js", "jsx", "mts", "cts", "mjs", "cjs"];
    let path = match path.rsplit_once('.') {
        Some((stem, e)) if known.contains(&e) => stem.strip_suffix(".d").unwrap_or(stem),
        _ => path,
    };
    path.strip_suffix("/index").unwrap_or(path)
}

/// How `file` refers to `module`.
fn specifier(file: &str, module: &str) -> String {
    if !is_path(module) {
        return module.into();
    }
    let from: Vec<&str> = directory(file).split('/').collect();
    let to: Vec<&str> = module.split('/').collect();
    let common = from
        .iter()
        .zip(&to[..to.len() - 1])
        .take_while(|(a, b)| a == b)
        .count();
    let rest = to[common..].join("/");
    match from.len() - common {
        0 => format!("./{rest}"),
        n => "../".repeat(n) + &rest,
    }
}

/// Turns placeholders into names. Reuses, adds and removes import declarations
/// as the edits require.
pub(crate) fn resolve(
    file: &str,
    before: &str,
    after: &str,
    occurrences: &[Export],
    retired: &[String],
) -> Result<String, String> {
    let names = survey(file, after).ok_or("the edits would produce invalid syntax")?;
    if !occurrences.is_empty() && after.matches(IMPORT_MARKER).count() != occurrences.len() {
        return Err("import marker collides with source".into());
    }
    let mut requests = vec![];
    for x in occurrences {
        if !requests.contains(x) {
            requests.push(x.clone());
        }
    }
    if requests.is_empty() && names.imports.is_empty() {
        return Ok(after.into());
    }
    let was = survey(file, before).unwrap_or_default();
    let mut plan = Plan {
        file,
        text: after,
        removed: BTreeSet::new(),
        edits: vec![],
    };
    plan.find_unused(before, &names, &was);
    let mut locals: Vec<Option<String>> = requests.iter().map(|x| plan.reuse(&names, x)).collect();
    for local in locals.iter().flatten() {
        plan.removed.remove(local);
    }
    let mut taken = vec![];
    let mut added: Vec<Vec<String>> = vec![vec![]; names.imports.len()];
    let mut fresh: Vec<(String, String)> = vec![]; // clause, module
    for (x, slot) in requests.iter().zip(&mut locals) {
        if slot.is_some() {
            continue;
        }
        let local = plan.allocate(&names, &taken, &x.local);
        taken.push(local.clone());
        let named = if local == x.name {
            local.clone()
        } else {
            format!("{} as {local}", x.name)
        };
        let module = specifier(file, &x.module);
        if let Some(i) = plan.extendable(&names, x) {
            added[i].push(named);
        } else if x.name == "default" {
            fresh.push((local.clone(), module));
        } else if x.name == "*" {
            fresh.push((named, module));
        } else if let Some((clause, _)) = fresh
            .iter_mut()
            .find(|(c, m)| c.starts_with('{') && *m == module)
        {
            // One declaration for several names of a new module.
            clause.truncate(clause.len() - 2);
            *clause += &format!(", {named} }}");
        } else {
            fresh.push((format!("{{ {named} }}"), module));
        }
        *slot = Some(local);
    }
    for (d, added) in names.imports.iter().zip(&added) {
        let retired = retired.iter().any(|m| same_module(file, &d.module, m));
        plan.rewrite(d, added, retired);
    }
    plan.insert(&names, &fresh);
    for ((start, key), x) in after.match_indices(IMPORT_MARKER).zip(occurrences) {
        let i = requests.iter().position(|r| r == x).unwrap();
        plan.edit(start, start + key.len(), locals[i].clone().unwrap());
    }
    if plan.edits.is_empty() {
        return Ok(after.into());
    }
    let result = plan.splice();
    if !crate::oxc_host::parses(file, &result) {
        return Err("import edits would produce invalid syntax".into());
    }
    Ok(result)
}

struct Plan<'s> {
    file: &'s str,
    text: &'s str,
    /// Local names whose last use is gone.
    removed: BTreeSet<String>,
    edits: Vec<(usize, usize, String)>,
}

fn each(d: &Import) -> impl Iterator<Item = &ImportName> {
    d.default.iter().chain(&d.namespace).chain(&d.named)
}

impl Plan<'_> {
    fn edit(&mut self, start: usize, end: usize, text: impl Into<String>) {
        self.edits.push((start, end, text.into()));
    }

    fn splice(mut self) -> String {
        self.edits.sort_by_key(|e| (e.0, e.1));
        let mut out = String::new();
        let mut pos = 0;
        for (start, end, text) in &self.edits {
            out += &self.text[pos..*start];
            out += text;
            pos = *end;
        }
        out + &self.text[pos..]
    }

    /// Marks imports that the edits stopped using. Keeps any whose use could be
    /// implicit, and any with comments that removal would lose.
    fn find_unused(&mut self, before: &str, names: &Names, was: &Names) {
        if names.jsx && before.contains("@jsx") {
            return;
        }
        let extension = self.file.rsplit_once('.').map_or("", |(_, e)| e);
        let mut documented = vec![]; // types in JSDoc
        if ["js", "jsx", "mjs", "cjs"].contains(&extension) {
            for part in self.text.split("/**").skip(1) {
                let comment = part.split("*/").next().unwrap();
                documented.extend(comment.split(|c: char| c.is_ascii() && !is_word(c as u8)));
            }
        }
        for d in &names.imports {
            if has_comment(self.text, d.start, d.end) {
                continue;
            }
            for n in each(d) {
                let local = n.local.as_str();
                let implicit = names.jsx && local == "React" || documented.contains(&local);
                if was.uses.contains(local) && !names.uses.contains(local) && !implicit {
                    self.removed.insert(local.into());
                }
            }
        }
    }

    fn reuse(&self, names: &Names, x: &Export) -> Option<String> {
        let modules = names.imports.iter();
        modules
            .filter(|d| !d.type_only && same_module(self.file, &d.module, &x.module))
            .flat_map(each)
            // Declared once means that no inner scope hides it.
            .find(|n| n.name == x.name && !n.type_only && names.declared(&n.local) == 1)
            .map(|n| n.local.clone())
    }

    /// Picks a name that nothing in the file uses or declares.
    fn allocate(&self, names: &Names, taken: &[String], want: &str) -> String {
        let free = |name: &String| {
            let own = usize::from(self.removed.contains(name));
            names.declared(name) == own
                && !names.uses.contains(name.as_str())
                && !taken.contains(name)
        };
        let numbered = (2..).map(|i| format!("{want}{i}"));
        std::iter::once(want.to_string())
            .chain(numbered)
            .find(free)
            .unwrap()
    }

    /// Finds a declaration that can take another named import.
    fn extendable(&self, names: &Names, x: &Export) -> Option<usize> {
        if x.name == "default" || x.name == "*" {
            return None;
        }
        names.imports.iter().position(|d| {
            !d.type_only
                && !d.attributes
                && !has_comment(self.text, d.start, d.end)
                && d.clause.is_some()
                && d.namespace.is_none()
                && same_module(self.file, &d.module, &x.module)
        })
    }

    /// Removes the unused names of a declaration and adds new ones. One left
    /// without names still runs its module, unless it is retired or only
    /// imported types.
    fn rewrite(&mut self, d: &Import, added: &[String], retired: bool) {
        let gone = |n: &ImportName| self.removed.contains(&n.local);
        let count = each(d).filter(|n| gone(n)).count();
        if count == 0 && added.is_empty() {
            return;
        }
        let list = format!("{{ {} }}", added.join(", "));
        let clause = d.clause.unwrap_or(d.start);
        if count == each(d).count() {
            if !added.is_empty() {
                let end = match d.braces {
                    Some((_, close)) => close + 1,
                    None => each(d).last().unwrap().end,
                };
                self.edit(clause, end, list);
            } else if retired || each(d).all(|n| d.type_only || n.type_only) {
                let rest = rest_of_line(self.text, d.end);
                let line = if rest.trim().is_empty() {
                    rest.len() + 1
                } else {
                    0
                };
                self.edit(d.start, (d.end + line).min(self.text.len()), "");
            } else {
                self.edit(clause, d.module_start, "");
            }
            return;
        }
        let drop_default = d.default.as_ref().is_some_and(gone);
        let drop_namespace = d.namespace.as_ref().is_some_and(gone);
        let kept: Vec<bool> = d.named.iter().map(|n| !gone(n)).collect();
        let default_end = d.default.as_ref().map_or(0, |n| n.end);
        match (&d.namespace, d.braces, kept.iter().rposition(|&k| k)) {
            (Some(n), ..) if drop_namespace => self.edit(default_end, n.end, ""),
            (Some(_), ..) => {}
            (_, Some((_, close)), None) if added.is_empty() => {
                self.edit(default_end, close + 1, "")
            }
            (_, Some((open, close)), None) => self.edit(open, close + 1, list),
            (_, None, None) if added.is_empty() => {}
            (_, None, None) => self.edit(default_end, default_end, format!(", {list}")),
            (_, _, Some(last)) => {
                for i in (0..last).filter(|&i| !kept[i]) {
                    self.edit(d.named[i].start, d.named[i + 1].start, "");
                }
                let last = &d.named[last];
                if !added.is_empty() {
                    // Follow a layout with one name per line.
                    let line = self.text[..last.start]
                        .trim_end_matches([' ', '\t', '\r', '\n'])
                        .len();
                    let space = &self.text[line..last.start];
                    let space = if space.contains('\n') { space } else { " " };
                    let separator = format!(",{space}");
                    self.edit(
                        last.end,
                        last.end,
                        format!("{separator}{}", added.join(&separator)),
                    );
                }
                let end = d.named.last().unwrap().end;
                if end > last.end {
                    self.edit(last.end, end, "");
                }
            }
        }
        if drop_default {
            let next = match (&d.namespace, d.braces) {
                (Some(n), _) => n.start,
                (_, Some((open, _))) => open,
                _ => return,
            };
            self.edit(d.default.as_ref().unwrap().start, next, "");
        }
    }

    /// Places new declarations after the last import, or before the first
    /// statement and after any directives and license comment.
    fn insert(&mut self, names: &Names, fresh: &[(String, String)]) {
        if fresh.is_empty() {
            return;
        }
        let text = self.text;
        let newline = if text.contains("\r\n") { "\r\n" } else { "\n" };
        let quote = names
            .imports
            .last()
            .map_or("\"", |d| &text[d.module_start..][..1]);
        let lines = |semicolon: &str| -> Vec<String> {
            let line = |(clause, module): &(String, String)| {
                format!("import {clause} from {quote}{module}{quote}{semicolon}")
            };
            fresh.iter().map(line).collect()
        };
        let Some(last) = names.imports.last() else {
            let mut at = names.prologue;
            let mut before = "";
            let lead = &text[at..names.body];
            let blank = lead.rfind(&newline.repeat(2));
            if let Some(i) = blank.filter(|&i| has_comment(text, at, at + i)) {
                at += i + 2 * newline.len();
            } else if at > 0 {
                at += rest_of_line(text, at).len();
                if at < text.len() {
                    at += 1;
                } else {
                    before = newline;
                }
            } else if lead.starts_with("#!") {
                at = (rest_of_line(text, 0).len() + 1).min(text.len());
            }
            let block: String = lines(";").iter().map(|l| format!("{l}{newline}")).collect();
            self.edit(at, at, format!("{before}{block}"));
            return;
        };
        let mut at = last.end;
        let mut semicolon = ";";
        let rest = rest_of_line(text, at).trim_end_matches([' ', '\t', '\r']);
        if rest.is_empty() || rest.trim_start_matches([' ', '\t']).starts_with("//") {
            at += rest.len();
            if !text[..last.end].ends_with(';') {
                semicolon = "";
            }
        }
        let lines = lines(semicolon);
        // Where the last import is deleted with its line, take its place.
        let deleted =
            |e: &&(usize, usize, String)| e.0 == last.start && e.1 > last.end && e.2.is_empty();
        if let Some(&(_, end, _)) = self.edits.iter().find(deleted) {
            self.edit(end, end, lines.join(newline) + newline);
        } else {
            let block: String = lines.iter().map(|l| format!("{newline}{l}")).collect();
            self.edit(at, at, block);
        }
    }
}

fn rest_of_line(text: &str, at: usize) -> &str {
    text[at..].split('\n').next().unwrap()
}
