//! Finds and optionally rewrites a structural pattern:
//!
//! tsqr -pattern '$x.old($$$args)' -rewrite '$x.new($$$args)' -where x=client-lib#Client -project tsconfig.json
//! tsqr -pattern 'log($x)' -from old-lib#log -rewrite 'log($x)' -import new-lib#log -retire old-lib -fix src
#[path = "common/reference.rs"]
mod reference;
use reference::reference;
use tsqr::console::{Options, Rules, run};
use tsqr::{Engine, Host, Pattern, Template};

struct Query;

impl Rules for Query {
    fn engine<H: Host>(&self, options: &Options) -> Result<Engine<H>, String> {
        let all = |name: &'static str| {
            let extra = options.extra.iter();
            extra
                .filter(move |(n, _)| n == name)
                .map(|(_, v)| v.as_str())
        };
        let text = all("pattern").last().ok_or("-pattern is required")?;
        let mut pattern =
            Pattern::<H>::new(text)?.import(&all("from").map(reference).collect::<Vec<_>>())?;
        for w in all("where") {
            if !options.typed() {
                return Err("-where requires -typed or -project".into());
            }
            let (name, types) = w
                .split_once('=')
                .filter(|(name, _)| pattern.captures(name))
                .ok_or(format!("invalid -where {w:?}"))?;
            pattern =
                pattern.assignable_to(name, &types.split('|').map(reference).collect::<Vec<_>>());
        }
        let mut engine = Engine::default();
        match all("rewrite").last() {
            None => engine.rule("match").on(pattern, |m| {
                m.report("");
            }),
            Some(rewrite) => {
                let template = Template::new(rewrite)?
                    .import(&all("import").map(reference).collect::<Vec<_>>())?
                    .retire(&all("retire").collect::<Vec<_>>());
                engine.rule("rewrite").rewrite(pattern, template)?;
            }
        }
        Ok(engine)
    }
}

fn main() {
    run(
        Query,
        &["pattern", "rewrite", "where", "from", "import", "retire"],
    )
}
