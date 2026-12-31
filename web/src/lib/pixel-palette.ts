// Pixel Lab's colours. These are icon content, not interface colours, so they live
// here and not in tokens.css. Recent colours are a per-browser convenience: losing them
// costs nothing, so storage failures are ignored.
import { parseHex } from "./pixel-doc";

/** The legacy lab's 16 colours: black, white, grey, then bright and earthy tones. */
export const PALETTE: readonly string[] = [
  "#000000",
  "#ffffff",
  "#8a8f98",
  "#d64232",
  "#f45d01",
  "#f2b705",
  "#2f9e55",
  "#0f766e",
  "#2563eb",
  "#1e3a8a",
  "#7c3aed",
  "#db2777",
  "#7a4a1d",
  "#e8c39e",
  "#86efac",
  "#fca5a5",
];

export const RECENT_COLOURS = 12;
const RECENT_KEY = "kb.pixel.colours";

/** The colour first, then the earlier ones without it, at most RECENT_COLOURS. */
export function withRecent(recent: readonly string[], hex: string): string[] {
  const colour = hex.toLowerCase();
  if (!parseHex(colour)) return [...recent];
  return [colour, ...recent.filter((c) => c !== colour)].slice(0, RECENT_COLOURS);
}

export function loadRecent(): string[] {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? "[]");
    if (!Array.isArray(raw)) return [];
    return raw
      .filter((c): c is string => typeof c === "string" && parseHex(c) !== undefined)
      .slice(0, RECENT_COLOURS);
  } catch {
    return [];
  }
}

export function saveRecent(recent: readonly string[]): void {
  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(recent.slice(0, RECENT_COLOURS)));
  } catch {
    // Private windows and blocked storage simply forget recent colours.
  }
}
