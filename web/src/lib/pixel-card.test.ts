import { afterEach, describe, expect, it, vi } from "vitest";
import type { BuilderDraftView } from "./api/types.gen";
import { chapterImage, parseTarget, pixelPath, useIconOn } from "./pixel-card";

function view(revision: number, titles: string[], icon = ""): BuilderDraftView {
  return {
    id: 7,
    revision,
    updated_at: 1,
    edit_card_id: "",
    cover_image: "",
    card_cover: "",
    add_failed: "",
    plan: [],
    problems: [],
    draft: {
      title: "Bedtime",
      loudnorm: false,
      items: titles.map((title, i) => (i === 0 && icon ? { title, icon } : { title })),
    },
    icons: icon ? [{ icon, url: "/api/v1/artwork/moon" }] : [],
  };
}

describe("pixel lab on a draft", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("reads and writes the address", () => {
    expect(parseTarget("7", "2")).toEqual({ draft: 7, chapter: 2 });
    expect(parseTarget("7", "")).toEqual({ draft: 7, chapter: 1 });
    for (const [d, c] of [
      ["", "1"],
      ["0", "1"],
      ["x", "1"],
      ["7", "0"],
      ["7", "1.5"],
    ])
      expect(parseTarget(d ?? "", c ?? "")).toBeUndefined();
    expect(pixelPath({ draft: 7, chapter: 3 })).toBe("/studio/pixel?draft=7&chapter=3");
  });

  it("finds a chapter's icon image", () => {
    const v = view(1, ["One", "Two"], "yoto:#moon");
    expect(chapterImage(v, 1)).toBe("/api/v1/artwork/moon");
    expect(chapterImage(v, 2)).toBe("");
  });

  it("sets the icon with the revision, and once more on a fresh read after a conflict", async () => {
    const bodies: unknown[] = [];
    const fetch = vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "PUT") bodies.push(JSON.parse(String(init.body)));
      if (init?.method === "PUT" && bodies.length === 1)
        return new Response(JSON.stringify({ error: "draft_changed" }), { status: 409 });
      if (init?.method === "GET" || !init?.method)
        return new Response(JSON.stringify(view(5, ["One", "Two", "Three"])), { status: 200 });
      expect(path).toBe("/api/v1/builder/drafts/7");
      return new Response(JSON.stringify(view(6, ["One", "Two", "Three"])), { status: 200 });
    });
    vi.stubGlobal("fetch", fetch);
    const saved = await useIconOn(view(4, ["One", "Two"]), 2, "yoto:#new_icon");
    expect(saved.revision).toBe(6);
    expect(bodies).toHaveLength(2);
    expect(bodies[1]).toMatchObject({
      revision: 5,
      draft: {
        items: [{ title: "One" }, { title: "Two", icon: "yoto:#new_icon" }, { title: "Three" }],
      },
    });
  });

  it("refuses a chapter the builder removed", async () => {
    await expect(useIconOn(view(1, ["One"]), 3, "yoto:#x")).rejects.toMatchObject({
      code: "chapter_gone",
    });
  });
});

describe("a track as Pixel Lab's target", () => {
  it("reads the track from the address", () => {
    expect(parseTarget("7", "2", "3")).toEqual({ draft: 7, chapter: 2, track: 3 });
    expect(parseTarget("7", "2", "")).toEqual({ draft: 7, chapter: 2 });
    expect(parseTarget("7", "2", "-1")).toBeUndefined();
  });
});
