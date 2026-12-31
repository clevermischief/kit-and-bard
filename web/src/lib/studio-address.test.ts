import { describe, expect, it } from "vitest";
import { studioAddress, studioView, type StudioView } from "./studio-address";

describe("Studio addresses", () => {
  it("reads a draft, a new card and each panel", () => {
    expect(studioView("/studio?draft=7")).toEqual({ kind: "draft", id: 7 });
    expect(studioView("/studio?draft=new")).toEqual({ kind: "draft", id: 0 });
    expect(studioView("/studio?show=icons")).toEqual({ kind: "panel", panel: "icons" });
    expect(studioView("/studio?show=files")).toEqual({ kind: "panel", panel: "files" });
    expect(studioView("/studio?show=cards")).toEqual({ kind: "panel", panel: "cards" });
  });

  it("opens the first page for anything it does not know", () => {
    for (const address of [
      "/studio",
      "/studio?draft=0",
      "/studio?draft=-3",
      "/studio?draft=7x",
      "/studio?draft=1e3",
      "/studio?draft=99999999999999999999",
      "/studio?show=settings",
      "/studio?show=",
    ])
      expect(studioView(address), address).toEqual({ kind: "home" });
  });

  it("names a draft before a panel when an address has both", () => {
    expect(studioView("/studio?show=icons&draft=4")).toEqual({ kind: "draft", id: 4 });
  });

  it("writes an address that reads back as the same view", () => {
    const views: StudioView[] = [
      { kind: "home" },
      { kind: "draft", id: 0 },
      { kind: "draft", id: 12 },
      { kind: "panel", panel: "icons" },
      { kind: "panel", panel: "files" },
      { kind: "panel", panel: "cards" },
    ];
    for (const view of views) expect(studioView(studioAddress(view))).toEqual(view);
    expect(studioAddress({ kind: "draft", id: 0 })).toBe("/studio?draft=new");
    expect(studioAddress({ kind: "home" })).toBe("/studio");
  });
});
