import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getPixel } from "./pixel-doc";
import { DrawingKeeper, decodeDrawing, decodeDrawingList, drawingDoc } from "./pixel-drawings";
import { PixelEditor } from "./pixel-editor";
import { pixelsBase64 } from "./pixel-lab";

const red = new Uint8ClampedArray(16 * 16 * 4).map((_, i) =>
  i % 4 === 0 || i % 4 === 3 ? 255 : 0,
);
const served = (id: number, revision: number, name = "Moon") => ({
  id,
  revision,
  name,
  kind: "still",
  gif: "",
  updated_at: 5,
  preview: "",
  side: 16,
  active: 0,
  layers: [{ id: "layer-1", visible: true, opacity: 1, pixels: pixelsBase64(red) }],
});

describe("kept drawings", () => {
  let calls: { method: string; path: string; body: Record<string, unknown> }[];
  let answer: (method: string, path: string) => Response;
  beforeEach(() => {
    vi.useFakeTimers();
    calls = [];
    answer = (method, path) =>
      new Response(JSON.stringify(served(path.endsWith("/drawings") ? 9 : 9, calls.length)), {
        status: 200,
      });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        calls.push({
          method,
          path,
          body: init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {},
        });
        return answer(method, path);
      }),
    );
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  function setup() {
    let name = "";
    const editor = new PixelEditor(() => keeper.changed());
    const keeper = new DrawingKeeper(
      editor,
      () => name,
      () => {},
      100,
    );
    return {
      editor,
      keeper,
      rename: (n: string) => {
        name = n;
        keeper.changed();
      },
    };
  }

  it("keeps nothing blank, then creates and updates a moment after changes", async () => {
    const { editor, keeper, rename } = setup();
    keeper.changed();
    await vi.advanceTimersByTimeAsync(200);
    expect(calls).toHaveLength(0);
    editor.press([0, 0]);
    editor.release();
    expect(keeper.state).toBe("pending");
    await vi.advanceTimersByTimeAsync(200);
    expect(calls[0]).toMatchObject({
      method: "POST",
      path: "/api/v1/builder/drawings",
      body: { revision: 0, side: 16, active: 0 },
    });
    expect(keeper.id).toBe(9);
    expect(keeper.state).toBe("kept");
    rename("Moon");
    await vi.advanceTimersByTimeAsync(200);
    expect(calls[1]).toMatchObject({
      method: "PUT",
      path: "/api/v1/builder/drawings/9",
      body: { name: "Moon", revision: 1 },
    });
  });

  it("stops at a change elsewhere, and keeps this one as a new drawing on request", async () => {
    const { editor, keeper } = setup();
    editor.press([0, 0]);
    editor.release();
    await vi.advanceTimersByTimeAsync(200);
    answer = () => new Response(JSON.stringify({ error: "drawing_changed" }), { status: 409 });
    editor.press([1, 0]);
    editor.release();
    await vi.advanceTimersByTimeAsync(200);
    expect(keeper.state).toBe("conflict");
    editor.press([2, 0]);
    editor.release();
    await vi.advanceTimersByTimeAsync(200);
    expect(calls).toHaveLength(2); // no more saves over the other version
    answer = () => new Response(JSON.stringify(served(12, 1)), { status: 200 });
    await keeper.saveAsNew();
    expect(calls[2]).toMatchObject({ method: "POST", body: { revision: 0 } });
    expect(keeper.id).toBe(12);
  });

  it("opens a kept drawing into the editor", async () => {
    const { editor, keeper, rename } = setup();
    answer = () => new Response(JSON.stringify(served(4, 7, "Rocket")), { status: 200 });
    const d = await keeper.open(4);
    rename(d.name); // the page shows the drawing's name
    expect(d.name).toBe("Rocket");
    expect([keeper.id, keeper.revision, keeper.state]).toEqual([4, 7, "kept"]);
    expect(getPixel(editor.pixels(), 16, 3, 3)).toEqual([255, 0, 0, 255]);
    expect(keeper.unkept).toBe(false);
  });

  it("decodes only well-formed drawings with local previews", () => {
    expect(
      decodeDrawingList({
        drawings: [{ ...served(1, 1), preview: "data:image/png;base64,AA==" }],
        max: 500,
      }).drawings,
    ).toHaveLength(1);
    expect(() =>
      decodeDrawingList({
        drawings: [{ ...served(1, 1), preview: "https://evil.example/x.png" }],
        max: 500,
      }),
    ).toThrow();
    expect(() => decodeDrawing({ ...served(1, 1), layers: [] })).toThrow();
    expect(() =>
      drawingDoc({
        ...served(1, 1),
        layers: [{ id: "l", visible: true, opacity: 1, pixels: "AAAA" }],
      }),
    ).toThrow();
  });
});
