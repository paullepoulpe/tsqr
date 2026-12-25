use tsqr::{
    Engine, Module, Pattern,
    tsrs_host::{self, Tsrs},
};

fn main() -> Result<(), String> {
    let mut engine = Engine::<Tsrs>::default();
    let client = Module("client-lib").export("Client");
    let calls = Pattern::new("$c.send(1)")?.assignable_to("c", &[client]);
    engine.rule("client-send").on(calls, |m| {
        m.report("Review this client call.").confidence = "typed";
    });

    let config = std::env::args().nth(1).ok_or("Pass a tsconfig path")?;
    let program = tsrs_host::open(Some(&config), &[], 1)?;
    let files = tsrs_host::source_files(program);
    tsrs_host::scan(&engine, program, &files, |i, _, result| {
        let result = result.unwrap_or_else(|err| panic!("{}: {err}", files[i]));
        if !result.findings.is_empty() || result.skipped > 0 {
            println!(
                "{} matches, {} skipped",
                result.findings.len(),
                result.skipped
            );
        }
    });
    Ok(())
}
