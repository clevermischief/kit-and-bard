# Translation style guide

Revision: 2026-11-18.1. These regional choices and the target glossary terms are AI
drafts. No native reviewer has approved them. Attribution is in `actors.json` and
`batches.json`; the exact model identifier was unavailable in this Codex session.

## English US source

Write for adults managing audio players. Use short, calm sentences and concrete
actions. Prefer active verbs. Explain what changes, where it is saved and whether
the player confirmed it. Preserve uncertainty about offline devices and hardware
support. A request being sent is different from observed playback.

Use US spelling for new source terms: color, favorite, normalize. The current UI
still contains British spellings; aliases in the glossary document them. The
glossary is not evidence that every existing sentence has had a US copy audit.

Use sentence case for ordinary labels. Button labels normally start with a verb;
settings and section labels are nouns. Keep labels concise without removing
consequences from confirmations. Do not add idioms or cute child-directed language.

## Provisional regional choices

| Locale | Address and actions | Terminology guidance |
| :-- | :-- | :-- |
| `fr-FR` | Use adult `vous` in prose; infinitives for action buttons. | Keep standard written French. Distinguish `téléverser` from `télécharger`. Review whether each term is natural in this interface before approval. |
| `fr-CA` | Use adult `vous` in prose; infinitives for action buttons. | Start from clear Canadian French, without adding spoken slang. Draft choices include `copie de sauvegarde`, `portée` and `notification poussée`; they still need Canadian review. |
| `es-ES` | Use consistent adult `tú` in prose; infinitives for action labels. | Draft terms include `icono`, `valoración` and `subir`. Keep the device meaning of `reproductor` explicit. |
| `es-US` | Use consistent adult `tú` in prose; infinitives for action labels. | Draft terms include `ícono`, `calificación` and `cargar`. US Spanish is diverse; these are proposed conventions, not a claim that all users prefer them. |
| `nl-NL` | Use adult `je` in prose; concise infinitive action labels. | Prefer clear Dutch and consistent compounds. Keep the physical-device meaning of `speler` explicit. |
| `nl-BE` | Use adult `je` in prose; concise infinitive action labels. | Use standard written Dutch. Shared wording with the Netherlands still needs its own regional review; do not invent Flemish slang to force a difference. |

Locale maintainers can change these conventions with an explanation and revision
bump. Identical terms across locales are valid; artificial variation is not a goal.
The glossary's part of speech describes the English concept, not a requirement to
copy English grammar. Apply natural target-language grammar in complete messages.

## Names, data and technical notation

Preserve `Kit & Bard`, `Studio` and `Pixel Lab` as the current named products/tools.
The Players navigation label refers to devices and may be translated. Retain the
`MYO` acronym with a localized explanation on first mention. Preserve external
service names such as ntfy, Apprise and Weblate.

Do not translate user/player/listener names, titles, actual URLs, model identifiers,
file extensions or placeholder names. Publisher-supplied book titles are data, not
dashboard copy to be silently rewritten. Keep technical identifiers such as MQTT,
DNS, HTTPS, SHA-256 and RGB intact.

Localize display dates, times and numbers through the app's formatters. Do not embed
fixed separators, 12/24-hour assumptions, currencies or timezone conversions into
translated terms. Keep numeric units and their underlying values consistent.
Do not change a device-clock action into a household-clock action through wording.

## Actions and evidence

- Archive hides a card locally; Delete removes the explicitly named object.
- Restore to library, restore image pixels and restore backup data are different
  operations. Undo is limited to the specific feature's eligible previous change.
- A card chapter and an audio track are different metadata/navigation levels.
- A notification channel is not an audio channel; an alert is not a hardware alarm.
- A routine waits, skips a step, skips an occurrence or yields to a child for
  different reasons. Preserve those distinctions.
- Save a local draft, publish a provider card and upload an icon have different
  destinations. Do not make every save sound like a remote upload.
- Player off/asleep, unreachable endpoint, unsupported feature and unknown value
  are different states. Missing evidence is not zero or a definite failure.
- Local administrator access, provider sign-in and listener profiles stay distinct.

## Maintaining the glossary

Edit `glossary.json`, not the generated `docs/glossary.md`. Each concept has a
stable ID, US source term, part of speech, meaning, distinctions, domain and actual
message references. Reserve an ID for a future concept only when it is explicitly
marked `reserved`; do not describe roadmap features as available.

When source wording changes, check the concept and its examples/context. When a
meaning or preferred target term changes, bump the glossary revision, update its
fingerprint/provenance, and return affected approvals to draft until reviewed.
Source examples are rendered from the current catalog rather than copied manually.

Target terms are not complete translated sentences. Inflect them naturally for
gender, number, articles and verbs in actual messages, while keeping their meaning
consistent. Do not treat these draft proposals as proof of native-language quality.
Finish by generating and checking the derived documents through the pinned wrapper.
