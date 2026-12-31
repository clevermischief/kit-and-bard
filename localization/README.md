# Translation metadata

Start with [the translation guide](../docs/public/localization.md). The files here are
repository metadata, not household state and not another runtime translation
service. The generated [progress report](../docs/translation-progress.md) covers
both web text and server alerts. Public contributions are not open yet.

Keep translation strings in the existing catalogs. Add provenance in
`translations/<locale>.json` when the first target strings exist. New model runs
also need entries in `actors.json` and `batches.json`. Use `l10n:inspect` to get
exact source fingerprints and context. Never attribute existing English source
to a person or model without evidence.

`glossary.json` (schema 2) holds typed English concepts and attributed AI draft terms
for the six planned locales. Current concepts reference real source messages;
reserved vocabulary is labelled. Target terms must identify their translator and
human reviewer when approved. [The generated glossary](../docs/glossary.md) is the
readable view; [the style guide](style-guide.md) explains provisional regional choices.
`context.json`
maps messages to glossary terms, code locations and optional synthetic screenshots.

Keep glossary meanings/context in sync with user-facing copy. Bump the glossary
revision and invalidate affected approvals when meanings or preferred terms change.
Never turn an AI correction pass into human-review credit.

Run `bash scripts/npm.sh run l10n:generate`, then
`bash scripts/npm.sh run l10n:check`. No API key or external network is required.
