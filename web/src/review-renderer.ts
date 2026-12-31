// Private entry for the home server's isolated loopback renderer.
import "@fontsource-variable/inter";
import "@fontsource-variable/plus-jakarta-sans";
import { record } from "./lib/api";
import { ArtShelf, loadFonts } from "./lib/review/art";
import type { Look } from "./lib/review/pen";
import type { CountdownScene, RankedCard } from "./lib/review/scene";
import { bestPlan, encodeCountdown, WIDTHS, type VideoWidth } from "./lib/review/video";

function text(value: unknown): string {
  if (typeof value !== "string") throw new Error("invalid_job");
  return value;
}
function count(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_job");
  return value;
}
async function supported(): Promise<Blob> {
  const out: Record<string, VideoWidth[]> = {};
  for (const shape of ["story", "post", "square"] as const) {
    const widths: VideoWidth[] = [];
    for (const width of WIDTHS) if (await bestPlan(shape, width)) widths.push(width);
    out[shape] = widths;
  }
  return new Blob([JSON.stringify(out)], { type: "application/json" });
}

async function render(base: string, value: unknown): Promise<Blob> {
  const data = record(value);
  if (data["width"] === 0) return supported();
  const shape = data["shape"],
    width = WIDTHS.find((w) => w === data["width"]);
  if ((shape !== "story" && shape !== "post" && shape !== "square") || !width)
    throw new Error("invalid_size");
  const plan = await bestPlan(shape, width);
  if (!plan) throw new Error("video_unavailable");
  const scene = await readScene(base, data);
  return encodeCountdown(scene, shape, plan, new AbortController().signal, () => {});
}

async function readScene(base: string, data: Record<string, unknown>): Promise<CountdownScene> {
  const cards = data["cards"];
  if (!Array.isArray(cards) || cards.length < 10 || cards.length > 150)
    throw new Error("invalid_job");
  const shelf = new ArtShelf(),
    looks = new Map<string, Look>();
  const played: RankedCard[] = await Promise.all(
    cards.map(async (entry: unknown, index: number) => {
      const row = record(entry),
        id = text(row["id"]),
        title = text(row["title"]);
      const image = row["art"] ? await shelf.get(base + "/art/" + index) : null;
      if (row["art"] && !image) throw new Error("art_unavailable");
      looks.set(id, { id, title, image });
      return {
        card_id: id,
        milliseconds: count(row["ms"]),
        days: count(row["days"]),
        hidden: false,
      };
    }),
  );
  const period = text(data["period"]);
  await loadFonts([...looks.values()].map((l) => l.title).join("") + period);
  return {
    period,
    icon: await shelf.get("/icon-192.png"),
    looks,
    unknown: "",
    locale: text(data["locale"]),
    report: { played, cards: count(data["total"]), days_counted: count(data["days"]) },
  };
}

async function run(token: string): Promise<void> {
  const base = "/job/" + token;
  let result: Blob;
  try {
    const response = await fetch(base);
    if (!response.ok) return;
    result = await render(base, await response.json());
  } catch {
    result = new Blob([], { type: "text/plain" });
  }
  await fetch(base + "/result", { method: "POST", body: result });
}

const token = location.hash.slice(1);
if (/^[a-zA-Z0-9_-]{20,100}$/.test(token)) void run(token).catch(() => {});
