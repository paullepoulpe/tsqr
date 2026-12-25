//! Types named by their module in conditions, on cases shared with Go.
#[path = "../src/bin/common/reference.rs"]
mod reference;
use serde::Deserialize;
use std::sync::Mutex;
use tsqr::{Engine, Pattern, tsrs_host};

#[derive(Deserialize)]
struct Case {
    pattern: String,
    types: Vec<String>,
    lines: Vec<usize>,
    skipped: usize,
}

#[test]
fn where_types() {
    // The shared cases name files from the repository root.
    std::env::set_current_dir(concat!(env!("CARGO_MANIFEST_DIR"), "/..")).unwrap();
    let cases = std::fs::read_to_string("testdata/types/cases.json").unwrap();
    let cases: Vec<Case> = serde_json::from_str(&cases).unwrap();
    let program = tsrs_host::open(Some("testdata/types/tsconfig.json"), &[], 1).unwrap();
    let mut files = tsrs_host::source_files(program);
    files.retain(|f| f.ends_with("/input.ts"));
    for c in cases {
        let types: Vec<_> = c.types.iter().map(|s| reference::reference(s)).collect();
        let mut engine = Engine::default();
        engine.rule("found").on(
            Pattern::new(&c.pattern).unwrap().assignable_to("x", &types),
            |m| {
                m.report("").confidence = "typed";
            },
        );
        let got = Mutex::new(None);
        tsrs_host::scan(&engine, program, &files, |_, source, outcome| {
            let outcome = outcome.unwrap();
            let line = |at: usize| source[..at].matches('\n').count() + 1;
            let lines: Vec<usize> = outcome
                .findings
                .iter()
                .map(|f| line(f.span.start))
                .collect();
            *got.lock().unwrap() = Some((lines, outcome.skipped));
        });
        assert_eq!(
            got.into_inner().unwrap(),
            Some((c.lines, c.skipped)),
            "{types:?}"
        );
    }
}
