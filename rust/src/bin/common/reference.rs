use tsqr::{Export, Module};

/// Decode the command line spelling used by -from, -import and -where.
pub fn reference(value: &str) -> Export {
    let (path, alias) = value.split_once(" as ").unwrap_or((value, ""));
    let Some((module, name)) = path.rsplit_once('#') else {
        return Export::global(value);
    };
    Module(module)
        .export(name)
        .alias(if alias.is_empty() { name } else { alias })
}
