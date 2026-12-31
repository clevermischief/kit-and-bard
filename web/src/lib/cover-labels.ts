// The cover editor's choices in the parent's language.
import type { CropCorner, Layout, Shape } from "./cover-layers";
import type { Corner, FontName, MarkKind } from "./cover-words";
import { m } from "./paraglide/messages.js";

const FONT_LABELS: Record<FontName, () => string> = {
  round: m.cover_font_round,
  story: m.cover_font_story,
  comic: m.cover_font_comic,
  hand: m.cover_font_hand,
  plain: m.cover_font_plain,
};
const MARK_LABELS: Record<MarkKind, () => string> = {
  corner: m.cover_mark_corner,
  ribbon: m.cover_mark_ribbon,
  spine: m.cover_mark_spine,
};
const CORNER_LABELS: Record<Corner, () => string> = {
  "top-left": m.cover_corner_top_left,
  "top-right": m.cover_corner_top_right,
  "bottom-left": m.cover_corner_bottom_left,
  "bottom-right": m.cover_corner_bottom_right,
};

export const fontLabel = (font: FontName): string => FONT_LABELS[font]();
export const markLabel = (kind: MarkKind): string => MARK_LABELS[kind]();

/** Where a mark goes: a ribbon is only at the top or bottom, a spine only on the left or right. */
export function cornerLabel(at: Corner, kind: MarkKind): string {
  if (kind === "ribbon")
    return at.startsWith("top") ? m.cover_editor_top() : m.cover_editor_bottom();
  if (kind === "spine") return at.endsWith("left") ? m.cover_side_left() : m.cover_side_right();
  return CORNER_LABELS[at]();
}

const SHAPE_LABELS: Record<Shape, () => string> = {
  none: m.cover_shape_none,
  rounded: m.cover_shape_rounded,
  circle: m.cover_shape_circle,
  arch: m.cover_shape_arch,
  heart: m.cover_shape_heart,
  star: m.cover_shape_star,
};
const LAYOUT_LABELS: Record<Layout, () => string> = {
  tiles: m.cover_layout_tiles,
  lead: m.cover_layout_lead,
  words: m.cover_layout_words,
  pile: m.cover_layout_pile,
};
export const shapeLabel = (shape: Shape): string => SHAPE_LABELS[shape]();
export const layoutLabel = (layout: Layout): string => LAYOUT_LABELS[layout]();
export const cropCornerLabel = (corner: CropCorner): string =>
  m.cover_crop_corner({ corner: CORNER_LABELS[corner]() });
