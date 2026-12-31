// Contract & local-persistence tests for studio.kitandbard.com.
import { describe, expect, it } from "vitest";
import { decodeDraftView } from "../builder";
import { decodeDraftList } from "../builder-drafts";
import { decodeKeptCover } from "../cover-store";
import { decodeDrawing, decodeDrawingList } from "../pixel-drawings";
import { decodeMediaList } from "../studio-media";
import { HostedStudioRuntime } from "./runtime";
import { createSampleStoryClipWAV } from "./sample-audio";

async function mustHandle(
  runtime: HostedStudioRuntime,
  path: string,
  init?: RequestInit,
): Promise<Response> {
  const res = await runtime.handle(path, init);
  if (!res) throw new Error(`expected response for ${path}`);
  return res;
}

describe("HostedStudioRuntime", () => {
  it("persists drafts locally and refuses Yoto publish without sign-in", async () => {
    const runtime = new HostedStudioRuntime();
    const listRes = await mustHandle(runtime, "/api/v1/builder/drafts");
    expect(listRes.status).toBe(200);
    expect(decodeDraftList(await listRes.json()).drafts).toEqual([]);

    const createdRes = await mustHandle(runtime, "/api/v1/builder/drafts", {
      method: "POST",
      body: JSON.stringify({
        revision: 0,
        draft: { title: "Bedtime Stories", loudnorm: false, items: [{ title: "Chapter One" }] },
      }),
    });
    expect(createdRes.status).toBe(201);
    const created = decodeDraftView(await createdRes.json());
    expect(created.draft.title).toBe("Bedtime Stories");
    expect(created.plan.length).toBe(1);

    const publishRes = await mustHandle(runtime, `/api/v1/builder/drafts/${created.id}/publish`, {
      method: "POST",
      body: JSON.stringify({ revision: created.revision }),
    });
    expect(publishRes.status).toBe(409);
    expect(((await publishRes.json()) as { error: string }).error).toBe("yoto_sign_in_required");
  });

  it("persists Pixel Lab drawings, covers, and CC0 sample WAV clip locally", async () => {
    const runtime = new HostedStudioRuntime();

    const drawRes = await mustHandle(runtime, "/api/v1/builder/drawings", {
      method: "POST",
      body: JSON.stringify({
        revision: 0,
        name: "Moon",
        kind: "still",
        side: 16,
        active: 0,
        preview: "data:image/png;base64,iVBORw0KGgo=",
        layers: [{ id: "layer-1", visible: true, opacity: 1, pixels: "" }],
      }),
    });
    expect(drawRes.status).toBe(201);
    expect(decodeDrawing(await drawRes.json()).name).toBe("Moon");
    const drawingsRes = await mustHandle(runtime, "/api/v1/builder/drawings");
    expect(decodeDrawingList(await drawingsRes.json()).drawings.length).toBe(1);

    const picRes = await mustHandle(runtime, "/api/v1/builder/cover-pictures", {
      method: "POST",
      body: JSON.stringify({ data: btoa("fake-webp") }),
    });
    expect(picRes.status).toBe(201);
    const { picture } = (await picRes.json()) as { picture: string };

    const coverRes = await mustHandle(runtime, "/api/v1/builder/covers", {
      method: "POST",
      body: JSON.stringify({
        design: {
          version: 1,
          background: { kind: "colour", colour: "#1a3c34" },
          pictures: [
            {
              picture,
              x: 0.5,
              y: 0.5,
              width: 1,
              turn: 0,
              flip: false,
              crop_x: 0,
              crop_y: 0,
              crop_width: 1,
              crop_height: 1,
              shape: "none",
            },
          ],
          texts: [],
        },
        image: btoa("fake-jpeg"),
      }),
    });
    expect(coverRes.status).toBe(201);
    const cover = decodeKeptCover(await coverRes.json());
    expect((await mustHandle(runtime, cover.image)).status).toBe(200);

    const sample = await runtime.state.addSampleStoryClip();
    const mediaRes = await mustHandle(runtime, "/api/v1/studio/media");
    expect(decodeMediaList(await mediaRes.json()).items.some((i) => i.id === sample.id)).toBe(true);

    const fileRes = await mustHandle(runtime, sample.url);
    const wavBytes = new Uint8Array(await fileRes.arrayBuffer());
    expect(String.fromCharCode(...wavBytes.slice(0, 4))).toBe("RIFF");
    expect(String.fromCharCode(...wavBytes.slice(8, 12))).toBe("WAVE");
  });

  it("synthesizes a valid non-empty WAV clip", () => {
    const clip = createSampleStoryClipWAV();
    expect(clip.bytes.byteLength).toBeGreaterThan(44);
    expect(clip.duration).toBeGreaterThanOrEqual(3);
  });
});

it("exposes a local principal and rejects stale edits and deletes", async () => {
  const runtime = new HostedStudioRuntime();
  expect(await (await mustHandle(runtime, "/api/v1/auth/me")).json()).toMatchObject({
    role: "admin",
  });
  const path = "/api/v1/builder/drafts";
  const body = JSON.stringify({
    revision: 0,
    draft: { title: "Local", items: [], loudnorm: false },
  });
  const created = await mustHandle(runtime, path, { method: "POST", body });
  const draft = decodeDraftView(await created.json());
  expect(draft.problems).toContainEqual({ item: 0, code: "no_items" });
  expect((await mustHandle(runtime, path + "/" + draft.id, { method: "PUT", body })).status).toBe(
    409,
  );
  expect(
    (await mustHandle(runtime, path + "/" + draft.id + "?revision=0", { method: "DELETE" })).status,
  ).toBe(409);
  expect((await mustHandle(runtime, path + "/" + draft.id)).status).toBe(200);
});

it("applies the recording switch and quota to samples and original media", async () => {
  const runtime = new HostedStudioRuntime();
  for (const [enabled, status] of [
    [false, 409],
    [true, 507],
  ] as const) {
    const path = "/api/v1/studio/media";
    const cfg = await mustHandle(runtime, path + "/settings", {
      method: "PUT",
      body: JSON.stringify({ enabled, limit_bytes: 1 }),
    });
    expect(cfg.status).toBe(200);
    const saved = await mustHandle(runtime, path, { method: "POST", body: new Blob(["song"]) });
    expect(saved.status).toBe(status);
    await expect(runtime.state.exclusive(() => runtime.state.addSampleStoryClip())).rejects.toThrow(
      enabled ? "media_full" : "media_off",
    );
    expect(decodeMediaList(await (await mustHandle(runtime, path)).json()).items).toHaveLength(0);
  }
});
