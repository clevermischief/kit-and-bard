// Undo and redo for Pixel Lab: one step per stroke or fill, at most 80 kept. A step is
// a copy of every layer, which for a 16×16 icon is about a kilobyte.
import type { Layer, PixelDoc } from "./pixel-doc";

export const UNDO_STEPS = 80;

interface Snapshot {
  layers: Layer[];
  active: number;
}

function snapshot(doc: PixelDoc): Snapshot {
  return {
    layers: doc.layers.map((l) => ({ ...l, px: new Uint8ClampedArray(l.px) })),
    active: doc.active,
  };
}

function restore(doc: PixelDoc, s: Snapshot): void {
  doc.layers = s.layers.map((l) => ({ ...l, px: new Uint8ClampedArray(l.px) }));
  doc.active = s.active;
}

export class PixelHistory {
  #past: Snapshot[] = [];
  #future: Snapshot[] = [];
  #pending: Snapshot | undefined;
  readonly #limit: number;

  constructor(limit = UNDO_STEPS) {
    this.#limit = limit;
  }

  /** Call before a stroke or fill changes the drawing. */
  begin(doc: PixelDoc): void {
    this.#pending = snapshot(doc);
  }

  /** Call when it ends; a stroke that changed nothing leaves no step. */
  end(changed: boolean): void {
    const before = this.#pending;
    this.#pending = undefined;
    if (!before || !changed) return;
    this.#past.push(before);
    if (this.#past.length > this.#limit) this.#past.shift();
    this.#future = [];
  }

  undo(doc: PixelDoc): boolean {
    const before = this.#past.pop();
    if (!before) return false;
    this.#future.push(snapshot(doc));
    restore(doc, before);
    return true;
  }

  redo(doc: PixelDoc): boolean {
    const after = this.#future.pop();
    if (!after) return false;
    this.#past.push(snapshot(doc));
    restore(doc, after);
    return true;
  }

  clear(): void {
    this.#past = [];
    this.#future = [];
    this.#pending = undefined;
  }

  get canUndo(): boolean {
    return this.#past.length > 0;
  }
  get canRedo(): boolean {
    return this.#future.length > 0;
  }
}
