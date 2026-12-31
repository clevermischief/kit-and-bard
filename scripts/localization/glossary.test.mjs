import test from "node:test";
import assert from "node:assert/strict";
import {
  glossarySource,
  validateGlossary,
  glossaryProgress,
  glossaryMarkdown,
} from "./glossary.mjs";
import { fingerprint } from "./provenance.mjs";

function fixture() {
  const term = {
    source: "Save",
    partOfSpeech: "verb",
    domain: "interface",
    availability: "current",
    definition: "Persist the named edit",
    avoid: ["Publish every draft"],
    aliases: [],
    messages: ["web.save"],
    translations: {},
  };
  const project = {
    source: { "web.save": "Save draft" },
    locales: [
      { locale: "en-US", status: "source" },
      { locale: "fr-CA", status: "planned" },
    ],
    actors: { model: { kind: "ai" }, person: { kind: "human" } },
    batches: { batch: { actor: "model", locales: ["fr-CA"] } },
  };
  const sourceHash = fingerprint(glossarySource(term));
  const targetHash = fingerprint("Enregistrer");
  term.translations["fr-CA"] = {
    text: "Enregistrer",
    status: "draft",
    provenance: {
      origin: "ai",
      actor: "model",
      batch: "batch",
      sourceHash,
      targetHash,
      editors: [],
      review: null,
    },
  };
  const glossary = {
    schemaVersion: 2,
    sourceLocale: "en-US",
    revision: "fixture-1",
    terms: { save: term },
  };
  return { term, project, glossary };
}

test("glossary drafts are counted separately from human approvals and app coverage", () => {
  const f = fixture();
  validateGlossary(f.glossary, f.project);
  const progress = glossaryProgress(f.glossary, f.project);
  assert.equal(progress.locales[0].current, 1);
  assert.equal(progress.locales[0].reviewed, 0);
  assert.equal(progress.locales[0].origins.ai, 1);
  const document = glossaryMarkdown(f.glossary, f.project);
  assert.match(document, /web.save.*Save draft/);
  assert.match(document, /fr-CA.*Enregistrer.*draft/);
});

test("noun-versus-verb changes invalidate the affected term's approval", () => {
  const f = fixture();
  const target = f.term.translations["fr-CA"];
  target.status = "approved";
  target.provenance.review = {
    actor: "person",
    locale: "fr-CA",
    date: "2026-11-18",
    sourceHash: target.provenance.sourceHash,
    targetHash: target.provenance.targetHash,
  };
  validateGlossary(f.glossary, f.project);
  f.term.partOfSpeech = "noun";
  assert.throws(() => validateGlossary(f.glossary, f.project), /approval is outdated/);
  target.status = "draft";
  const progress = glossaryProgress(f.glossary, f.project);
  assert.equal(progress.locales[0].outdated, 1);
  assert.equal(progress.locales[0].current, 0);
  assert.equal(progress.locales[0].reviewed, 0);
});

test("current concepts require real examples and existing source keys", () => {
  const f = fixture();
  f.term.messages = [];
  assert.throws(() => validateGlossary(f.glossary, f.project), /need source examples/);
  f.term.messages = ["web.typo"];
  assert.throws(() => validateGlossary(f.glossary, f.project), /unknown source example/);
  f.term.availability = "reserved";
  f.term.messages = [];
  validateGlossary(f.glossary, f.project);
});

test("target edits need provenance updates; an automated reviewer cannot approve terms", () => {
  const f = fixture();
  const target = f.term.translations["fr-CA"];
  target.text = "Sauvegarder";
  assert.throws(() => validateGlossary(f.glossary, f.project), /without updating provenance/);
  target.provenance.targetHash = fingerprint(target.text);
  target.provenance.review = {
    actor: "model",
    locale: "fr-CA",
    date: "2026-11-18",
    sourceHash: target.provenance.sourceHash,
    targetHash: target.provenance.targetHash,
  };
  assert.throws(() => validateGlossary(f.glossary, f.project), /only a person/);
});
