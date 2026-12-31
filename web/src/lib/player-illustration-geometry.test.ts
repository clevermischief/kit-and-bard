import { describe, expect, it } from "vitest";
import { FULLSIZE_CARD_TOP, FULLSIZE_KNOB, FULLSIZE_MM } from "./player-illustration-geometry";

describe("full-size player geometry", () => {
  it("fits the knob to the measured rises above the top and beyond the side", () => {
    const { angle, length, mountX, mountY } = FULLSIZE_KNOB;
    const theta = (angle * Math.PI) / 180;
    const half = FULLSIZE_MM.knobDiameter / 2;
    // The far corners of the left knob's silhouette, in body millimetres.
    const top = mountY - length * Math.cos(theta) - half * Math.sin(theta);
    const side = mountX - length * Math.sin(theta) - half * Math.cos(theta);
    expect(-top).toBeCloseTo(FULLSIZE_MM.knobTopRise, 3);
    expect(-side).toBeCloseTo(FULLSIZE_MM.knobSideRise, 3);
    expect(angle).toBeGreaterThan(40);
    expect(angle).toBeLessThan(46);
    expect(length).toBeGreaterThan(0);
  });

  it("shows the measured card height above the body on the shared card scale", () => {
    expect(54 - FULLSIZE_CARD_TOP).toBeCloseTo((30.5 * 70) / 54, 6);
  });
});
