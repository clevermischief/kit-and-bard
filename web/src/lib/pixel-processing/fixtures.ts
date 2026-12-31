// Original procedural investigation fixtures, CC0. No family or third-party artwork.
import type { Picture } from "../pixel-resample";

export interface Fixture {
  id: string;
  picture: Picture;
  truth: Uint8Array;
  seed: { x: number; y: number };
}
const circle = (x: number, y: number, cx: number, cy: number, r: number) =>
  (x - cx) ** 2 + (y - cy) ** 2 <= r * r;

function animal(x: number, y: number): boolean {
  const ear =
    y > 27 && y < 51 && (Math.abs(x - 43) < (y - 25) / 2 || Math.abs(x - 85) < (y - 25) / 2);
  return circle(x, y, 64, 66, 28) || ear;
}

function rocket(x: number, y: number): boolean {
  return (
    (y > 20 && y < 100 && Math.abs(x - 64) < Math.min(18, (y - 18) / 2)) ||
    (y > 67 && y < 104 && Math.abs(x - 64) < (y - 62) * 0.8)
  );
}

function thin(x: number, y: number): boolean {
  return (y > 25 && y < 100 && Math.abs(x - (30 + y * 0.55)) < 1.5) || circle(x, y, 45, 45, 9);
}

function shape(kind: number, x: number, y: number): boolean {
  switch (kind) {
    case 0:
      return animal(x, y);
    case 1:
      return rocket(x, y);
    case 2:
      return circle(x, y, 64, 64, 34) && !circle(x, y, 64, 64, 18);
    case 3:
      return thin(x, y);
    case 4:
      return circle(x, y, 64, 64, 27) || circle(x, y, 98, 25, 3);
    case 5:
      return circle(x, y, 64, 64, 8);
    case 6:
      return circle(x, y, 64, 64, 31) || circle(x, y, 35, 41, 12) || circle(x, y, 93, 41, 12);
    default:
      return circle(x, y, 40, 64, 16) || circle(x, y, 88, 64, 16);
  }
}

function foreground(kind: number, backdrop: number, x: number, y: number): number[] {
  if (kind === 6) return backdrop === 2 ? [30, 32, 36] : [231, 231, 225];
  const eye = kind === 0 && y > 56 && y < 62 && ((x > 48 && x < 54) || (x > 74 && x < 80));
  if (eye) return [20, 20, 24];
  const noise = ((x * 17 + y * 13) % 11) - 5;
  const shade = backdrop === 1 ? 0.6 + x / 256 + noise / 100 : 1;
  return [224 * shade, 100 * shade, 34 * shade];
}

function background(backdrop: number, x: number, y: number): number[] {
  if (backdrop === 2) return [24, 27, 32];
  const noise = ((x * 17 + y * 13) % 11) - 5;
  return backdrop === 1 ? [90 + x / 2 + noise, 125 + y / 3, 90 + noise] : [245, 245, 245];
}

export function fixture(kind: number, backdrop: number): Fixture {
  if (
    !Number.isInteger(kind) ||
    kind < 0 ||
    kind > 7 ||
    !Number.isInteger(backdrop) ||
    backdrop < 0 ||
    backdrop > 2
  ) {
    throw new Error("invalid fixture");
  }
  const width = 128,
    height = 128,
    data = new Uint8ClampedArray(width * height * 4),
    truth = new Uint8Array(width * height);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const p = y * width + x,
        subject = shape(kind, x, y);
      const rgb = subject ? foreground(kind, backdrop, x, y) : background(backdrop, x, y);
      data.set([...rgb, 255], p * 4);
      truth[p] = subject ? 255 : 0;
    }
  }
  return {
    id: `${kind}-${backdrop}`,
    picture: { width, height, data },
    truth,
    seed: { x: 0, y: 0 },
  };
}

export function fixtures(): Fixture[] {
  return Array.from({ length: 24 }, (_, i) => fixture(Math.floor(i / 3), i % 3));
}
