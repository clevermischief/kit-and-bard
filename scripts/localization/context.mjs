import { object, text, requireThat, hash } from "./provenance.mjs";
import { json, localFile } from "./project.mjs";
import { validateGlossary } from "./glossary.mjs";

export async function loadContext(root, project) {
  const glossary = await json(root, "localization/glossary.json");
  const terms = validateGlossary(glossary, project);
  const context = await json(root, "localization/context.json");
  requireThat(context.schemaVersion === 1, "unsupported context schema");
  for (const [id, entry] of Object.entries(object(context.messages, "context messages"))) {
    requireThat(id in project.source, `${id}: unknown context message`);
    text(entry.description, id);
    requireThat(
      Array.isArray(entry.glossary) &&
        Array.isArray(entry.locations) &&
        Array.isArray(entry.screenshots),
      `${id}: incomplete context`,
    );
    for (const term of entry.glossary)
      requireThat(term in terms, `${id}: unknown glossary term ${term}`);
    for (const path of entry.locations) await localFile(root, path);
    for (const shot of entry.screenshots) {
      object(shot, id);
      requireThat(shot.synthetic === true, `${id}: screenshots must use synthetic fixtures`);
      requireThat(
        shot.locale === "en-US" || project.locales.some((locale) => locale.locale === shot.locale),
        `${id}: unknown screenshot locale`,
      );
      text(shot.revision, id);
      text(shot.state, id);
      requireThat(
        Number.isInteger(shot.width) &&
          shot.width > 0 &&
          Number.isInteger(shot.height) &&
          shot.height > 0,
        `${id}: missing viewport`,
      );
      hash(shot.sourceHash, id);
      await localFile(root, shot.path);
    }
  }
  return { glossary, context };
}
