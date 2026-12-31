// Pixel Lab drawings kept on this server: saved a moment after each change, so a
// parent can come back to an icon in another session or on another device. A drawing is
// not an icon in the account until Save to your uploads. A moving icon is kept as its
// GIF.
import { record } from "./api";
import type {
  BuilderDrawing,
  BuilderDrawingInput,
  BuilderDrawingLayer,
  BuilderDrawingList,
  BuilderDrawingSummary,
} from "./api/types.gen";
import { BuilderError, call } from "./builder";
import { ICON_SIDE, tidy, type PixelDoc } from "./pixel-doc";
import type { PixelEditor } from "./pixel-editor";
import { MAX_GIF_BYTES, firstFrame, type MovingIcon } from "./pixel-gif";
import { pixelsBase64 } from "./pixel-lab";
import { gifDelays } from "./pixel-picture";

const KEEP_DELAY = 1500;
const MAX_ID = Number.MAX_SAFE_INTEGER;

function int(v: unknown, max = MAX_ID): number {
  if (typeof v !== "number" || !Number.isSafeInteger(v) || v < 0 || v > max)
    throw new Error("invalid_response");
  return v;
}
function str(v: unknown, max: number): string {
  if (typeof v !== "string" || v.length > max) throw new Error("invalid_response");
  return v;
}
// preview accepts only a PNG data: URL, so nothing remote or scriptable reaches the page.
function preview(v: unknown): string {
  const s = str(v, 20000);
  if (s !== "" && !s.startsWith("data:image/png;base64,")) throw new Error("invalid_response");
  return s;
}

function decodeSummary(value: unknown): BuilderDrawingSummary {
  const row = record(value);
  const kind = row["kind"] ?? "still";
  if (kind !== "still" && kind !== "moving") throw new Error("invalid_response");
  return {
    id: int(row["id"]),
    revision: int(row["revision"]),
    name: str(row["name"], 240),
    kind,
    updated_at: int(row["updated_at"]),
    preview: preview(row["preview"]),
  };
}

export function decodeDrawingList(value: unknown): BuilderDrawingList {
  const row = record(value),
    list = row["drawings"];
  if (!Array.isArray(list) || list.length > 1000) throw new Error("invalid_response");
  return { drawings: list.map(decodeSummary), max: int(row["max"]) };
}

export function decodeDrawing(value: unknown): BuilderDrawing {
  const row = record(value),
    layers = row["layers"],
    summary = decodeSummary(value);
  const moving = summary.kind === "moving";
  if (
    !Array.isArray(layers) ||
    layers.length < (moving ? 0 : 1) ||
    layers.length > (moving ? 0 : 16)
  )
    throw new Error("invalid_response");
  const gif = str(row["gif"] ?? "", Math.ceil(MAX_GIF_BYTES / 3) * 4);
  if (moving === (gif === "")) throw new Error("invalid_response");
  return {
    ...summary,
    gif,
    side: int(row["side"], 64),
    active: int(row["active"], 15),
    layers: layers.map((v): BuilderDrawingLayer => {
      const l = record(v);
      const opacity = l["opacity"];
      if (typeof opacity !== "number" || !(opacity >= 0 && opacity <= 1))
        throw new Error("invalid_response");
      return {
        id: str(l["id"], 40),
        visible: l["visible"] === true,
        opacity,
        pixels: str(l["pixels"], 8000),
      };
    }),
  };
}

function fromBase64(s: string, length: number): Uint8ClampedArray {
  const binary = atob(s);
  if (binary.length !== length) throw new Error("invalid_response");
  return Uint8ClampedArray.from(binary, (c) => c.charCodeAt(0));
}

/** The drawing as Pixel Lab edits it. */
export function drawingDoc(d: BuilderDrawing): PixelDoc {
  if (d.side !== ICON_SIDE || d.active >= d.layers.length) throw new Error("invalid_response");
  const size = d.side * d.side * 4;
  return {
    side: d.side,
    active: d.active,
    layers: d.layers.map((l) => ({
      id: l.id,
      visible: l.visible,
      opacity: l.opacity,
      px: tidy(fromBase64(l.pixels, size)),
    })),
  };
}

/** A moving drawing's icon, its first frame drawn by the browser for the previews. */
export async function drawingMoving(
  d: BuilderDrawing,
): Promise<{ icon: MovingIcon; first: Uint8ClampedArray }> {
  const gif = Uint8Array.from(atob(d.gif), (c) => c.charCodeAt(0));
  const delays = gifDelays(gif);
  if (d.side !== ICON_SIDE || delays.length === 0) throw new Error("invalid_response");
  const durationMs = delays.reduce((sum, v) => sum + v * 10, 0);
  return { icon: { gif, frames: delays.length, durationMs }, first: await firstFrame(gif) };
}

export function drawingInput(
  doc: PixelDoc,
  flat: Uint8ClampedArray,
  name: string,
  revision: number,
  moving?: MovingIcon,
): BuilderDrawingInput {
  if (moving)
    return {
      revision,
      name,
      kind: "moving",
      gif: pixelsBase64(moving.gif),
      side: doc.side,
      active: 0,
      layers: [],
      preview: "",
    };
  return {
    revision,
    name,
    side: doc.side,
    active: doc.active,
    preview: pixelsBase64(flat),
    layers: doc.layers.map((l) => ({
      id: l.id,
      visible: l.visible,
      opacity: l.opacity,
      pixels: pixelsBase64(l.px),
    })),
  };
}

export async function listDrawings(): Promise<BuilderDrawingList> {
  return decodeDrawingList(await call("/api/v1/builder/drawings", "GET"));
}
export async function getDrawing(id: number): Promise<BuilderDrawing> {
  return decodeDrawing(await call(`/api/v1/builder/drawings/${id}`, "GET"));
}
export async function deleteDrawing(id: number, revision: number): Promise<void> {
  await call(`/api/v1/builder/drawings/${id}?revision=${revision}`, "DELETE");
}
async function putDrawing(id: number, input: BuilderDrawingInput): Promise<BuilderDrawing> {
  return decodeDrawing(
    await call(
      id === 0 ? "/api/v1/builder/drawings" : `/api/v1/builder/drawings/${id}`,
      id === 0 ? "POST" : "PUT",
      input,
    ),
  );
}

/** "idle": nothing to keep yet; "conflict": changed elsewhere since it was opened. */
export type KeepState = "idle" | "pending" | "saving" | "kept" | "failed" | "conflict";

/** Keeps the drawing being edited on the server, a moment after each change. */
export class DrawingKeeper {
  id = 0;
  revision = 0;
  state: KeepState = "idle";
  error = "";
  readonly #editor: PixelEditor;
  readonly #name: () => string;
  readonly #onchange: () => void;
  readonly #delay: number;
  #keptEdits: number;
  #keptName: string;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #saving: Promise<void> = Promise.resolve();

  constructor(editor: PixelEditor, name: () => string, onchange: () => void, delay = KEEP_DELAY) {
    this.#editor = editor;
    this.#name = name;
    this.#onchange = onchange;
    this.#delay = delay;
    this.#keptEdits = editor.edits;
    this.#keptName = name();
  }

  /** Whether there are changes not kept on the server yet. */
  get unkept(): boolean {
    return (
      (this.#editor.edits !== this.#keptEdits || this.#name() !== this.#keptName) &&
      !(this.id === 0 && !this.#editor.moving && this.#editor.blank)
    );
  }

  /** Call after any change to the drawing or its name. */
  changed(): void {
    if (!this.unkept || this.state === "conflict") return;
    this.#set("pending");
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => void this.flush(), this.#delay);
  }

  /** Keeps it now, after any save already running. */
  flush(): Promise<void> {
    clearTimeout(this.#timer);
    this.#timer = undefined;
    this.#saving = this.#saving.then(() => this.#save());
    return this.#saving;
  }

  /** A new drawing: the next change creates it on the server. */
  start(): void {
    clearTimeout(this.#timer);
    this.id = 0;
    this.revision = 0;
    this.error = "";
    this.#markKept();
    this.#set("idle");
  }

  /** Opens a kept drawing in the editor. */
  async open(id: number): Promise<BuilderDrawing> {
    const d = await getDrawing(id);
    if (d.kind === "moving") {
      const { icon, first } = await drawingMoving(d);
      this.#editor.showMoving(icon, first);
    } else {
      this.#editor.load(drawingDoc(d));
    }
    this.id = d.id;
    this.revision = d.revision;
    this.error = "";
    this.#keptEdits = this.#editor.edits;
    this.#keptName = d.name;
    this.#set("kept");
    return d;
  }

  /** After a conflict: keeps this version as a new drawing, leaving the other one as it is. */
  saveAsNew(): Promise<void> {
    this.id = 0;
    this.revision = 0;
    this.#set("pending");
    return this.flush();
  }

  close(): void {
    if (this.#timer !== undefined) void this.flush();
  }

  async #save(): Promise<void> {
    if (!this.unkept || this.state === "conflict") return;
    const edits = this.#editor.edits,
      name = this.#name();
    this.#set("saving");
    try {
      const d = await putDrawing(
        this.id,
        drawingInput(
          this.#editor.doc,
          this.#editor.pixels(),
          name,
          this.revision,
          this.#editor.moving,
        ),
      );
      this.id = d.id;
      this.revision = d.revision;
      this.error = "";
      this.#keptEdits = edits;
      this.#keptName = name;
      this.#set(this.unkept ? "pending" : "kept");
      if (this.unkept) this.changed();
    } catch (e) {
      this.error = e instanceof BuilderError ? e.code : "request_failed";
      this.#set(this.error === "drawing_changed" ? "conflict" : "failed");
    }
  }

  #markKept(): void {
    this.#keptEdits = this.#editor.edits;
    this.#keptName = this.#name();
  }

  #set(state: KeepState): void {
    this.state = state;
    this.#onchange();
  }
}
