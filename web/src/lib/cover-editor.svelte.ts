// The cover editor's state: the cover being made, undo and redo, and where its pictures
// come from.
import type { BuilderKeptCover } from "./api/types.gen";
import { BuilderError } from "./builder";
import { errorLabel } from "./builder-labels";
import { widths, type Background, type Place } from "./cover-design";
import { BACKING } from "./cover-draw";
import {
  MAX_LAYERS,
  fromUpright,
  ownWidths,
  recrop,
  replaced,
  reshape,
  settled,
  swapped,
  withMore,
  without,
  type Crop,
  type CoverSource,
  type Layer,
  type Shape,
} from "./cover-layers";
import { keepCover, openCover, readSource, type CoverWork } from "./cover-store";
import { TEXT_SIZES, keepText, type CoverMark, type CoverText } from "./cover-words";
import { pictureError } from "./picture-errors";
import { fetchPicture } from "./pixel-picture";
import { keepFile } from "./studio-media";
import { m } from "./paraglide/messages.js";

const HISTORY = 50;
export const FIRST_BACKGROUND: Background = { kind: "blend", colour: BACKING };

export const TOOLS = ["picture", "background", "words", "series"] as const;
export type Tool = (typeof TOOLS)[number];

export class CoverEditorState {
  tool = $state<Tool>("picture");
  chosen = $state(0); // which of the words the Words tool changes
  picked = $state(0); // which picture the Picture tool changes
  cropping = $state(false);
  work = $state.raw<CoverWork>();
  busy = $state(false);
  error = $state("");
  #undo = $state.raw<CoverWork[]>([]);
  #redo = $state.raw<CoverWork[]>([]);
  #visit = 0;
  #changing = "";

  get undoable(): boolean {
    return this.#undo.length > 0;
  }
  get redoable(): boolean {
    return this.#redo.length > 0;
  }

  /** The chosen words, if there are any. */
  get text(): CoverText | undefined {
    return this.work?.texts[this.chosen];
  }
  /** How small and large what is being moved can be. */
  get sizes(): { least: number; most: number } {
    return this.tool === "words" && this.text
      ? TEXT_SIZES
      : this.work
        ? ownWidths(this.layer)
        : widths(1);
  }

  get index(): number {
    return Math.max(0, Math.min(this.picked, (this.work?.layers.length ?? 1) - 1));
  }
  /** The chosen picture. There is always one once a cover is being made. */
  get layer(): Layer {
    const layer = this.work?.layers[this.index];
    if (!layer) throw new Error("no_picture");
    return layer;
  }

  /** Takes pictures: files, or web addresses to fetch. They join those on the card, or the first takes the chosen one's place. Undo brings back the cover before. */
  async take(given: readonly (Blob | string)[], keep = true, replace = false): Promise<boolean> {
    const layers = this.work?.layers ?? [],
      room = replace ? 1 : MAX_LAYERS - layers.length,
      index = this.index;
    let missed = given.length > room ? m.cover_pictures_too_many({ most: MAX_LAYERS }) : "";
    const taken = await this.#run(async () => {
      const read = await Promise.allSettled(given.slice(0, room).map((one) => source(one, keep)));
      const sources = read.flatMap((r) => (r.status === "fulfilled" ? [r.value] : [])),
        failed = read.find((r) => r.status === "rejected"),
        first = sources[0];
      if (!first) throw failed ? failed.reason : new BuilderError("request_failed");
      if (failed)
        missed = m.cover_pictures_some_failed({
          reason: pictureError(
            failed.reason instanceof BuilderError ? failed.reason.code : "request_failed",
          ),
        });
      return {
        layers: replace ? replaced(layers, index, first) : withMore(layers, sources),
        background: this.work?.background ?? FIRST_BACKGROUND,
        texts: this.work?.texts ?? [],
        mark: this.work?.mark,
      };
    }, pictureError);
    if (taken) {
      this.tool = "picture";
      this.picked = replace ? index : layers.length;
      this.error = missed;
    }
    return taken;
  }

  /** Opens a cover kept here, to change it. */
  open(cover: string): Promise<boolean> {
    return this.#run(
      () => openCover(cover),
      () => m.cover_editor_open_failed(),
    );
  }

  async #run(next: () => Promise<CoverWork>, explain: (code: string) => string): Promise<boolean> {
    const mine = ++this.#visit;
    this.busy = true;
    this.error = "";
    try {
      const work = await next();
      if (mine !== this.#visit) return false;
      this.step();
      this.work = work;
      return true;
    } catch (e) {
      if (mine === this.#visit)
        this.error = explain(e instanceof BuilderError ? e.code : "request_failed");
      return false;
    } finally {
      if (mine === this.#visit) this.busy = false;
    }
  }

  /** Remembers the cover as it is now, before a change; one drag is one step. */
  step(): void {
    this.settle();
    this.error = "";
    if (!this.work) return;
    this.#undo = [...this.#undo.slice(1 - HISTORY), this.work];
    this.#redo = [];
  }

  /** Makes one step of a run of the same change, such as typing in a field, until it settles. */
  once(run: string): void {
    if (this.#changing !== run) {
      this.step();
      this.#changing = run;
    }
  }
  settle(): void {
    this.#changing = "";
  }

  /** Changes the chosen picture, without a step of its own. */
  putLayer(next: Layer): void {
    if (!this.work) return;
    const index = this.index;
    this.work = {
      ...this.work,
      layers: this.work.layers.map((layer, i) => (i === index ? next : layer)),
    };
  }
  /** Puts the chosen picture somewhere, by its own place. It settles on an edge or the middle unless told not to. */
  put(place: Place, snapping = true): void {
    if (this.work) this.putLayer(settled(this.layer, place, snapping));
  }
  putCrop(crop: Crop): void {
    if (this.work) this.putLayer(recrop(this.layer, crop));
  }

  shape(shape: Shape): void {
    this.step();
    this.putLayer(reshape(this.layer, shape));
  }
  putLayers(layers: readonly Layer[]): void {
    if (this.work) {
      this.step();
      this.work = { ...this.work, layers };
    }
  }
  removeLayer(): void {
    if (this.work) {
      const index = this.index;
      this.putLayers(without(this.work.layers, index));
      this.picked = Math.max(0, index - 1);
    }
  }
  /** Changes places with the picture before or after. */
  swap(by: -1 | 1): void {
    if (this.work) {
      const index = this.index;
      this.putLayers(swapped(this.work.layers, index, index + by));
      this.picked = index + by;
    }
  }
  toFront(): void {
    if (this.work) {
      const { layer } = this;
      this.putLayers([...this.work.layers.filter((one) => one !== layer), layer]);
      this.picked = this.work.layers.length - 1;
    }
  }

  /** Puts it where an upright place says (see placeOf), as one step. */
  place(place: Place): void {
    this.step();
    this.put(fromUpright(this.layer, place), false);
  }
  background(background: Background): void {
    if (this.work) {
      this.step();
      this.work = { ...this.work, background };
    }
  }

  addText(text: CoverText): void {
    if (!this.work) return;
    this.step();
    this.chosen = this.work.texts.length;
    this.work = { ...this.work, texts: [...this.work.texts, text] };
  }

  /** Changes the chosen words, without a step of its own. They settle in the middle unless told not to. */
  putText(text: CoverText, settle = true): void {
    if (!this.work) return;
    const kept = keepText(text),
      next = settle ? kept : { ...kept, x: Math.min(1, Math.max(0, text.x)) };
    this.work = {
      ...this.work,
      texts: this.work.texts.map((t, i) => (i === this.chosen ? next : t)),
    };
  }

  removeText(): void {
    if (!this.work) return;
    this.step();
    this.work = { ...this.work, texts: this.work.texts.filter((_, i) => i !== this.chosen) };
    this.chosen = Math.max(0, this.chosen - 1);
  }

  /** Changes or takes away the series mark, without a step of its own. */
  putMark(mark: CoverMark | undefined): void {
    if (this.work) this.work = { ...this.work, mark };
  }

  undo(): void {
    this.settle();
    const last = this.#undo.at(-1);
    if (!last || !this.work) return;
    this.#redo = [...this.#redo, this.work];
    this.#undo = this.#undo.slice(0, -1);
    this.work = last;
  }

  redo(): void {
    this.settle();
    const next = this.#redo.at(-1);
    if (!next || !this.work) return;
    this.#undo = [...this.#undo, this.work];
    this.#redo = this.#redo.slice(0, -1);
    this.work = next;
  }

  async save(): Promise<BuilderKeptCover | undefined> {
    if (!this.work) return undefined;
    const mine = ++this.#visit;
    this.busy = true;
    this.error = "";
    try {
      const kept = await keepCover(this.work);
      return mine === this.#visit ? kept : undefined;
    } catch (e) {
      if (mine === this.#visit)
        this.error =
          e instanceof BuilderError && e.code !== "request_failed"
            ? errorLabel(e.code)
            : m.cover_editor_save_failed();
      return undefined;
    } finally {
      if (mine === this.#visit) this.busy = false;
    }
  }

  /** Drops whatever is still on its way, once the editor closes. */
  close(): void {
    this.#visit++;
  }
}

async function source(given: Blob | string, keep: boolean): Promise<CoverSource> {
  const blob = typeof given === "string" ? await fetchPicture(given) : given,
    read = await readSource(blob);
  if (keep) void keepFile(blob, "cover", given instanceof File ? given.name : "cover"); // Your files, when they are on
  return read;
}
