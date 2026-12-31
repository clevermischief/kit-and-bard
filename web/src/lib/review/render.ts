// Draws a review picture on a canvas.
import { drawCover } from "./cover";
import { byPlayer, firstPlays, howFar, onRepeat, versus, whenWeListen } from "./cards-more";
import {
  calendar,
  daysCard,
  finished,
  records,
  summary,
  topCard,
  topDay,
  topFive,
} from "./cards-main";
import { NIGHT } from "./contrast";
import { countdown, LENGTH, type Countdown } from "./countdown";
import { HEIGHTS, Pen, WIDTH, type Shape, type Word } from "./pen";
import type { CountdownScene, ReviewCard, Scene } from "./scene";

const STILLS: Record<Exclude<ReviewCard, "countdown">, (pen: Pen, scene: Scene) => void> = {
  summary,
  top_card: topCard,
  top_five: topFive,
  top_day: topDay,
  days: daysCard,
  records,
  calendar,
  finished,
  how_far: howFar,
  when: whenWeListen,
  repeat: onRepeat,
  versus,
  first_plays: firstPlays,
  players: byPlayer,
};

function board(canvas: HTMLCanvasElement, shape: Shape, width: number): CanvasRenderingContext2D {
  const scale = width / WIDTH;
  canvas.width = width;
  canvas.height = Math.round(HEIGHTS[shape] * scale);
  // The wash reads the covers' pixels back, so the browser keeps this canvas readable.
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx) throw new Error("canvas_unavailable");
  ctx.scale(scale, scale);
  ctx.imageSmoothingQuality = "high";
  return ctx;
}

/** Draws one picture and returns its words, which also say what it shows to a screen reader. */
export function drawPicture(
  canvas: HTMLCanvasElement,
  card: ReviewCard,
  scene: Scene,
  shape: Shape,
  width: number,
): Word[] {
  const ctx = board(canvas, shape, width);
  if (card === "countdown") {
    const run = countdown(ctx, scene, shape);
    run.draw(LENGTH);
    return run.pen.words;
  }
  const pen = new Pen(ctx, shape, NIGHT);
  STILLS[card](pen, scene);
  return pen.words;
}

export function drawVideoCover(
  canvas: HTMLCanvasElement,
  scene: CountdownScene,
  shape: Shape,
  width: number,
): Word[] {
  const pen = new Pen(board(canvas, shape, width), shape, NIGHT);
  drawCover(pen, scene);
  return pen.words;
}

export function startCountdown(
  canvas: HTMLCanvasElement,
  scene: CountdownScene,
  shape: Shape,
  width: number,
): Countdown {
  const ctx = canvas.getContext("2d");
  const scale = width / WIDTH;
  canvas.width = width;
  canvas.height = Math.round(HEIGHTS[shape] * scale);
  if (!ctx) throw new Error("canvas_unavailable");
  ctx.scale(scale, scale);
  return countdown(ctx, scene, shape);
}
