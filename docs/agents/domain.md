# Domain docs

How the engineering skills read this repo's domain documentation. The repo is single-context. It has no `GLOSSARY.md` and no `docs/adr/`. Do not create them.

## Before exploring, read these

- **Vocabulary**: the doc comments of the types in `internal/worktree/` give each word's meaning. `docs/rules/vocabulary.md` holds the rules that keep the words apart.
- **Decisions**: `docs/explanation/`. Read the docs that touch the area you are about to change.
- **Invariants**: `docs/rules/`.

## Use the vocabulary

When your output names a domain concept (an issue title, a refactor proposal, a test name), use the term as `internal/worktree` defines it. Do not drift to synonyms.

When a concept is missing, either you are inventing language (reconsider) or there is a real gap. When `/domain-modeling` resolves a gap, it records the term as a type with a doc comment in `internal/worktree/` and records the decision in `docs/explanation/`, never in a `GLOSSARY.md` or an ADR.

## Flag conflicts

If your output contradicts a doc in `docs/explanation/` or a rule in `docs/rules/`, say so explicitly. Do not override it silently:

> _Contradicts docs/explanation/work-loop.md, but worth reopening because…_
