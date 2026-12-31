import { afterEach, describe, expect, it, vi } from "vitest";
import {
  decodeRelationships,
  relatedInspectorCard,
  relationshipRequest,
} from "./card-relationships";

const card = { id: "B", title: "Story", kind: "myo", position: 2, archived: false };
const view = {
  card_id: "A",
  revision: 2,
  setting: { mode: "provider", title: "", position: null },
  series_title: "Stories",
  position: 1,
  versions: [card],
  suggestions: [],
  series: [card],
  previous: [],
  next: [card],
};
afterEach(() => vi.unstubAllGlobals());

describe("card relationships", () => {
  it("validates identifiers, setting modes, bounded positions and distinct members", () => {
    expect(decodeRelationships(view, "A")).toEqual(view);
    for (const bad of [
      { ...view, card_id: "B" },
      { ...view, revision: -1 },
      { ...view, next: [{ ...card, id: "../B" }] },
      { ...view, position: 1.5 },
      { ...view, setting: { mode: "provider", title: "Unexpected", position: null } },
      { ...view, setting: { mode: "local", title: "", position: 2 } },
      { ...view, versions: [card, card] },
    ]) {
      expect(() => decodeRelationships(bad, "A")).toThrow();
    }
  });
  it("sends an explicit local edit with the expected revision and distinguishes conflicts", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response(JSON.stringify(view), { status: 200 }));
    vi.stubGlobal("fetch", fetcher);
    const change = {
      revision: 2,
      action: "link",
      target_id: "B",
      setting: { mode: "", title: "", position: null },
    };
    await relationshipRequest("A", new AbortController().signal, change);
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/cards/A/relationships",
      expect.objectContaining({
        method: "PUT",
        credentials: "same-origin",
        body: JSON.stringify(change),
      }),
    );
    fetcher.mockResolvedValue(new Response("{}", { status: 409 }));
    await expect(relationshipRequest("A", new AbortController().signal, change)).rejects.toThrow(
      "conflict",
    );
  });
  it("opens an Inspector placeholder without any playback instruction", () => {
    expect(relatedInspectorCard(card)).toMatchObject({
      id: "B",
      title: "Story",
      kind: "myo",
      cover_url: "",
    });
    expect(relatedInspectorCard(card)).not.toHaveProperty("control_revision");
  });
});
