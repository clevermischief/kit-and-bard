import test from "node:test";
import assert from "node:assert/strict";
import { fingerprint, summarize, validateActors, sourceCounts } from "./provenance.mjs";

const source = { "web.greeting": "Hello {name}", "server.alert": "Battery low" };
const target = { "web.greeting": "Bonjour {name}" };
const actors = {
  model: {
    kind: "ai",
    name: "Fixture model",
    provider: "Local fake",
    model: "fixture-v1",
    versionKind: "exact",
  },
  engine: {
    kind: "machine",
    name: "Fixture engine",
    provider: "Local fake",
    model: "fixture",
    versionKind: "alias",
  },
  person: { kind: "human", name: "Fixture reviewer" },
};
const batches = {
  batch: {
    actor: "model",
    sourceLocale: "en-US",
    locales: ["fr-CA"],
    date: "2026-11-18",
    instructionsRevision: "fixture-1",
    glossaryRevision: "fixture-1",
  },
};
const resources = { actors, batches };

function record(overrides = {}) {
  const sourceHash = fingerprint(source["web.greeting"]);
  const targetHash = fingerprint(target["web.greeting"]);
  return {
    origin: "ai",
    actor: "model",
    batch: "batch",
    sourceHash,
    targetHash,
    editors: ["person"],
    review: { actor: "person", locale: "fr-CA", date: "2026-11-18", sourceHash, targetHash },
    ...overrides,
  };
}

function rewrite(id, overrides = {}) {
  return record({
    origin: "human",
    actor: "person",
    editors: [],
    batch: undefined,
    review: null,
    targetHash: fingerprint("Salut {name}"),
    replacesAI: {
      id,
      locale: "fr-CA",
      batch: "batch",
      sourceHash: record().sourceHash,
      targetHash: record().targetHash,
      ...overrides,
    },
  });
}

test("ten drafts distinguish confirmations, edits and replacements", () => {
  const english = {};
  const french = {};
  const records = {};
  for (let i = 0; i < 10; i++) {
    const id = `web.greeting${i}`;
    english[id] = source["web.greeting"];
    french[id] = i === 6 ? "Salut {name}" : target["web.greeting"];
    if (i < 4) records[id] = record({ editors: [] });
    else if (i === 6) records[id] = rewrite(id);
    else records[id] = record({ editors: i < 6 ? ["person"] : ["engine"], review: null });
  }
  const counts = summarize("fr-CA", english, french, records, resources);
  assert.equal(counts.origins.ai, 9);
  assert.equal(counts.origins.human, 1);
  assert.equal(counts.reviewed, 4);
  assert.equal(counts.aiEdited, 2);
  assert.equal(counts.aiReplaced, 1);
  records["web.greeting6"] = record({
    origin: "human",
    actor: "person",
    batch: undefined,
    targetHash: fingerprint("Salut {name}"),
  });
  assert.equal(summarize("fr-CA", english, french, records, resources).aiReplaced, 0);
});

test("a replacement identifies a different AI text for this exact message and region", () => {
  const id = "web.greeting";
  const texts = { [id]: "Salut {name}" };
  const check = (row) => summarize("fr-CA", source, texts, { [id]: row }, resources);
  assert.throws(() => check(rewrite(id, { locale: "fr-FR" })), /replacement locale/);
  assert.throws(() => check(rewrite("web.other")), /replacement message/);
  assert.throws(() => check(rewrite(id, { targetHash: fingerprint(texts[id]) })), /same text/);
  assert.throws(() => check(rewrite(id, { batch: "unknown" })), /AI batch/);
  assert.throws(
    () => check({ ...rewrite(id), origin: "ai", actor: "model", batch: "batch" }),
    /human draft/,
  );
  const stale = summarize(
    "fr-CA",
    { [id]: "Welcome {name}" },
    texts,
    { [id]: rewrite(id) },
    resources,
  );
  assert.equal(stale.aiReplaced, 0);
  assert.equal(stale.outdated, 1);
});

test("replacing a regional adaptation preserves its original AI batch without importing approval", () => {
  const id = "web.greeting";
  const local = {
    actors,
    localeCodes: ["fr-CA", "fr-FR"],
    batches: { batch: { ...batches.batch, locales: ["fr-FR"] } },
  };
  const check = (prior) =>
    summarize("fr-CA", source, { [id]: "Salut {name}" }, { [id]: rewrite(id, prior) }, local);
  assert.throws(() => check({}), /AI batch/);
  const parent = {
    locale: "fr-FR",
    sourceHash: record().sourceHash,
    targetHash: record().targetHash,
  };
  const counts = check({ derivedFrom: parent });
  assert.equal(counts.aiReplaced, 1);
  assert.equal(counts.reviewed, 0);
  assert.throws(() => check({ derivedFrom: { ...parent, locale: "fr-CA" } }), /adaptation locale/);
});

test("review credits overlap AI draft origin; untranslated fallbacks do not count", () => {
  const counts = summarize("fr-CA", source, target, { "web.greeting": record() }, resources);
  assert.equal(counts.current, 1);
  assert.equal(counts.missing, 1);
  assert.equal(counts.origins.ai, 1);
  assert.equal(counts.origins.human, 0);
  assert.equal(counts.reviewed, 1);
});

test("source edits make translations and their approvals outdated", () => {
  const changed = { ...source, "web.greeting": "Welcome {name}" };
  const counts = summarize("fr-CA", changed, target, { "web.greeting": record() }, resources);
  assert.equal(counts.outdated, 1);
  assert.equal(counts.current, 0);
  assert.equal(counts.reviewed, 0);
  assert.equal(counts.origins.ai, 0);
});

test("editing translations requires a new fingerprint and invalidates earlier review", () => {
  const changed = { "web.greeting": "Salut {name}" };
  assert.throws(
    () => summarize("fr-CA", source, changed, { "web.greeting": record() }, resources),
    /changed without updating/,
  );
  const updated = record({ targetHash: fingerprint(changed["web.greeting"]) });
  assert.equal(
    summarize("fr-CA", source, changed, { "web.greeting": updated }, resources).reviewed,
    0,
  );
});

test("models cannot approve wording and regional approval is not inherited", () => {
  const generatedReview = record();
  generatedReview.review.actor = "model";
  assert.throws(
    () => summarize("fr-CA", source, target, { "web.greeting": generatedReview }, resources),
    /only a person/,
  );
  const regional = record();
  regional.review.locale = "fr-FR";
  assert.throws(
    () => summarize("fr-CA", source, target, { "web.greeting": regional }, resources),
    /another locale/,
  );
});

test("missing provenance, broken placeholders and orphan metadata fail validation", () => {
  assert.throws(() => summarize("fr-CA", source, target, {}, resources), /no provenance/);
  const broken = { "web.greeting": "Bonjour" };
  assert.throws(
    () =>
      summarize(
        "fr-CA",
        source,
        broken,
        { "web.greeting": record({ targetHash: fingerprint("Bonjour") }) },
        resources,
      ),
    /placeholders differ/,
  );
  assert.throws(
    () => summarize("fr-CA", source, {}, { "web.greeting": record() }, resources),
    /orphan/,
  );
});

test("automated drafts need an actor-matched generation batch for that locale", () => {
  validateActors(actors, batches, ["fr-CA"]);
  assert.throws(
    () =>
      summarize(
        "fr-CA",
        source,
        target,
        { "web.greeting": record({ batch: "absent" }) },
        resources,
      ),
    /generation batch/,
  );
  assert.throws(
    () => validateActors({ bad: { kind: "ai", name: "Incomplete model" } }, {}, []),
    /nonempty text/,
  );
  assert.throws(
    () => validateActors(actors, { bad: { ...batches.batch, locales: ["fr-FR"] } }, ["fr-CA"]),
    /unknown batch locale/,
  );
});

test("regional adaptations retain their generation batch without inheriting approval", () => {
  const adapted = record({
    review: null,
    derivedFrom: {
      locale: "fr-FR",
      sourceHash: fingerprint(source["web.greeting"]),
      targetHash: fingerprint("Bonjour {name}"),
    },
  });
  const original = {
    actors,
    localeCodes: ["en-US", "fr-FR", "fr-CA"],
    batches: { batch: { ...batches.batch, locales: ["fr-FR"] } },
  };
  const counts = summarize("fr-CA", source, target, { "web.greeting": adapted }, original);
  assert.equal(counts.origins.ai, 1);
  assert.equal(counts.reviewed, 0);
  adapted.derivedFrom.sourceHash = fingerprint("Some other English revision");
  assert.throws(
    () => summarize("fr-CA", source, target, { "web.greeting": adapted }, original),
    /adaptation source/,
  );
});

test("source history is not relabelled as human translation or human review", () => {
  const counts = sourceCounts(20);
  assert.equal(counts.current, 20);
  assert.equal(counts.reviewed, 0);
  assert.equal(
    Object.values(counts.origins).reduce((sum, count) => sum + count, 0),
    0,
  );
});
