import { isLocalArtwork } from "../artwork";
import { record } from "../api";
import { regionalLocale } from "../time-format";
import { MOST_PILED } from "./countdown";
import type { Shape } from "./pen";
import { lookOf, namedCards, type Scene } from "./scene";
import { fileName } from "./share";
import { WIDTHS, type VideoWidth } from "./video";

const endpoint = "/api/v1/listening/video";

export async function serverWidths(shape: Shape, signal: AbortSignal): Promise<VideoWidth[]> {
  const response = await fetch(endpoint + "?shape=" + shape, {
    signal,
    credentials: "same-origin",
  });
  if (!response.ok) return [];
  const data = record(await response.json()),
    widths = data["widths"];
  return WIDTHS.filter((width) => Array.isArray(widths) && widths.includes(width));
}

/** The server only needs the same eligible covers and captions that are already in the preview. */
export async function serverVideo(
  scene: Scene,
  shape: Shape,
  width: VideoWidth,
  signal: AbortSignal,
): Promise<File> {
  const cards = namedCards(scene.report)
    .slice(0, MOST_PILED)
    .map((card) => {
      const look = lookOf(scene, card.card_id);
      const path = look.image instanceof HTMLImageElement ? new URL(look.image.src).pathname : "";
      return {
        id: card.card_id,
        title: look.title,
        ms: card.milliseconds,
        days: card.days,
        art: isLocalArtwork(path) ? path.slice("/api/v1/artwork/".length) : "",
      };
    });
  const body = JSON.stringify({
    shape,
    width,
    cards,
    period: scene.period,
    total: scene.report.cards,
    days: scene.report.days_counted,
    locale: regionalLocale(),
  });
  const response = await fetch(endpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "same-origin",
    signal,
    body,
  });
  if (response.status === 409) throw new Error("video_busy");
  if (!response.ok || response.headers.get("Content-Type") !== "video/mp4")
    throw new Error("video_failed");
  return new File([await response.blob()], fileName(scene, "countdown", "mp4"), {
    type: "video/mp4",
  });
}
