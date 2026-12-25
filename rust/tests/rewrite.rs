//! Runs the shared rewrite cases, the same files the Go engine is tested on.
#[path = "../src/bin/common/reference.rs"]
mod reference;
use serde::Deserialize;
use tsqr::oxc_host::{Oxc, parses, scan};
use tsqr::{Engine, Pattern, Template, apply};

#[derive(Deserialize)]
struct Case {
    #[serde(default)]
    name: String,
    file: Option<String>,
    pattern: String,
    rewrite: Option<String>,
    #[serde(default)]
    from: Vec<String>,
    #[serde(default)]
    import: Vec<String>,
    #[serde(default)]
    retire: Vec<String>,
    #[serde(default)]
    input: String,
    #[serde(default)]
    output: String,
    #[serde(default)]
    withheld: usize,
    #[serde(default)]
    error: bool,
}

fn load(file: &str) -> Vec<Case> {
    let path = format!("{}/../testdata/rewrite/{file}", env!("CARGO_MANIFEST_DIR"));
    serde_json::from_str(&std::fs::read_to_string(path).unwrap()).unwrap()
}

fn engine(c: &Case) -> Result<Engine<Oxc>, String> {
    let mut engine = Engine::default();
    fn all(list: &[String]) -> Vec<tsqr::Export> {
        list.iter().map(|s| reference::reference(s)).collect()
    }
    let pattern = Pattern::new(&c.pattern)?.import(&all(&c.from))?;
    if let Some(rewrite) = &c.rewrite {
        let template = Template::new(rewrite)?
            .import(&all(&c.import))?
            .retire(&c.retire.iter().map(String::as_str).collect::<Vec<_>>());
        engine.rule("rewrite").rewrite(pattern, template)?;
    }
    Ok(engine)
}

#[test]
fn rewrites() {
    let mut failures = 0;
    for c in load("cases.json").into_iter().chain(load("imports.json")) {
        let file = format!("/{}", c.file.as_deref().unwrap_or("input.ts"));
        let findings = scan(&engine(&c).unwrap(), &file, &c.input)
            .unwrap()
            .findings;
        let withheld = findings.iter().filter(|f| f.withheld.is_some()).count();
        let result = apply(&file, &c.input, tsqr::fixes(&findings, false));
        let got = result.as_deref().unwrap_or("");
        if result.is_err() != c.error || got != c.output || withheld != c.withheld {
            failures += 1;
            eprintln!(
                "{}\n  got  {result:?}\n  want {:?}\n  withheld {withheld}",
                c.name, c.output
            );
        }
        assert!(
            result.is_err() || parses(&file, got),
            "{} does not parse",
            c.name
        );
    }
    assert_eq!(failures, 0);
}

#[test]
fn rejects_invalid_registrations() {
    for c in load("invalid.json") {
        assert!(
            engine(&c).is_err(),
            "accepted {} -> {:?}",
            c.pattern,
            c.rewrite
        );
    }
}

#[test]
fn binds_computed_text() {
    let src = "user.getName();\nuser.other();\n";
    let template = Template::new("$o.$prop").unwrap();
    let mut engine = Engine::<Oxc>::default();
    engine
        .rule("getter")
        .on(Pattern::new("$o.$m()").unwrap(), move |m| {
            if m.text(m.node("m")) == "getName" {
                m.replace(&template.bind("prop", "name"));
            }
        });
    let findings = scan(&engine, "/a.ts", src).unwrap().findings;
    assert_eq!(
        apply("/a.ts", src, tsqr::fixes(&findings, false)).unwrap(),
        "user.name;\nuser.other();\n"
    );
}

#[test]
fn node_edits() {
    let src = "use(old, other);";
    let mut engine = Engine::<Oxc>::default();
    engine
        .rule("check")
        .on(Pattern::new("use($x, $y)").unwrap(), |m| {
            let (x, y) = (m.node("x"), m.node("y"));
            let patch = vec![
                m.replace_node(x, "fresh"),
                m.insert_before(y, "wrap("),
                m.insert_after(y, ")"),
            ];
            let span = m.span(x);
            let finding = m.report_at(x, "");
            assert_eq!(finding.span, span);
            finding.fix = patch;
        });
    let result = scan(&engine, "/a.ts", src).unwrap();
    assert_eq!(
        apply("/a.ts", src, tsqr::fixes(&result.findings, false)).unwrap(),
        "use(fresh, wrap(other));"
    );
}

#[test]
fn rule_scope() {
    let mut engine = Engine::<Oxc>::default();
    engine
        .rule("z-first")
        .on(Pattern::new("$fn($arg)").unwrap(), |m| {
            assert!(!Pattern::new("use(other)").unwrap().matches(m));
            assert_eq!(m.text(m.node("arg")), "value");
            m.report("review");
        });
    engine
        .rule("a-second")
        .rewrite(
            Pattern::new("use($x)").unwrap(),
            Template::new("next($x)").unwrap(),
        )
        .unwrap();
    let got = scan(&engine, "/test.ts", "use(value);").unwrap();
    let rules: Vec<_> = got.findings.iter().map(|f| f.rule.as_str()).collect();
    assert_eq!(rules, ["z-first", "a-second"]);
}
