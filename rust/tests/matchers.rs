use tsqr::{
    Engine, Export, Host, Module, Outcome, Pattern, Predicate, Template, all_of, any_of, apply,
    assignable_to, fixes, not,
    oxc_host::{self, Oxc},
    string_literal, tsrs_host,
};

fn engine<H: Host>() -> Result<Engine<H>, String> {
    let mut engine = Engine::default();
    let inner = Pattern::new("sanitize($value)")?
        .import(&[Module("safe").export("sanitize")])?
        .filter("value", string_literal());
    let pattern = Pattern::new("render($value)")?.filter(
        "value",
        all_of([
            not(Pattern::new("blocked($_)")?.predicate()),
            any_of([string_literal(), inner.predicate()]),
        ]),
    );
    engine
        .rule("render")
        .rewrite(pattern, Template::new("show($value)")?)?;
    Ok(engine)
}

#[test]
fn nested_matchers() {
    let root = env!("CARGO_MANIFEST_DIR").trim_end_matches("/rust");
    let file = format!("{root}/testdata/matchers/input.ts");
    let src = include_str!("../../testdata/matchers/input.ts");
    let check = |out: Outcome| {
        let got = apply(&file, src, fixes(&out.findings, false)).unwrap();
        assert_eq!(got, include_str!("../../testdata/matchers/fixed.ts"));
    };
    check(oxc_host::scan(&engine().unwrap(), &file, src).unwrap());
    let files = std::slice::from_ref(&file);
    let program = tsrs_host::open(None, files, 1).unwrap();
    tsrs_host::scan(&engine().unwrap(), program, files, |_, _, out| {
        check(out.unwrap())
    });
}

#[test]
fn matcher_order() {
    let unreachable =
        || -> Predicate<Oxc> { Predicate::new(|_, _| panic!("did not short circuit")) };
    let unknown = || assignable_to(&[Export::global("Element")]);
    for (test, hits, skipped) in [
        (any_of([string_literal(), unreachable()]), 1, 0),
        (all_of([not(string_literal()), unreachable()]), 0, 0),
        (not(unknown()), 0, 1),
        (any_of([unknown(), string_literal()]), 1, 0),
        (any_of([unknown(), unknown()]), 0, 1),
    ] {
        let mut engine = Engine::default();
        let pattern = Pattern::new("render($value)")
            .unwrap()
            .filter("value", test);
        engine.rule("render").on(pattern, |m| {
            m.report("");
        });
        let out = oxc_host::scan(&engine, "/input.ts", r#"render("hi")"#).unwrap();
        assert_eq!((out.findings.len(), out.skipped), (hits, skipped));
    }
}

#[test]
fn including_type_arguments() {
    let src = r#"read(x); read<T>(x); new Box<T>(x); read?.<T>(x); outer<T>(read<T>(x)); obj[("read")]<T>(x);"#;
    for (pattern, counts) in [
        ("read($x)", [1, 3]),
        ("new Box($x)", [0, 1]),
        ("read?.($x)", [0, 1]),
        ("outer(read($x))", [0, 0]),
        (r#"$o["read"]($x)"#, [0, 1]),
    ] {
        for (include, want) in [false, true].into_iter().zip(counts) {
            let mut e = Engine::default();
            let p = Pattern::new(pattern).unwrap();
            let p = if include {
                p.including_type_arguments()
            } else {
                p
            };
            e.rule("calls").on(p, |m| {
                m.report("");
            });
            let out = oxc_host::scan(&e, "/input.ts", src).unwrap();
            assert_eq!(out.findings.len(), want, "{pattern}, include={include}");
        }
    }
}
