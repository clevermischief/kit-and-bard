# Translation instructions

Revision: 2026-11-18.1

Translate the supplied Kit & Bard messages from English (United States) to the
specified BCP 47 locale. This interface is for adults managing household audio
players. Use the glossary, message explanations, code usage and synthetic UI images
provided with the batch. Ask for missing context or flag uncertainty rather than
inventing behavior.

- Produce clear standard written language suitable for a calm family dashboard.
  Avoid slang and idioms. Specify the regional form of address consistently.
- Preserve the meaning and consequence of every action. Distinguish Archive from
  Delete, chapter from track, routine from hardware alarm, and automatic remembering
  from a saved listening position.
- Preserve message IDs and every named placeholder exactly, including repeated
  occurrences. Do not translate placeholders, URLs, code identifiers or product names.
- Translate whole messages. Do not assemble sentences by translating fragments.
  Consider the context of short labels such as Play, Link and Remove.
- Use regional wording for the requested locale. Shared French text is a starting
  point for Canada, not evidence of Canadian French review. Do not add regional slang.
- Check the screenshot for surrounding controls and available space. Do not shorten
  away information about deletion, account access, schedule timing or uncertainty.
- Return catalog text separately from notes and provenance. Do not add explanatory
  prose or metadata inside the runtime translation files.
- Flag ambiguous English and propose glossary changes separately. New translated
  glossary entries remain drafts until a person approves their exact revision.
- Never claim human review or identify an exact model version that was not available.
  Record the actual provider/model identifier and whether it is an exact version,
  an alias, or unknown. Keep automated drafting and subsequent human editing distinct.
- Preserve existing reviewed corrections. Submit a focused diff; do not regenerate
  unrelated strings. No household content, private screenshots or credentials belong
  in translation inputs, repository records or provider logs.

For each generated batch record the actor, locale(s), date, this instruction
revision and glossary revision. For every message record the English and translated
UTF-8 SHA-256 fingerprints, draft origin, actor and batch. Human approval starts
as `null`; an automated second pass can suggest fixes but cannot create approval.

The baseline catalogs are flat JSON strings. Do not introduce plural/variant
structures until the Paraglide/Weblate compatibility fixture supports them. Flag
messages needing such a structure for a separate source change.
