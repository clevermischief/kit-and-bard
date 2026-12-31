import { afterEach, describe, expect, it, vi } from "vitest";
import type { BuilderDraftSummary } from "./api/types.gen";
import { addedTitles, decodeDraftList, draftStatus, sawAdded, unseenAdded } from "./builder-drafts";

const limits = {
  tracks: 100,
  track_seconds: 3600,
  card_seconds: 18000,
  upload_bytes: 104857600,
  card_bytes: 524288000,
  title_max: 140,
  label_max: 12,
  max_items: 500,
};
const cover = `/api/v1/artwork/${"a".repeat(64)}/tile1`;
const row = { id: 4, revision: 2, updated_at: 1, title: "Book", items: 3, cards: 0 };

function summary(over: Partial<BuilderDraftSummary> = {}): BuilderDraftSummary {
  return {
    ...row,
    editing: false,
    cover_image: "",
    waiting: 0,
    failed: 0,
    ready: false,
    auto_add: false,
    add_failed: "",
    ...over,
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the list of drafts", () => {
  it("reads each draft's cover and how its audio stands", () => {
    const list = decodeDraftList({
      limits,
      numerals: [],
      drafts: [
        { ...row, cover_image: cover, waiting: 2, failed: 1, ready: false, auto_add: true },
        { ...row, id: 5, cover_image: "/api/v1/builder/covers/7/image", ready: true },
      ],
      added: [{ draft: 9, titles: ["Bedtime (1 of 2)", "Bedtime (2 of 2)"], at: 1800000000000 }],
    });
    expect(list.drafts[0]).toMatchObject({
      cover_image: cover,
      waiting: 2,
      failed: 1,
      ready: false,
      auto_add: true,
      add_failed: "",
    });
    expect(list.drafts[1]).toMatchObject({ ready: true, waiting: 0, auto_add: false });
    expect(addedTitles(list, 9)).toBe("Bedtime (1 of 2), Bedtime (2 of 2)");
    expect(addedTitles(list, 4)).toBeUndefined();
  });

  it("shows a draft from an older server without a cover or a status", () => {
    const list = decodeDraftList({ limits, drafts: [row] });
    expect(list.drafts[0]).toEqual(summary());
    expect(list.added).toEqual([]);
    expect(list.limits.upload_bytes).toBe(104857600);
  });

  it("refuses a cover that is not on this server, and counts that are not numbers", () => {
    const from = (extra: object) => () =>
      decodeDraftList({ limits, drafts: [{ ...row, ...extra }] });
    expect(from({ cover_image: "https://elsewhere.example/cover.png" })).toThrow();
    expect(from({ cover_image: "/api/v1/artwork/../../settings" })).toThrow();
    expect(from({ waiting: -1 })).toThrow();
    expect(from({ failed: "2" })).toThrow();
    expect(from({ ready: "yes" })).toThrow();
  });
});

describe("a draft's status line", () => {
  it("says what needs the parent before what is only waiting", () => {
    // A refusal comes first, then failed files, then files on their way, then readiness.
    const refused = draftStatus(
      summary({ add_failed: "builder_unavailable", failed: 2, waiting: 3 }),
    );
    expect(refused).toEqual({
      text: "Could not be added by itself. Open it to see why.",
      tone: "error",
    });
    const failed = draftStatus(summary({ failed: 2, waiting: 3, ready: false }));
    expect(failed).toEqual({ text: "2 files need a look.", tone: "error" });
    expect(draftStatus(summary({ failed: 1 })).text).toBe("1 file needs a look.");
    const waiting = draftStatus(summary({ waiting: 3 }));
    expect(waiting).toEqual({ text: "3 files are on their way to Yoto.", tone: "busy" });
    expect(draftStatus(summary({ waiting: 1 })).text).toBe("1 file is on its way to Yoto.");
  });

  it("says a ticked draft adds itself", () => {
    expect(draftStatus(summary({ waiting: 1, auto_add: true })).text).toBe(
      "1 file is on its way to Yoto. The card is added by itself after that.",
    );
    expect(draftStatus(summary({ ready: true, auto_add: true }))).toEqual({
      text: "Ready. The card is being added.",
      tone: "ok",
    });
  });

  it("tells a ready new card from a ready change and from an unfinished draft", () => {
    expect(draftStatus(summary({ ready: true }))).toEqual({ text: "Ready to add.", tone: "ok" });
    expect(draftStatus(summary({ ready: true, editing: true })).text).toBe("Ready to update.");
    expect(draftStatus(summary())).toEqual({ text: "Not finished.", tone: "" });
  });
});

describe("cards the server added by itself", () => {
  const added = [
    { draft: 2, titles: ["Newer"], at: 2000 },
    { draft: 1, titles: ["Older"], at: 1000 },
  ];

  function storage(): Map<string, string> {
    const kept = new Map<string, string>();
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
    });
    return kept;
  }

  it("are shown until this browser has been told of them", () => {
    storage();
    expect(unseenAdded(added)).toEqual(added);
    sawAdded(added.slice(1));
    expect(unseenAdded(added)).toEqual(added.slice(0, 1));
    sawAdded(added);
    expect(unseenAdded(added)).toEqual([]);
    // Telling it of an older card again never brings a newer one back.
    sawAdded(added.slice(1));
    expect(unseenAdded(added)).toEqual([]);
  });

  it("are shown again when the browser keeps nothing", () => {
    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    });
    expect(() => sawAdded(added)).not.toThrow();
    expect(unseenAdded(added)).toEqual(added);
  });

  it("ignores a kept value that is not a time", () => {
    storage().set("kb.studio.added-seen", "soon");
    expect(unseenAdded(added)).toEqual(added);
  });
});
