import { afterEach, describe, expect, it, vi } from "vitest";
import { createExport, decodeCatalog, decodeManifest, sectionsFor } from "./instance-export";
import type { Selection } from "./api/types.gen";

afterEach(() => vi.unstubAllGlobals());

const definitions = [
  { id: "players.settings", module: "players", kind: "settings" },
  { id: "shared.card_preferences", module: "shared", kind: "settings" },
  { id: "players.preferences", module: "players", kind: "settings" },
  { id: "players.diagnostics", module: "players", kind: "settings" },
  { id: "shared.library", module: "shared", kind: "data" },
  { id: "players.history", module: "players", kind: "data" },
  { id: "players.bookmarks", module: "players", kind: "data" },
];

const selection: Selection = { scope: "data", sections: ["players.history"] };

function manifest() {
  return {
    format: "kit-and-bard.instance-export",
    format_version: 1,
    app_version: "test",
    edition: "community",
    household: "default",
    scope: "data",
    enabled_modules: ["shared", "players"],
    consistency: "single-household-sqlite-read-transaction",
    snapshot_started_at: 1000,
    snapshot_completed_at: 1001,
    omissions: ["credentials-sessions-and-keys"],
    sections: definitions.map((section) => ({
      ...section,
      schema_version: 1,
      status: section.id === "players.history" ? "included" : "not_selected",
      rows: 0,
      bytes: section.id === "players.history" ? 2 : 0,
      sha256:
        section.id === "players.history"
          ? "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
          : "",
    })),
  };
}

describe("instance export contract", () => {
  it("accepts separated preference sections and retains schema-one manifests", () => {
    const current = manifest();
    current.sections = current.sections.map((section) =>
      section.id === "shared.card_preferences" ? { ...section, schema_version: 2 } : section,
    );
    expect(
      decodeManifest(current, selection).sections.find(
        (section) => section.id === "shared.card_preferences",
      )?.schema_version,
    ).toBe(2);
    expect(
      decodeManifest(manifest(), selection).sections.find(
        (section) => section.id === "shared.card_preferences",
      )?.schema_version,
    ).toBe(1);
    const catalog = decodeCatalog({
      format_version: 1,
      enabled_modules: ["shared", "players"],
      sections: [
        ...definitions,
        { id: "players.remember_settings", module: "players", kind: "settings" },
      ],
    });
    expect(catalog.sections.some((section) => section.id === "players.remember_settings")).toBe(
      true,
    );
    // History is schema 2 since it dropped gap rows; other sections stay on 1.
    current.sections = current.sections.map((section) =>
      section.id === "players.history" ? { ...section, schema_version: 2 } : section,
    );
    expect(
      decodeManifest(current, selection).sections.find(
        (section) => section.id === "players.history",
      )?.schema_version,
    ).toBe(2);
    current.sections = current.sections.map((section) =>
      section.id === "players.bookmarks" ? { ...section, schema_version: 2 } : section,
    );
    expect(() => decodeManifest(current, selection)).toThrow();
  });
  it("keeps scope choices separate and rejects unsupported/duplicate sections", () => {
    const catalog = decodeCatalog({
      format_version: 1,
      enabled_modules: ["shared", "players"],
      sections: definitions,
    });
    expect(sectionsFor(catalog, "data").map((section) => section.id)).toEqual([
      "shared.library",
      "players.history",
      "players.bookmarks",
    ]);
    expect(sectionsFor(catalog, "settings")).toHaveLength(4);
    for (const sections of [
      [...definitions, definitions[0]],
      [{ id: "studio.projects", module: "studio", kind: "data" }],
    ]) {
      expect(() => decodeCatalog({ ...catalog, sections })).toThrow();
    }
    expect(() => decodeCatalog({ ...catalog, format_version: 2 })).toThrow();
  });

  it("validates manifest versions, checksums and selected sections", () => {
    expect(decodeManifest(manifest(), selection).sections).toHaveLength(7);
    expect(() => decodeManifest({ ...manifest(), format_version: 2 }, selection)).toThrow();
    expect(() =>
      decodeManifest(manifest(), { scope: "data", sections: ["shared.library"] }),
    ).toThrow();
    const bad = manifest();
    bad.sections = bad.sections.map((section) =>
      section.id === "players.history" ? { ...section, sha256: "invalid" } : section,
    );
    expect(() => decodeManifest(bad, selection)).toThrow();
  });

  it("posts the exact scope/sections and returns the downloaded bundle", async () => {
    const body = JSON.stringify({ manifest: manifest(), sections: { "players.history": [] } });
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response(body, { headers: { "Content-Type": "application/json" } }));
    vi.stubGlobal("fetch", fetcher);
    const controller = new AbortController();
    const result = await createExport(selection, controller.signal);
    expect(await result.blob.text()).toBe(body);
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/instance/export",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(selection),
        signal: controller.signal,
      }),
    );
  });

  it("distinguishes oversized, busy and failed responses without displaying server text", async () => {
    for (const [status, code] of [
      [413, "export_too_large"],
      [429, "export_busy"],
      [503, "export_failed"],
    ] as const) {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValue(new Response("private upstream error", { status })),
      );
      await expect(createExport(selection, new AbortController().signal)).rejects.toThrow(code);
    }
  });
});

describe("owner snapshot boundaries", () => {
  it("accepts independent owner intervals and filtered library-only catalogs", () => {
    const current = {
      ...manifest(),
      consistency: "independent-owner-sqlite-read-transactions",
      owner_snapshots: [
        { owner: "players", started_at: 1000, completed_at: 1001 },
        { owner: "shared", started_at: 1000, completed_at: 1001 },
      ],
    };
    expect(decodeManifest(current, selection).owner_snapshots).toHaveLength(2);
    const sharedSelection = { scope: "data", sections: ["shared.library"] };
    const shared = {
      ...current,
      enabled_modules: ["shared"],
      owner_snapshots: [current.owner_snapshots[1]],
      sections: current.sections
        .filter((section) => section.module === "shared")
        .map((section) => ({
          ...section,
          status: section.id === "shared.library" ? "included" : "not_selected",
          sha256:
            section.id === "shared.library"
              ? "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
              : "",
        })),
    };
    expect(decodeManifest(shared, sharedSelection).enabled_modules).toEqual(["shared"]);
    expect(() =>
      decodeManifest({ ...shared, sections: current.sections }, sharedSelection),
    ).toThrow();
  });

  it("rejects missing, duplicate, extra, reversed and out-of-range owner intervals", () => {
    const players = { owner: "players", started_at: 1000, completed_at: 1001 };
    const shared = { ...players, owner: "shared" };
    for (const owner_snapshots of [
      [],
      [players],
      [players, players],
      [players, shared, { ...players, owner: "account" }],
      [players, { ...shared, started_at: 999 }],
      [players, { ...shared, completed_at: 1002 }],
      [players, { ...shared, completed_at: 999 }],
    ]) {
      expect(() =>
        decodeManifest(
          {
            ...manifest(),
            consistency: "independent-owner-sqlite-read-transactions",
            owner_snapshots,
          },
          selection,
        ),
      ).toThrow();
    }
    expect(() =>
      decodeManifest(
        { ...manifest(), consistency: "independent-owner-sqlite-read-transactions" },
        selection,
      ),
    ).toThrow();
    expect(() =>
      decodeManifest({ ...manifest(), owner_snapshots: [players, shared] }, selection),
    ).toThrow();
  });
});
