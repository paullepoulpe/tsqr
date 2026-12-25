//! File handling and output shared by the binaries.
use crate::*;
use rayon::prelude::*;
use serde::Serialize;
use std::io::Write;
use std::path::Path;
use std::time::Instant;

#[derive(Serialize)]
struct Report {
    file: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    error: Option<String>,
    #[serde(flatten)]
    outcome: Outcome,
    #[serde(skip)]
    source: String,
    #[serde(skip)]
    written: bool,
}

/// Sorts findings by what can be done about them. Withheld ones also count as
/// manual.
#[derive(Default)]
struct Tally {
    findings: usize,
    automatic: usize,
    suggested: usize,
    manual: usize,
    withheld: usize,
}

impl Tally {
    fn new(reports: &[Report]) -> Self {
        let mut t = Tally::default();
        for f in reports.iter().flat_map(|r| &r.outcome.findings) {
            t.findings += 1;
            t.withheld += usize::from(f.withheld.is_some());
            if !f.fix.is_empty() {
                t.automatic += 1;
            } else if !f.suggestions.is_empty() {
                t.suggested += 1;
            } else {
                t.manual += 1;
            }
        }
        t
    }
}

const USAGE: &str = "options:
  -project FILE         type check with this tsconfig and scan its files
  -typed                type check the given paths with browser defaults
  -fix                  write automatic fixes
  -accept-suggestions   with -fix, also apply suggestions that need review
  -jobs N               parallel files, or checkers in a typed run
  -json                 print one JSON object per file
  -stats                print totals and phase times to stderr";

#[derive(Default)]
pub struct Options {
    project: Option<String>,
    typed: bool,
    fix: bool,
    suggestions: bool,
    jobs: usize,
    json: bool,
    stats: bool,
    paths: Vec<String>,
    /// Options of the calling binary, as (name, value).
    pub extra: Vec<(String, String)>,
}

impl Options {
    pub fn typed(&self) -> bool {
        self.typed || self.project.is_some()
    }
    fn parse(extra: &[&str]) -> Result<Self, String> {
        let mut o = Options {
            jobs: std::thread::available_parallelism().map_or(1, usize::from),
            ..Default::default()
        };
        let mut args = std::env::args().skip(1);
        while let Some(arg) = args.next() {
            let Some(flag) = arg.strip_prefix('-') else {
                o.paths.push(arg);
                continue;
            };
            let flag = flag.trim_start_matches('-');
            let mut value = || args.next().ok_or(format!("-{flag} needs a value"));
            match flag {
                "project" => o.project = Some(value()?),
                "jobs" => o.jobs = value()?.parse().map_err(|_| "jobs must be a number")?,
                "typed" => o.typed = true,
                "fix" => o.fix = true,
                "accept-suggestions" => o.suggestions = true,
                "json" => o.json = true,
                "stats" => o.stats = true,
                _ if extra.contains(&flag) => {
                    let value = value()?;
                    o.extra.push((flag.into(), value));
                }
                _ => return Err(format!("unknown option {arg}\n{USAGE}")),
            }
        }
        if o.jobs == 0 {
            return Err("jobs must be positive".into());
        }
        if o.project.is_some() && !o.paths.is_empty() {
            return Err("use either -project or paths".into());
        }
        Ok(o)
    }
}

/// Builds an engine for whichever host the options select.
pub trait Rules {
    fn engine<H: Host>(&self, options: &Options) -> Result<Engine<H>, String>;
}

/// Parses arguments and scans. Exits with 1 when there are findings and 2 when
/// any file could not be processed.
pub fn run(rules: impl Rules, extra: &[&str]) -> ! {
    let code = Options::parse(extra).and_then(|o| execute(rules, &o));
    std::process::exit(code.unwrap_or_else(|e| {
        eprintln!("{e}");
        2
    }))
}

fn execute(rules: impl Rules, o: &Options) -> Result<i32, String> {
    rayon::ThreadPoolBuilder::new()
        .num_threads(o.jobs)
        .stack_size(64 << 20) // deeply nested sources recurse
        .build_global()
        .map_err(|e| e.to_string())?;
    let start = Instant::now();
    let mut files = if o.project.is_none() {
        walk(&o.paths)?
    } else {
        vec![]
    };
    let empty = "provide JS/TS files or directories";
    let loaded;
    let reports = if o.typed() {
        let engine = rules.engine::<tsrs_host::Tsrs>(o)?;
        if o.project.is_none() && files.is_empty() {
            return Err(empty.into());
        }
        let program = tsrs_host::open(o.project.as_deref(), &files, o.jobs)?;
        if o.project.is_some() {
            files = tsrs_host::source_files(program);
            files.sort();
        }
        loaded = start.elapsed();
        typed(&engine, program, &files, o)
    } else {
        let engine = rules.engine::<oxc_host::Oxc>(o)?;
        loaded = start.elapsed();
        files.par_iter().map(|f| syntax(&engine, f, o)).collect()
    };
    if files.is_empty() {
        return Err(empty.into());
    }
    let scanned = start.elapsed() - loaded;
    let count = Tally::new(&reports);
    let skipped: usize = reports.iter().map(|r| r.outcome.skipped).sum();
    print(&reports, &count, skipped, o).map_err(|e| e.to_string())?;
    let failed = reports.iter().filter(|r| r.error.is_some()).count();
    if o.stats {
        let bytes: usize = reports.iter().map(|r| r.source.len()).sum();
        let ms = |d: std::time::Duration| d.as_secs_f64() * 1000.0;
        eprintln!(
            "files={} bytes={bytes} findings={} automatic={} suggested={} manual={} withheld={} skipped={skipped} failed={failed} load_ms={:.1} scan_ms={:.1}",
            reports.len(),
            count.findings,
            count.automatic,
            count.suggested,
            count.manual,
            count.withheld,
            ms(loaded),
            ms(scanned)
        );
    }
    Ok(match (failed, count.findings) {
        (0, 0) => 0,
        (0, _) => 1,
        _ => 2,
    })
}

fn print(reports: &[Report], count: &Tally, skipped: usize, o: &Options) -> std::io::Result<()> {
    let mut out = std::io::BufWriter::new(std::io::stdout().lock());
    for r in reports {
        if o.json {
            serde_json::to_writer(&mut out, r)?;
            writeln!(out)?;
            continue;
        }
        if let Some(e) = &r.error {
            writeln!(out, "{}: error: {e}", r.file)?;
        }
        for f in &r.outcome.findings {
            let before = &r.source[..f.span.start];
            let line = before.matches('\n').count() + 1;
            let column = f.span.start - before.rfind('\n').map_or(0, |i| i + 1) + 1;
            writeln!(
                out,
                "{}:{line}:{column} {} ({}) {}",
                r.file, f.rule, f.confidence, f.help
            )?;
            if !f.fix.is_empty() {
                writeln!(out, "  automatic fix")?;
            }
            for s in &f.suggestions {
                let label = if s.preferred {
                    "preferred suggestion"
                } else {
                    "suggestion"
                };
                writeln!(out, "  {label}: {}", s.title)?;
            }
            if let Some(reason) = &f.withheld {
                writeln!(out, "  rewrite withheld: {reason}")?;
            }
        }
    }
    if !o.json {
        writeln!(
            out,
            "Findings: {} (automatic: {}, suggested: {}, manual: {})",
            count.findings, count.automatic, count.suggested, count.manual
        )?;
        if count.withheld > 0 {
            writeln!(out, "Rewrites withheld: {}", count.withheld)?;
        }
        if skipped > 0 {
            writeln!(out, "Skipped for lack of type information: {skipped}")?;
        }
        if o.fix {
            writeln!(
                out,
                "Files changed: {}",
                reports.iter().filter(|r| r.written).count()
            )?;
        }
    }
    out.flush()
}

fn walk(roots: &[String]) -> Result<Vec<String>, String> {
    fn visit(path: &Path, files: &mut Vec<String>) -> std::io::Result<()> {
        let kind = path.symlink_metadata()?.file_type();
        if kind.is_dir() {
            for entry in path.read_dir()? {
                let entry = entry?;
                let skip = ["node_modules", ".git"]
                    .iter()
                    .any(|n| entry.file_name() == *n);
                if !(skip && entry.file_type()?.is_dir()) {
                    visit(&entry.path(), files)?;
                }
            }
        } else if kind.is_file() && is_source(path) {
            files.push(path.to_string_lossy().into_owned());
        }
        Ok(())
    }
    let mut files = vec![];
    for root in roots {
        std::path::absolute(root)
            .and_then(|p| visit(&p, &mut files))
            .map_err(|e| format!("{root}: {e}"))?;
    }
    files.sort();
    files.dedup();
    Ok(files)
}

fn is_source(path: &Path) -> bool {
    let name = path.to_string_lossy();
    let known = ["ts", "tsx", "mts", "cts", "js", "jsx", "mjs", "cjs"];
    path.extension()
        .is_some_and(|e| known.iter().any(|k| e == *k))
        && ![".d.ts", ".d.mts", ".d.cts"]
            .iter()
            .any(|s| name.ends_with(s))
}

fn syntax(engine: &Engine<oxc_host::Oxc>, file: &str, o: &Options) -> Report {
    match std::fs::read_to_string(file) {
        Err(_) => finish(
            file,
            String::new(),
            Err("unreadable or not UTF-8".into()),
            o,
        ),
        Ok(source) => {
            let outcome = oxc_host::scan(engine, file, &source);
            finish(file, source, outcome, o)
        }
    }
}

fn typed(
    engine: &Engine<tsrs_host::Tsrs>,
    program: &tsrs_compiler::Program,
    files: &[String],
    o: &Options,
) -> Vec<Report> {
    let slots: Vec<_> = files.iter().map(|_| std::sync::OnceLock::new()).collect();
    tsrs_host::scan(engine, program, files, |i, source, outcome| {
        let _ = slots[i].set(finish(&files[i], source.to_string(), outcome, o));
    });
    let missing = |file: &String| Report {
        file: file.clone(),
        error: Some("not in the program".into()),
        outcome: Outcome::default(),
        source: String::new(),
        written: false,
    };
    let pairs = slots.into_iter().zip(files);
    pairs
        .map(|(slot, file)| slot.into_inner().unwrap_or_else(|| missing(file)))
        .collect()
}

fn finish(file: &str, source: String, outcome: Result<Outcome, String>, o: &Options) -> Report {
    let (outcome, mut error) = match outcome {
        Ok(outcome) => (outcome, None),
        Err(e) => (Outcome::default(), Some(e)),
    };
    let mut written = false;
    if o.fix && error.is_none() {
        match write(file, &source, &outcome.findings, o.suggestions) {
            Ok(changed) => written = changed,
            Err(e) => error = Some(e),
        }
    }
    Report {
        file: file.into(),
        error,
        outcome,
        source,
        written,
    }
}

fn write(file: &str, src: &str, findings: &[Finding], suggestions: bool) -> Result<bool, String> {
    let updated = apply(file, src, fixes(findings, suggestions))?;
    if updated == src {
        return Ok(false);
    }
    if !std::fs::read_to_string(file).is_ok_and(|current| current == src) {
        return Err("the file changed during the scan".into());
    }
    std::fs::write(file, updated)
        .map(|()| true)
        .map_err(|e| e.to_string())
}
