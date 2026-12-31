import test from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, mkdir, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { loadProject } from "./project.mjs";
import { loadContext } from "./context.mjs";
import { fingerprint } from "./provenance.mjs";
import { report, markdown } from "./report.mjs";
import { glossarySource } from "./glossary.mjs";

async function fixture(t) {
  const root = await mkdtemp(join(tmpdir(), "kb-localization-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const save = async (path, value) => {
    await mkdir(dirname(join(root, path)), { recursive: true });
    await writeFile(join(root, path), JSON.stringify(value));
  };
  const project = {
    schemaVersion: 1,
    sourceLocale: "en-US",
    catalogs: [{ id: "web", pattern: "messages/{locale}.json" }],
    locales: [
      { locale: "en-US", catalogLocale: "en", status: "source" },
      { locale: "fr-CA", catalogLocale: "fr-CA", status: "planned" },
    ],
  };
  await save("localization/project.json", project);
  await save("web/project.inlang/settings.json", { baseLocale: "en", locales: ["en"] });
  await save("localization/actors.json", { person: { kind: "human", name: "Test contributor" } });
  await save("localization/batches.json", {});
  await save("messages/en.json", { greeting: "Hello {name}" });
  await save("localization/glossary.json", {
    schemaVersion: 2,
    sourceLocale: "en-US",
    revision: "fixture-1",
    terms: {},
  });
  await save("localization/context.json", { schemaVersion: 1, messages: {} });
  return { root, save, project };
}

test("project reports planned locales without manufacturing target catalogs or reviews", async (t) => {
  const f = await fixture(t);
  const project = await loadProject(f.root);
  const context = await loadContext(f.root, project);
  const data = report(project, context);
  assert.equal(data.contributionsOpen, false);
  assert.equal(data.locales[1].missing, 1);
  assert.equal(data.locales[1].reviewed, 0);
  assert.equal(data.context.illustrated, 0);
  assert.equal(markdown(data).includes("fr-CA | planned"), true);
});

test("new target files cannot bypass provenance checks", async (t) => {
  const f = await fixture(t);
  await f.save("messages/fr-CA.json", { greeting: "Bonjour {name}" });
  await assert.rejects(loadProject(f.root), /no provenance/);
});

test("Paraglide cannot enable undeclared or planned target locales", async (t) => {
  const f = await fixture(t);
  await f.save("web/project.inlang/settings.json", { baseLocale: "en", locales: ["en", "fr"] });
  await assert.rejects(loadProject(f.root), /runtime locale/);
  await f.save("web/project.inlang/settings.json", { baseLocale: "en", locales: ["en", "fr-CA"] });
  await assert.rejects(loadProject(f.root), /runtime locale/);
});

test("catalog paths cannot escape the repository", async (t) => {
  const f = await fixture(t);
  f.project.catalogs[0].pattern = "../messages/{locale}.json";
  await f.save("localization/project.json", f.project);
  await assert.rejects(loadProject(f.root), /outside repository/);
});

test("glossary approval is bound to the definition and translated text", async (t) => {
  const f = await fixture(t);
  const concept = {
    source: "Player",
    partOfSpeech: "noun",
    domain: "players",
    availability: "current",
    definition: "Physical audio device",
    avoid: ["A person"],
    aliases: [],
    messages: ["web.greeting"],
    translations: {},
  };
  const sourceHash = fingerprint(glossarySource(concept));
  const targetHash = fingerprint("Lecteur");
  concept.translations["fr-CA"] = {
    text: "Lecteur",
    status: "approved",
    provenance: {
      origin: "human",
      actor: "person",
      sourceHash,
      targetHash,
      editors: [],
      review: { actor: "person", locale: "fr-CA", date: "2026-11-18", sourceHash, targetHash },
    },
  };
  const glossary = {
    schemaVersion: 2,
    sourceLocale: "en-US",
    revision: "fixture-1",
    terms: { player: concept },
  };
  await f.save("localization/glossary.json", glossary);
  const project = await loadProject(f.root);
  await loadContext(f.root, project);
  concept.definition = "Changed meaning";
  await f.save("localization/glossary.json", glossary);
  await assert.rejects(loadContext(f.root, project), /approval is outdated/);
});

test("context rejects unknown messages and non-synthetic images", async (t) => {
  const f = await fixture(t);
  const entry = { description: "Greeting", locations: [], glossary: [], screenshots: [] };
  await f.save("localization/context.json", {
    schemaVersion: 1,
    messages: { "web.missing": entry },
  });
  const project = await loadProject(f.root);
  await assert.rejects(loadContext(f.root, project), /unknown context message/);
  entry.screenshots.push({ synthetic: false });
  await f.save("localization/context.json", {
    schemaVersion: 1,
    messages: { "web.greeting": entry },
  });
  await assert.rejects(loadContext(f.root, project), /synthetic fixtures/);
});
