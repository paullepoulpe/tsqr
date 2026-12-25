use tsqr::oxc_host::{self, Oxc};
use tsqr::{Engine, Module, Pattern, Template, any_of, apply, fixes, string_literal};

fn main() -> Result<(), String> {
    let mut engine = Engine::<Oxc>::default();
    let clean = Pattern::new("sanitize($input)")?.import(&[Module("safe").export("sanitize")])?;
    let known = any_of([string_literal(), clean.predicate()]);
    let show = Template::new("show($value)")?;

    engine
        .rule("render")
        .on(Pattern::new("render($value)")?, move |m| {
            let value = m.node("value");
            if known.test(m, value) {
                m.replace(&show);
            } else {
                m.report_at(value, "Review this value before migrating.");
            }
        });

    let file = "/page.ts";
    let src = r#"import { sanitize as clean } from "safe";
render("Hello");
render(clean(input));
render(input);"#;

    let result = oxc_host::scan(&engine, file, src)?;
    for f in &result.findings {
        if !f.help.is_empty() {
            println!("{} {}", f.help, &src[f.span.start..f.span.end]);
        }
    }
    let updated = apply(file, src, fixes(&result.findings, false))?;
    println!("{updated}");
    Ok(())
}
