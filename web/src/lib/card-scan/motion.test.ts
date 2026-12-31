import { describe, expect, it } from "vitest";
import { motion, trail } from "./motion";
import { outlinePath } from "./outline-path";
import { move, type PlaneMap } from "./quad";

const W = 180,
  H = 240;
function random(seed: number) {
  let state = seed >>> 0;
  return () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return state / 4294967296;
  };
}
// Invented scenery: light and dark dots on a large canvas, viewed through a window that can slide.
const next = random(5),
  dots = Array.from({ length: 420 }, () => ({
    x: next() * 300 - 40,
    y: next() * 360 - 40,
    r: 2 + next() * 4,
    grey: next() < 0.5 ? 20 + next() * 60 : 180 + next() * 70,
  }));
function view(dx: number, dy: number) {
  const data = new Uint8ClampedArray(W * H * 4).fill(128);
  for (const dot of dots) {
    const cx = dot.x + dx,
      cy = dot.y + dy;
    for (
      let y = Math.max(0, Math.floor(cy - dot.r));
      y <= Math.min(H - 1, Math.ceil(cy + dot.r));
      y++
    )
      for (
        let x = Math.max(0, Math.floor(cx - dot.r));
        x <= Math.min(W - 1, Math.ceil(cx + dot.r));
        x++
      )
        if ((x - cx) ** 2 + (y - cy) ** 2 <= dot.r ** 2)
          data.fill(dot.grey, 4 * (y * W + x), 4 * (y * W + x) + 3);
  }
  return { data, width: W, height: H };
}

describe("camera motion", () => {
  it("measures how the picture moved between two frames, in percent of the frame", () => {
    const flow = motion(W, H);
    expect(flow.step(view(0, 0)).shift).toBeNull();
    const moved = flow.step(view(4, -3));
    expect(moved.agreed).toBeGreaterThan(15);
    const at = moved.shift && move(moved.shift, { x: 50, y: 50 });
    expect(at?.x).toBeCloseTo(50 + (100 * 4) / W, 0);
    expect(at?.y).toBeCloseTo(50 - (100 * 3) / H, 0);
    // It is a move, turn and resize only: the picture is never sheared.
    expect(moved.shift?.[0]).toBeCloseTo(moved.shift?.[4] ?? 0, 6);
    expect(moved.shift?.[1]).toBeCloseTo(-(moved.shift?.[3] ?? 1), 6);
  });
  it("reports each corner it followed and whether it moved with the picture", () => {
    const flow = motion(W, H);
    flow.step(view(0, 0));
    const moved = flow.step(view(3, 2)),
      flags = [...moved.corners].filter((_, i) => i % 3 === 2);
    expect(moved.corners.length % 3).toBe(0);
    expect(flags.length).toBeGreaterThan(15);
    expect(flags.filter((flag) => flag === 1).length).toBe(moved.agreed);
    expect(Math.max(...moved.corners.filter((_, i) => i % 3 !== 2))).toBeLessThanOrEqual(100);
  });
  it("takes a grey picture as well as a colour one", () => {
    const grey = (image: ReturnType<typeof view>) => ({
        ...image,
        data: Uint8Array.from({ length: W * H }, (_, i) => image.data[4 * i] ?? 0),
      }),
      flow = motion(W, H);
    flow.step(grey(view(0, 0)), true);
    const at = flow.step(grey(view(4, -3)), true).shift;
    expect(at && move(at, { x: 50, y: 50 }).x).toBeCloseTo(50 + (100 * 4) / W, 0);
    // A grey picture of the wrong size is refused.
    expect(flow.step({ data: new Uint8Array(10), width: W, height: H }, true).shift).toBeNull();
  });
  it("says so when the picture cannot be followed", () => {
    const flow = motion(W, H),
      plain = { data: new Uint8ClampedArray(W * H * 4).fill(90), width: W, height: H };
    flow.step(view(0, 0));
    expect(flow.step(plain).shift).toBeNull();
    // It picks the picture up again afterwards.
    flow.step(view(0, 0));
    expect(flow.step(view(2, 2)).shift).not.toBeNull();
  });
});

describe("motion trail", () => {
  const slide = (x: number): PlaneMap => [1, 0, x, 0, 1, 0, 0, 0, 1];
  it("carries a point from an earlier frame to the newest one", () => {
    const path = trail(8);
    path.set(1, slide(1));
    path.set(2, slide(2));
    path.set(3, slide(3));
    const since = path.since(1);
    expect(since && move(since, { x: 10, y: 10 })).toEqual({ x: 15, y: 10 });
    expect(path.since(path.latest())).toEqual([1, 0, 0, 0, 1, 0, 0, 0, 1]);
  });
  it("gives no answer across a lost or unmeasured step, or for a frame it no longer remembers", () => {
    const path = trail(4);
    path.set(1, slide(1));
    path.set(2, null);
    path.set(3, slide(1));
    path.set(4, slide(1));
    expect(path.since(1)).toBeNull();
    expect(path.since(3)).not.toBeNull();
    // Frame 5 was never measured.
    path.set(6, slide(1));
    expect(path.since(4)).toBeNull();
    for (let n = 7; n < 11; n++) path.set(n, slide(1));
    expect(path.since(6)).toBeNull();
    expect(path.since(9)).not.toBeNull();
  });
});

describe("card outline", () => {
  it("runs along the four corners with a rounded corner at each", () => {
    const path = outlinePath(
      [
        { x: 10, y: 10 },
        { x: 30, y: 10 },
        { x: 30, y: 40 },
        { x: 10, y: 40 },
      ],
      { width: 960, height: 1280 },
    );
    expect(path.match(/Q/g)).toHaveLength(4);
    expect(path.startsWith("M")).toBe(true);
    expect(path.endsWith("Z")).toBe(true);
    // The top left corner is at 96, 128 pixels; the rounding is 6% of the 192-pixel narrow side.
    expect(path).toContain("Q96.0 128.0 107.5 128.0");
    expect(outlinePath([], { width: 960, height: 1280 })).toBe("");
  });
});
