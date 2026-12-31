import { readFile, access } from "node:fs/promises";
import { resolve, relative, isAbsolute } from "node:path";
import {
  object,
  text,
  requireThat,
  validateActors,
  fingerprint,
  summarize,
  sourceCounts,
} from "./provenance.mjs";

export async function json(root, path) {
  return JSON.parse(await readFile(resolve(root, path), "utf8"));
}

export async function optionalJSON(root, path) {
  try {
    return await json(root, path);
  } catch (error) {
    if (error.code === "ENOENT") return {};
    throw error;
  }
}

export async function localFile(root, path) {
  text(path, "repository path");
  const destination = resolve(root, path);
  const inside = relative(root, destination);
  requireThat(!inside.startsWith("..") && !isAbsolute(inside), `${path}: outside repository`);
  await access(destination);
}

function catalogEntries(raw, catalog) {
  const result = {};
  for (const [key, value] of Object.entries(object(raw, catalog))) {
    if (key === "$schema") continue;
    text(value, `${catalog}.${key} (only flat string catalogs are supported by this foundation)`);
    result[`${catalog}.${key}`] = value;
  }
  return result;
}

async function loadCatalogs(root, project, storageLocale, optional) {
  const combined = {};
  for (const catalog of project.catalogs) {
    const path = catalog.pattern.replace("{locale}", storageLocale);
    const raw = optional ? await optionalJSON(root, path) : await json(root, path);
    Object.assign(combined, catalogEntries(raw, catalog.id));
  }
  return combined;
}

function validateProject(project) {
  requireThat(
    project.schemaVersion === 1 && project.sourceLocale === "en-US",
    "unsupported localization project",
  );
  requireThat(
    Array.isArray(project.locales) && Array.isArray(project.catalogs),
    "missing locale/catalog list",
  );
  const codes = project.locales.map((locale) => locale.locale);
  requireThat(new Set(codes).size === codes.length, "duplicate locale");
  requireThat(
    new Set(project.locales.map((locale) => locale.catalogLocale)).size === codes.length,
    "catalog locale aliases must be unique",
  );
  for (const locale of project.locales) {
    requireThat(
      Intl.getCanonicalLocales(locale.locale)[0] === locale.locale,
      "use canonical BCP 47 locale tags",
    );
    requireThat(
      ["source", "planned", "beta", "reviewed"].includes(locale.status),
      "unknown locale status",
    );
    requireThat(/^[A-Za-z0-9-]+$/.test(locale.catalogLocale), "invalid catalog locale");
    requireThat(
      (locale.status === "source") === (locale.locale === project.sourceLocale),
      "only en-US is the source",
    );
  }
  requireThat(codes.includes(project.sourceLocale), "missing source locale");
  const ids = project.catalogs.map((catalog) => catalog.id);
  requireThat(new Set(ids).size === ids.length, "duplicate catalog");
  for (const catalog of project.catalogs) {
    requireThat(/^[a-z]+$/.test(catalog.id), "invalid catalog id");
    requireThat(
      typeof catalog.pattern === "string" && catalog.pattern.split("{locale}").length === 2,
      "invalid catalog pattern",
    );
    requireThat(
      !isAbsolute(catalog.pattern) && !catalog.pattern.split(/[\\/]/).includes(".."),
      "catalog path outside repository",
    );
  }
}

export async function loadProject(root) {
  const project = await json(root, "localization/project.json");
  validateProject(project);
  const runtime = await json(root, "web/project.inlang/settings.json");
  const sourceLocale = project.locales.find((locale) => locale.status === "source");
  requireThat(
    runtime.baseLocale === sourceLocale.catalogLocale,
    "Paraglide source differs from the locale registry",
  );
  requireThat(
    Array.isArray(runtime.locales) && runtime.locales.includes(runtime.baseLocale),
    "Paraglide needs its source locale",
  );
  for (const code of runtime.locales) {
    const declared = project.locales.find((locale) => locale.catalogLocale === code);
    requireThat(
      declared && declared.status !== "planned",
      `${code}: runtime locale has no active provenance registry entry`,
    );
  }
  const actors = object(await json(root, "localization/actors.json"), "actors");
  const batches = object(await json(root, "localization/batches.json"), "batches");
  const localeCodes = project.locales.map((locale) => locale.locale);
  validateActors(actors, batches, localeCodes);
  const source = await loadCatalogs(root, project, sourceLocale.catalogLocale, false);
  const locales = [];
  for (const locale of project.locales) {
    if (locale.status === "source") {
      locales.push({ ...locale, ...sourceCounts(Object.keys(source).length), actors: [] });
      continue;
    }
    const target = await loadCatalogs(root, project, locale.catalogLocale, true);
    const metadata = await optionalJSON(root, `localization/translations/${locale.locale}.json`);
    const records = object(metadata, locale.locale);
    const counts = summarize(locale.locale, source, target, records, {
      actors,
      batches,
      localeCodes,
    });
    if (locale.status === "planned")
      requireThat(
        counts.translated === 0,
        `${locale.locale}: translated locales must be beta or reviewed`,
      );
    if (locale.status === "reviewed")
      requireThat(
        counts.reviewed === counts.total,
        `${locale.locale}: reviewed status requires current human review of every message`,
      );
    const actorIDs = new Set(
      Object.values(records).flatMap((record) => [
        record.actor,
        ...record.editors,
        ...(record.review ? [record.review.actor] : []),
      ]),
    );
    locales.push({
      ...locale,
      ...counts,
      actors: [...actorIDs].sort().map((id) => ({ id, ...actors[id] })),
    });
  }
  const hashes = Object.fromEntries(
    Object.entries(source)
      .sort(([a], [b]) => a.localeCompare(b, "en-US"))
      .map(([id, value]) => [id, fingerprint(value)]),
  );
  return { project, source, locales, hashes, actors, batches, localeCodes };
}
