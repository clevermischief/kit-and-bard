import { createHash } from "node:crypto";

export const ORIGINS = ["human", "ai", "machine", "unknown"];

export function fingerprint(text) {
  return createHash("sha256").update(text, "utf8").digest("hex");
}

export function requireThat(condition, message) {
  if (!condition) throw new Error(message);
}

export function object(value, label) {
  requireThat(
    value !== null && typeof value === "object" && !Array.isArray(value),
    `${label}: expected object`,
  );
  return value;
}

export function text(value, label) {
  requireThat(
    typeof value === "string" && value.trim().length > 0,
    `${label}: expected nonempty text`,
  );
  return value;
}

export function hash(value, label) {
  requireThat(
    typeof value === "string" && /^[a-f0-9]{64}$/.test(value),
    `${label}: expected SHA-256`,
  );
}

function fields(value, allowed, label) {
  for (const key of Object.keys(value))
    requireThat(allowed.includes(key), `${label}: unexpected field ${key}`);
}

export function placeholders(message) {
  return [...message.matchAll(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g)].map((match) => match[1]).sort();
}

export function validateActors(actors, batches, locales) {
  for (const [id, actor] of Object.entries(actors)) {
    object(actor, id);
    fields(actor, ["kind", "name", "provider", "model", "versionKind"], id);
    requireThat(ORIGINS.includes(actor.kind), `${id}: unknown actor kind`);
    text(actor.name, id);
    if (actor.kind === "ai" || actor.kind === "machine") {
      text(actor.provider, id);
      text(actor.model, id);
      requireThat(
        ["exact", "alias", "unknown"].includes(actor.versionKind),
        `${id}: missing model version precision`,
      );
    }
  }
  for (const [id, batch] of Object.entries(batches)) {
    object(batch, id);
    const actor = actors[batch.actor];
    requireThat(
      actor && ["ai", "machine"].includes(actor.kind),
      `${id}: batch needs an automated actor`,
    );
    requireThat(batch.sourceLocale === "en-US", `${id}: batch source must be en-US`);
    requireThat(
      Array.isArray(batch.locales) && batch.locales.length > 0,
      `${id}: missing batch locales`,
    );
    for (const locale of batch.locales)
      requireThat(locales.includes(locale), `${id}: unknown batch locale`);
    validDate(batch.date, id);
    text(batch.instructionsRevision, id);
    text(batch.glossaryRevision, id);
  }
}

function validDate(value, label) {
  text(value, label);
  requireThat(
    /^\d{4}-\d{2}-\d{2}$/.test(value) && new Date(value).toISOString().slice(0, 10) === value,
    `${label}: invalid date`,
  );
}

function validateAdaptation(record, resources, locale, id) {
  const parent = object(record.derivedFrom, id);
  requireThat(
    parent.locale !== locale && resources.localeCodes?.includes(parent.locale),
    `${id}: invalid adaptation locale`,
  );
  hash(parent.sourceHash, id);
  hash(parent.targetHash, id);
  requireThat(parent.sourceHash === record.sourceHash, `${id}: adaptation source revision differs`);
}

function validateReplacement(record, resources, locale, id) {
  const prior = object(record.replacesAI, id);
  fields(prior, ["id", "locale", "sourceHash", "targetHash", "batch", "derivedFrom"], id);
  requireThat(record.origin === "human", `${id}: only a human draft can replace AI`);
  requireThat(prior.id === id, `${id}: replacement message differs`);
  requireThat(prior.locale === locale, `${id}: replacement locale differs`);
  hash(prior.sourceHash, id);
  hash(prior.targetHash, id);
  requireThat(prior.targetHash !== record.targetHash, `${id}: replacement has the same text`);
  text(prior.batch, id);
  if (prior.derivedFrom !== undefined) validateAdaptation(prior, resources, locale, id);
  const draftedLocale = prior.derivedFrom?.locale ?? locale;
  const batch = resources.batches[prior.batch];
  requireThat(
    batch?.locales?.includes(draftedLocale) && resources.actors[batch.actor]?.kind === "ai",
    `${id}: replacement must reference an AI batch for this locale`,
  );
}

export function validateRecord(record, resources, locale, id) {
  object(record, id);
  requireThat(ORIGINS.includes(record.origin), `${id}: unknown origin`);
  requireThat(
    resources.actors[record.actor]?.kind === record.origin,
    `${id}: actor kind differs from origin`,
  );
  hash(record.sourceHash, id);
  hash(record.targetHash, id);
  if (record.replacesAI !== undefined) validateReplacement(record, resources, locale, id);
  if (record.derivedFrom !== undefined) validateAdaptation(record, resources, locale, id);
  if (record.origin === "ai" || record.origin === "machine") {
    const batch = resources.batches[record.batch];
    const draftedLocale = record.derivedFrom?.locale ?? locale;
    requireThat(
      batch?.actor === record.actor && batch.locales.includes(draftedLocale),
      `${id}: missing or mismatched generation batch`,
    );
  }
  requireThat(Array.isArray(record.editors), `${id}: missing editor list`);
  for (const editor of record.editors)
    requireThat(Object.hasOwn(resources.actors, editor), `${id}: unknown editor`);
  if (record.review !== null) {
    const review = object(record.review, id);
    requireThat(
      resources.actors[review.actor]?.kind === "human",
      `${id}: only a person can approve a translation`,
    );
    requireThat(review.locale === locale, `${id}: review belongs to another locale`);
    validDate(review.date, id);
    hash(review.sourceHash, id);
    hash(review.targetHash, id);
  }
}

export function approvalCurrent(record, sourceHash) {
  return record.review?.sourceHash === sourceHash && record.review.targetHash === record.targetHash;
}

function emptyCounts(total) {
  return {
    total,
    translated: 0,
    current: 0,
    outdated: 0,
    missing: total,
    reviewed: 0,
    aiEdited: 0,
    aiReplaced: 0,
    origins: Object.fromEntries(ORIGINS.map((origin) => [origin, 0])),
  };
}

export function summarize(locale, source, target, records, resources) {
  const counts = emptyCounts(Object.keys(source).length);
  for (const id of Object.keys(records))
    requireThat(id in target && id in source, `${id}: orphan provenance record`);
  for (const [id, translated] of Object.entries(target)) {
    requireThat(id in source, `${id}: unknown source message`);
    text(translated, id);
    const record = records[id];
    requireThat(record, `${id}: translation has no provenance`);
    validateRecord(record, resources, locale, id);
    requireThat(
      record.targetHash === fingerprint(translated),
      `${id}: translation changed without updating provenance`,
    );
    requireThat(
      JSON.stringify(placeholders(source[id])) === JSON.stringify(placeholders(translated)),
      `${id}: placeholders differ`,
    );
    counts.translated++;
    counts.missing--;
    const current = record.sourceHash === fingerprint(source[id]);
    if (!current) {
      counts.outdated++;
      continue;
    }
    counts.current++;
    counts.origins[record.origin]++;
    if (
      record.origin === "ai" &&
      record.editors.some((key) => resources.actors[key].kind === "human")
    )
      counts.aiEdited++;
    if (record.replacesAI) counts.aiReplaced++;
    if (approvalCurrent(record, record.sourceHash)) counts.reviewed++;
  }
  return counts;
}

export function sourceCounts(total) {
  // Source authorship is deliberately not inferred from Git authors or coding-agent commits.
  return { ...emptyCounts(total), translated: total, current: total, missing: 0 };
}
