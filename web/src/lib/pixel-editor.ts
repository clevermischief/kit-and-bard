// Pixel Lab's editing session: the drawing, the chosen tool and colour, strokes and
// undo. Plain TypeScript so it can be tested without a component; the page re-renders when
// onchange is called.
import { blankDoc, docFrom, flatten, parseHex, toHex, type PixelDoc, type Rgba } from "./pixel-doc";
import type { MovingIcon } from "./pixel-gif";
import { PixelHistory } from "./pixel-history";
import { erase, fill, line, paint, pick, type Cell, type Tool } from "./pixel-tools";

// White, not black: the player shows icons on a black screen, so black strokes would not show
// in the preview (or on the player) until the parent picked another colour.
const WHITE: Rgba = [255, 255, 255, 255];

export class PixelEditor {
  doc: PixelDoc;
  tool: Tool = "pencil";
  colour: Rgba = WHITE;
  /** Whether the drawing changed since it was started, loaded or saved to the account. */
  dirty = false;
  /** Counts changes to the pixels, so a keeper can tell whether it has kept the latest. */
  edits = 0;
  /**
   * Set while the drawing is a moving icon, which is not edited pixel by pixel; the doc
   * then holds its first frame, for the previews and the drawings list.
   */
  moving: MovingIcon | undefined;
  readonly #history = new PixelHistory();
  readonly #onchange: () => void;
  #last: Cell | undefined;
  #changed = false;

  constructor(onchange: () => void, doc: PixelDoc = blankDoc()) {
    this.#onchange = onchange;
    this.doc = doc;
  }

  get canUndo(): boolean {
    return this.#history.canUndo;
  }
  get canRedo(): boolean {
    return this.#history.canRedo;
  }
  get hex(): string {
    return toHex(this.colour);
  }

  /** The picture the icon will be. */
  pixels(): Uint8ClampedArray {
    return flatten(this.doc);
  }

  /** Whether every pixel is transparent: nothing worth saving. */
  get blank(): boolean {
    return this.pixels().every((v) => v === 0);
  }

  setTool(tool: Tool): void {
    this.tool = tool;
    this.#onchange();
  }

  setColour(hex: string): void {
    const colour = parseHex(hex);
    if (!colour) return;
    this.colour = colour;
    if (this.tool === "eraser" || this.tool === "eyedropper") this.tool = "pencil";
    this.#onchange();
  }

  /** A press on a cell: starts a stroke, fills, or picks the colour there. */
  press(cell: Cell): void {
    if (this.moving) return;
    if (this.tool === "eyedropper") {
      const picked = pick(this.doc, cell[0], cell[1]);
      if (picked && picked[3] > 0) this.colour = picked;
      this.tool = "pencil";
      this.#onchange();
      return;
    }
    this.#history.begin(this.doc);
    this.#changed =
      this.tool === "fill" ? fill(this.doc, cell[0], cell[1], this.colour) : this.#draw([cell]);
    this.#last = this.tool === "fill" ? undefined : cell;
    if (this.tool === "fill") this.release();
    else if (this.#changed) this.#onchange();
  }

  /** The pointer moved to a cell while pressed: continues the stroke with no gaps. */
  drag(cell: Cell): void {
    if (!this.#last || (cell[0] === this.#last[0] && cell[1] === this.#last[1])) return;
    const changed = this.#draw(line(this.#last, cell));
    this.#last = cell;
    if (changed) {
      this.#changed = true;
      this.#onchange();
    }
  }

  /** The stroke ended: one undo step if it changed anything. */
  release(): void {
    this.#history.end(this.#changed);
    this.dirty ||= this.#changed;
    if (this.#changed) this.edits++;
    this.#last = undefined;
    this.#changed = false;
    this.#onchange();
  }

  undo(): void {
    if (this.#history.undo(this.doc)) this.#edited();
  }
  redo(): void {
    if (this.#history.redo(this.doc)) this.#edited();
  }

  /** Starts again from these pixels, or a blank drawing; undo starts again too. */
  replace(px?: Uint8ClampedArray): void {
    this.load(px ? docFrom(px, this.doc.side) : blankDoc(this.doc.side));
  }

  /** Opens a whole drawing, all its layers; undo starts again. */
  load(doc: PixelDoc, moving?: MovingIcon): void {
    this.doc = doc;
    this.moving = moving;
    this.#history.clear();
    this.dirty = false;
    this.edits++;
    this.#onchange();
  }

  /** Shows a moving icon: first is its first frame, for the previews. Tools do nothing. */
  showMoving(icon: MovingIcon, first: Uint8ClampedArray): void {
    this.load(docFrom(first, this.doc.side), icon);
  }

  /** The drawing is in the account now. */
  saved(): void {
    this.dirty = false;
    this.#onchange();
  }

  #draw(cells: Cell[]): boolean {
    return this.tool === "eraser" ? erase(this.doc, cells) : paint(this.doc, cells, this.colour);
  }

  #edited(): void {
    this.dirty = true;
    this.edits++;
    this.#onchange();
  }
}
