// Pixel Lab working through a draft's chapters: the page opens at
// /studio/pixel?draft=<id>&chapter=<n> (n counts from 1), and Save and use sets the icon on
// that chapter through the revision-checked draft save. If the builder changed the draft
// meanwhile, the draft is read again and the one icon set again.
import type { BuilderDraftView } from "./api/types.gen";
import { BuilderError, getDraft, saveDraft } from "./builder";

export interface CardTarget {
  draft: number;
  chapter: number; // from 1
  track?: number; // from 1: one track of a chapter with several
}

/** The draft and chapter a Pixel Lab address names, or undefined. */
export function parseTarget(
  draftParam: string,
  chapterParam: string,
  trackParam = "",
): CardTarget | undefined {
  const draft = Number(draftParam),
    chapter = Number(chapterParam || "1"),
    track = Number(trackParam || "0");
  if (
    !Number.isSafeInteger(draft) ||
    draft < 1 ||
    !Number.isSafeInteger(chapter) ||
    chapter < 1 ||
    !Number.isSafeInteger(track) ||
    track < 0
  )
    return undefined;
  return track ? { draft, chapter, track } : { draft, chapter };
}

export function pixelPath(target: CardTarget): string {
  return `/studio/pixel?draft=${target.draft}&chapter=${target.chapter}`;
}

/** The chapter's icon image on this server, from the draft view's icon list. */
export function chapterImage(view: BuilderDraftView, chapter: number, track = 0): string {
  const item = view.draft.items[chapter - 1];
  const ref = (track ? item?.tracks?.[track - 1]?.icon : item?.icon) ?? "";
  return ref ? (view.icons.find((i) => i.icon === ref)?.url ?? "") : "";
}

/** Sets a chapter's static icon and saves the draft, reading it again once on a conflict. */
export async function useIconOn(
  view: BuilderDraftView,
  chapter: number,
  ref: string,
  track = 0,
): Promise<BuilderDraftView> {
  try {
    return await setAndSave(view, chapter, ref, track);
  } catch (e) {
    if (!(e instanceof BuilderError) || e.code !== "draft_changed") throw e;
    return setAndSave(await getDraft(view.id), chapter, ref, track);
  }
}

async function setAndSave(
  view: BuilderDraftView,
  chapter: number,
  ref: string,
  track: number,
): Promise<BuilderDraftView> {
  const item = view.draft.items[chapter - 1];
  if (!item || (track && !item.tracks?.[track - 1])) throw new BuilderError("chapter_gone"); // the builder removed it meanwhile
  const changed = track
    ? {
        ...item,
        tracks: (item.tracks ?? []).map((t, j) => (j === track - 1 ? { ...t, icon: ref } : t)),
      }
    : { ...item, icon: ref };
  const items = view.draft.items.map((it, i) => (i === chapter - 1 ? changed : it));
  return saveDraft(view.id, view.revision, { ...view.draft, items });
}
