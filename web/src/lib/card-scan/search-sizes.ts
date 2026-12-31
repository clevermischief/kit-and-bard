import type { Found } from "./scan-protocol";

// Longer edge of the frames the live view searches.
export const SMALL = 768,
  FULL = 1280;

// Which frame size the next live search takes. The reduced frame is a fraction
// of the work and finds cards at reading distance. The full frame finds cards
// that are small in the picture. It is used when two reduced searches in a row
// found nothing, while it is the one finding small cards, and every third
// search once every card in view is confirmed, when a slow search delays nothing.
export function searchSizes() {
  let empty = 0,
    far = false,
    turn = 0;
  return {
    next(settled: boolean) {
      turn++;
      return far || empty >= 2 || (settled && turn % 3 === 0) ? FULL : SMALL;
    },
    saw(size: number, found: Pick<Found, "faces" | "stats">) {
      // The narrow side of the smallest card found, as the reduced frame would show it.
      const smallest = Math.min(
        ...found.faces.map((face) => {
          const [a, b] = face.corners ?? [];
          if (!a || !b) return Infinity;
          const edge = Math.hypot(
            ((b.x - a.x) * found.stats.width) / 100,
            ((b.y - a.y) * found.stats.height) / 100,
          );
          return (edge * SMALL) / Math.max(found.stats.width, found.stats.height, 1);
        }),
      );
      if (size === SMALL) {
        empty = found.faces.length ? 0 : empty + 1;
        if (found.faces.length) far = false;
        return;
      }
      empty = 0;
      far = found.faces.length > 0 && smallest < 90;
    },
  };
}
