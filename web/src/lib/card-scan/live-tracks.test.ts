import { describe, expect, it } from "vitest";
import { windowFor, type Look } from "./follow";
import { tracker, type Step } from "./live-tracks";
import type { Crop } from "./photo";
import { still, type PlaneMap } from "./quad";

const corners = (left: number, top: number) => [
  { x: left, y: top },
  { x: left + 20, y: top },
  { x: left + 20, y: top + 30 },
  { x: left, y: top + 30 },
];
function face(via: string, left: number, id?: string, candidates?: string[]): Crop {
  return {
    left,
    right: left + 20,
    top: 10,
    bottom: 40,
    corners: corners(left, 10),
    via,
    evidence: { points: 40, whole: 0.9, distinct: 0.9 },
    ...(id ? { verifiedID: id } : {}),
    ...(candidates ? { candidates } : {}),
  };
}
const held = (left: number, distinct = 0.9): Look => ({
  found: { corners: corners(left, 10), points: 30, whole: distinct, distinct },
  detail: 600,
});
const missed: Look = { found: null, detail: 600 };
const step = (key: string, look: Look, placed = 0): Step[] => [{ key, placed, look }];
const slide = (x: number): PlaneMap => [1, 0, x, 0, 1, 0, 0, 0, 1];
// One camera frame: how the picture moved, and corners followed under the card at 10..30 by 10..40.
const frame = (shift: PlaneMap | null, moving = 1) => ({
  shift,
  corners: new Float32Array([
    12,
    12,
    moving,
    18,
    20,
    moving,
    25,
    30,
    moving,
    14,
    35,
    moving,
    28,
    15,
    moving,
  ]),
});

describe("live tracks", () => {
  it("confirms a card after one search and two agreeing looks", () => {
    const state = tracker(() => 0);
    expect(state.seen([face("cover-a", 10, "one")], true).fresh).toEqual(["cover-a"]);
    expect(state.followed(step("cover-a", held(11))).ready).toEqual([]);
    const ready = state.followed(step("cover-a", held(12))).ready;
    expect(ready.map((t) => t.id)).toEqual(["one"]);
    expect(state.marks()[0]?.state).toBe("sure");
    // It is announced once.
    expect(state.followed(step("cover-a", held(13))).ready).toEqual([]);
  });
  it("does not confirm a card whose followed picture disagrees", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    for (let n = 0; n < 6; n++)
      expect(state.followed(step("cover-a", held(10, 0.4))).ready).toEqual([]);
    expect(state.marks()[0]?.state).toBe("seen");
  });
  it("lets go of a card after four misses, later for a confirmed one, and takes it back when found again", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true);
    for (let n = 0; n < 3; n++) expect(state.followed(step("cover-a", missed)).dropped).toEqual([]);
    expect(state.followed(step("cover-a", missed)).dropped).toEqual(["cover-a"]);
    expect(state.seen([face("cover-a", 40, "one")], true).fresh).toEqual(["cover-a"]);
    state.followed(step("cover-a", held(40)));
    state.followed(step("cover-a", held(40)));
    for (let n = 0; n < 5; n++) expect(state.followed(step("cover-a", missed)).dropped).toEqual([]);
    expect(state.followed(step("cover-a", missed)).dropped).toEqual(["cover-a"]);
  });
  it("keeps a close match once it has held steady, and prefers an identified card", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-sibling", 10, undefined, ["one", "two"])], true);
    for (let n = 0; n < 3; n++) state.followed(step("cover-sibling", held(10, 0.4)));
    expect(state.followed(step("cover-sibling", held(10, 0.4))).ready.map((t) => t.id)).toEqual([
      "",
    ]);
    const merged = state.seen([face("cover-true", 10, "one")], true);
    expect(merged.dropped).toEqual(["cover-sibling"]);
    expect(merged.fresh).toEqual(["cover-true"]);
  });
  it("does not follow a printed card that matches no cover closely", () => {
    const state = tracker(() => 0);
    expect(state.seen([face("cover-far", 10)], true).fresh).toEqual([]);
    expect(state.tracks.size).toBe(0);
  });
  it("still confirms on a second sighting when nothing can follow", () => {
    const state = tracker(() => 0);
    expect(state.seen([face("cover-a", 10, "one")], false).ready).toEqual([]);
    expect(state.seen([face("cover-a", 12, "one")], false).ready.map((t) => t.id)).toEqual(["one"]);
  });
  it("has the follower look at unconfirmed cards first and gives every card its turn", () => {
    const state = tracker(() => 0);
    state.seen(
      [face("cover-a", 0, "one"), face("cover-b", 25, "two"), face("cover-c", 50, "three")],
      true,
      still,
    );
    state.followed(step("cover-a", held(0)));
    state.followed(step("cover-a", held(0)));
    expect(state.wanted(2).map((t) => t.key)).toEqual(["cover-b", "cover-c"]);
    for (const key of ["cover-b", "cover-c"])
      for (let n = 0; n < 2; n++) state.followed(step(key, held(key === "cover-b" ? 25 : 50)));
    // All confirmed: whoever has waited longest goes first.
    expect(state.wanted(2).map((t) => t.key)).toEqual(["cover-a", "cover-b"]);
    expect(state.wanted(2).map((t) => t.key)).toEqual(["cover-c", "cover-a"]);
  });
});

describe("live tracks and camera motion", () => {
  it("moves every outline with the camera and drops a card that leaves the view", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    expect(state.moved(frame(slide(5)))).toEqual([]);
    expect(state.marks()[0]?.corners[0]).toEqual({ x: 15, y: 10 });
    expect(state.moved(frame(slide(120)))).toEqual(["cover-a"]);
  });
  it("carries a search or follow answer from its frame to the present one", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, slide(30));
    expect(state.marks()[0]?.corners[0]).toEqual({ x: 40, y: 10 });
    state.followed(step("cover-a", held(40)), { since: slide(6) });
    expect(state.marks()[0]?.corners[0]).toEqual({ x: 46, y: 10 });
  });
  it("lets the search put back a card that was followed onto a neighbour", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    // The follower slid onto the look-alike next door, where the picture only half agrees.
    state.followed(step("cover-a", held(40, 0.4)));
    expect(state.marks()[0]?.corners[0]?.x).toBe(40);
    state.seen([face("cover-a", 10, "one")], true, still);
    expect(state.marks()[0]?.corners[0]?.x).toBe(10);
    // An answer measured at the old place is ignored; one from the new place confirms.
    state.followed(step("cover-a", held(40, 0.4), 0));
    expect(state.marks()[0]?.corners[0]?.x).toBe(10);
    state.followed(step("cover-a", held(10), 1));
    expect(state.followed(step("cover-a", held(10), 1)).ready.map((t) => t.id)).toEqual(["one"]);
  });
  it("leaves a followed card alone when the search frame could not be carried forward", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    state.followed(step("cover-a", held(40)));
    state.seen([face("cover-a", 10, "one")], true, null);
    expect(state.marks()[0]?.corners[0]?.x).toBe(40);
  });
  it("replaces a card the follower no longer has with the card now in its place", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    state.followed(step("cover-a", held(10)));
    state.followed(step("cover-a", held(10)));
    // In hand: a different cover at the same spot does not displace it.
    expect(state.seen([face("cover-b", 10, "two")], true, still).fresh).toEqual([]);
    // The page was turned: the follower misses once, and the search names the new card.
    state.followed(step("cover-a", missed));
    const merged = state.seen([face("cover-b", 10, "two")], true, still);
    expect(merged.dropped).toEqual(["cover-a"]);
    expect(merged.fresh).toEqual(["cover-b"]);
  });
  it("trusts a search that looked at a newer frame than the follower last did", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still, 1);
    state.followed(step("cover-a", held(10)), { frame: 5 });
    state.followed(step("cover-a", held(10)), { frame: 9 });
    // A search of frame 8 is older news than the follower's frame 9.
    expect(state.seen([face("cover-b", 10, "two")], true, still, 8).fresh).toEqual([]);
    // A search of frame 12 saw the spot after the follower last did: the page has turned.
    expect(state.seen([face("cover-b", 10, "two")], true, still, 12).fresh).toEqual(["cover-b"]);
  });
});

describe("which outlines are drawn", () => {
  it("draws an outline only while the card was seen a moment ago", () => {
    let time = 0;
    const state = tracker(() => time);
    state.seen([face("cover-a", 10, "one")], true, still);
    expect(state.marks()).toHaveLength(1);
    time = 700;
    expect(state.marks()).toEqual([]);
    state.followed(step("cover-a", held(10)));
    expect(state.marks()).toHaveLength(1);
  });
  it("hides outlines when the camera's motion is lost, until the follower finds the card again", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    state.moved(frame(null));
    expect(state.marks()).toHaveLength(1);
    state.moved(frame(null));
    expect(state.marks()).toEqual([]);
    state.moved(frame(still));
    expect(state.marks()).toEqual([]);
    state.followed(step("cover-a", held(10)));
    expect(state.marks()).toHaveLength(1);
  });
  it("hides an outline while the picture under it is not moving with the camera", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, still);
    state.moved(frame(still, 0));
    expect(state.marks()).toHaveLength(1);
    // A second frame: a hand is over the card, or the page is turning.
    state.moved(frame(still, 0));
    expect(state.marks()).toEqual([]);
    state.moved(frame(still, 1));
    expect(state.marks()).toHaveLength(1);
  });
  it("keeps a card whose place is out of date hidden until the follower finds it", () => {
    const state = tracker(() => 0);
    state.seen([face("cover-a", 10, "one")], true, null);
    expect(state.marks()).toEqual([]);
    expect(state.wanted(4)).toHaveLength(1);
    state.followed(step("cover-a", held(14)));
    expect(state.marks()[0]?.corners[0]?.x).toBe(14);
  });
  it("forgets a card nobody has seen for a few seconds", () => {
    let time = 0;
    const state = tracker(() => time);
    state.seen([face("cover-a", 10, "one")], true, still);
    time = 2000;
    expect(state.moved(frame(still))).toEqual([]);
    time = 2600;
    expect(state.moved(frame(still))).toEqual(["cover-a"]);
  });
});

describe("follow window", () => {
  it("looks wider for a card that was just missed, and allows it further from its place", () => {
    const size = { width: 960, height: 540 },
      near = windowFor(corners(40, 30), size),
      wide = windowFor(corners(40, 30), size, true);
    expect(near && wide && wide.width > near.width && wide.reach > near.reach).toBe(true);
    expect(near?.cx).toBeCloseTo(480);
    expect(windowFor(corners(40, 30).slice(0, 2), size)).toBeNull();
  });
});
