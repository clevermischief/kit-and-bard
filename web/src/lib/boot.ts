import { parseModules, type Module } from "./modules";

// The Go server injects a JSON payload into index.html (<script id="__KB_BOOT__">) so the first
// frame renders without an API round-trip. The Vite dev server
// serves the placeholder "{}", which parses to the defaults.

export interface Boot {
  edition: "community";
  modules: Module[];
  module_versions: Partial<Record<Module, string>>;
  version: string;
  source_url: string;
  license: string;
}

const DEFAULT_SOURCE_URL = "https://github.com/clevermischief/kit-and-bard";
const DEFAULT_LICENSE = "AGPL-3.0-only";

const DEFAULT_BOOT: Boot = {
  edition: "community",
  version: "dev",
  modules: ["players", "studio"],
  module_versions: {},
  source_url: DEFAULT_SOURCE_URL,
  license: DEFAULT_LICENSE,
};

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function parseModuleVersions(raw: unknown): Partial<Record<Module, string>> {
  if (!isRecord(raw)) return {};
  const result: Partial<Record<Module, string>> = {};
  if (typeof raw["players"] === "string" && raw["players"] !== "") {
    result.players = raw["players"];
  }
  if (typeof raw["studio"] === "string" && raw["studio"] !== "") {
    result.studio = raw["studio"];
  }
  return result;
}

function parseSourceURL(raw: unknown): string {
  if (typeof raw !== "string" || raw.trim() === "") return DEFAULT_SOURCE_URL;
  try {
    const parsed = new URL(raw);
    if (
      (parsed.protocol === "https:" || parsed.protocol === "http:") &&
      parsed.host !== "" &&
      parsed.username === "" &&
      parsed.password === ""
    ) {
      return parsed.toString().replace(/\/$/, "");
    }
  } catch {
    return DEFAULT_SOURCE_URL;
  }
  return DEFAULT_SOURCE_URL;
}

export function parseBoot(text: string | null | undefined): Boot {
  if (!text) return DEFAULT_BOOT;
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return DEFAULT_BOOT;
  }
  if (!isRecord(raw)) return DEFAULT_BOOT;
  return {
    edition: "community",
    modules: parseModules(raw["modules"]),
    module_versions: parseModuleVersions(raw["module_versions"]),
    version:
      typeof raw["version"] === "string" && raw["version"] !== ""
        ? raw["version"]
        : DEFAULT_BOOT.version,
    source_url: parseSourceURL(raw["source_url"]),
    license:
      typeof raw["license"] === "string" && raw["license"] !== ""
        ? raw["license"]
        : DEFAULT_LICENSE,
  };
}

export function readBoot(doc: Pick<Document, "getElementById">): Boot {
  return parseBoot(doc.getElementById("__KB_BOOT__")?.textContent);
}

export function formatVersionLine(
  boot: Pick<Boot, "version" | "modules" | "module_versions">,
  labels: { app: string; players: string; studio: string },
): string {
  const parts = [`${labels.app} ${boot.version}`];
  for (const mod of boot.modules) {
    const ver = boot.module_versions[mod];
    if (ver) {
      parts.push(`${mod === "players" ? labels.players : labels.studio} ${ver}`);
    }
  }
  return parts.join(" · ");
}
