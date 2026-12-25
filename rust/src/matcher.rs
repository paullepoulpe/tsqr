use crate::{Evidence, Export, Host, Match, Pattern, literal, site, strip};

type Test<H> =
    dyn for<'m, 'a> Fn(&mut Match<'m, 'a, H>, <H as Host>::Node<'a>) -> bool + Send + Sync;

/// A test on one captured node. Leave reporting and edits to the handler.
pub struct Predicate<H: Host>(Box<Test<H>>);

impl<H: Host> Predicate<H> {
    pub fn new(
        test: impl for<'m, 'a> Fn(&mut Match<'m, 'a, H>, H::Node<'a>) -> bool + Send + Sync + 'static,
    ) -> Self {
        Self(Box::new(test))
    }

    pub fn test<'a>(&self, m: &mut Match<'_, 'a, H>, node: H::Node<'a>) -> bool {
        (self.0)(m, node)
    }
}

impl<H: Host> Pattern<H> {
    /// Match a captured expression with its own private captures.
    pub fn predicate(self) -> Predicate<H> {
        Predicate::new(move |m, node| {
            let Some(site) = site::<H>(strip::<H>(node)) else {
                return false;
            };
            self.matches(&mut Match {
                site,
                source: m.source,
                rule: m.rule,
                order: m.order,
                context: m.context,
                file: m.file,
                out: m.out,
                pattern: None,
                imports: None,
                captures: Vec::new(),
            })
        })
    }
}

/// Strings and template literals without substitutions.
pub fn string_literal<H: Host>() -> Predicate<H> {
    Predicate::new(|_, node| literal::<H>(strip::<H>(node)).is_some())
}

/// Require positive evidence for a union of global types and module exports.
pub fn assignable_to<H: Host>(types: &[Export]) -> Predicate<H> {
    let types = types.to_vec();
    Predicate::new(move |m, node| {
        let evidence = H::relation(
            m.context,
            node,
            types.iter().map(|x| (x.module.as_str(), x.name.as_str())),
        );
        if evidence == Evidence::Unknown {
            m.skip();
        }
        evidence == Evidence::Typed
    })
}

/// Stop at the first failure.
pub fn all_of<H: Host>(children: impl IntoIterator<Item = Predicate<H>>) -> Predicate<H> {
    let children: Vec<_> = children.into_iter().collect();
    Predicate::new(move |m, node| children.iter().all(|child| child.test(m, node)))
}

/// Stop at the first success. Count at most one skip if no alternative succeeds.
pub fn any_of<H: Host>(children: impl IntoIterator<Item = Predicate<H>>) -> Predicate<H> {
    let children: Vec<_> = children.into_iter().collect();
    Predicate::new(move |m, node| {
        let before = m.out.skipped;
        if children.iter().any(|child| child.test(m, node)) {
            m.out.skipped = before;
            return true;
        }
        if m.out.skipped > before {
            m.out.skipped = before + 1;
        }
        false
    })
}

/// Invert a definite result. Missing type evidence stays unknown.
pub fn not<H: Host>(child: Predicate<H>) -> Predicate<H> {
    Predicate::new(move |m, node| {
        let before = m.out.skipped;
        !child.test(m, node) && m.out.skipped == before
    })
}
