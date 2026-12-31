import { describe, expect, it } from "vitest";
import { needsSecondTap, SAFE_RISE, touchTap } from "./volume-guard";

const click = (pointerType?: string): MouseEvent =>
  Object.assign(
    new Event("click"),
    pointerType === undefined ? {} : { pointerType },
  ) as unknown as MouseEvent;

describe("volume slip guard", () => {
  it("asks a touch for a second tap only on a big rise", () => {
    expect(needsSecondTap(3 + SAFE_RISE, 3, null, true)).toBe(false);
    expect(needsSecondTap(4 + SAFE_RISE, 3, null, true)).toBe(true);
    expect(needsSecondTap(4 + SAFE_RISE, 3, 4 + SAFE_RISE, true)).toBe(false);
    expect(needsSecondTap(0, 16, null, true)).toBe(false);
  });

  it("sets any level at once from a mouse", () => {
    expect(needsSecondTap(16, 0, null, false)).toBe(false);
  });

  it("goes by the pointer the browser names, else by the device's main pointer", () => {
    expect(touchTap(click("mouse"), true)).toBe(false);
    expect(touchTap(click("touch"), false)).toBe(true);
    expect(touchTap(click("pen"), false)).toBe(true);
    expect(touchTap(click(""), true)).toBe(true);
    expect(touchTap(click(""), false)).toBe(false);
    expect(touchTap(click(), true)).toBe(true);
  });
});
