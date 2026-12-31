// Covers for the review pictures, from the copies the server keeps. Only those: a
// picture from another site could not be saved, and asking for it would tell that site.
import type { LibraryCard, LibraryView, ListeningReport } from "../api/types.gen";
import { digitalCoverURL, isLocalArtwork } from "../artwork";
import { m } from "../paraglide/messages.js";
import type { Look, Picture } from "./pen";
import { namedCards, shownTitle } from "./scene";

function load(url: string): Promise<Picture | null> {
  return new Promise((resolve) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = () => resolve(null);
    image.crossOrigin = "anonymous";
    image.src = url;
  });
}

export class ArtShelf {
  private readonly pictures = new Map<string, Promise<Picture | null>>();

  get(url: string): Promise<Picture | null> {
    let picture = this.pictures.get(url);
    if (!picture) {
      picture = load(url);
      this.pictures.set(url, picture);
    }
    return picture;
  }

  /** The original in place of the tile, for a cover drawn big. */
  async big(url: string): Promise<Picture | null> {
    return (await this.get(url.replace(/\/tile1$/, ""))) ?? this.get(url);
  }
}

/** Covers that may be drawn: the digital one, never a photo of the family's own card. */
export function coverOf(card: LibraryCard | undefined): string {
  if (!card) return "";
  const url = digitalCoverURL(card);
  return isLocalArtwork(url) ? url : "";
}

export interface Wanted {
  id: string;
  title: string;
}
/** The countdown's pile holds 150; a few more covers are ready for a changed background. */
const PICTURED = 160;

/** Every card the period's pictures can name or draw, most played first. */
export function wantedCards(report: ListeningReport, covers: readonly string[]): Wanted[] {
  const titles = new Map(report.played.map((card) => [card.card_id, card.title]));
  const ids = [
    ...namedCards(report)
      .slice(0, PICTURED)
      .map((card) => card.card_id),
    ...report.days.map((day) => day.card_id),
    ...report.players.map((player) => player.card_id),
    ...report.repeats.map((chapter) => chapter.card_id),
    ...report.played.filter((card) => card.finishes > 0).map((card) => card.card_id),
    ...covers,
  ];
  return [...new Set(ids)].filter(Boolean).map((id) => ({ id, title: titles.get(id) ?? "" }));
}

/** Library cards by ID, without those the gift embargo holds back. */
export function cardsByID(
  library: Pick<LibraryView, "cards" | "quarantined">,
): ReadonlyMap<string, LibraryCard> {
  const held = new Set(library.quarantined.map((entry) => entry.gift.id));
  return new Map(library.cards.filter((card) => !held.has(card.id)).map((card) => [card.id, card]));
}

/** Titles and covers of the cards a review can show. The first card's cover is drawn biggest. */
export async function gatherLooks(
  shelf: ArtShelf,
  cards: readonly Wanted[],
  library: ReadonlyMap<string, LibraryCard>,
): Promise<Map<string, Look>> {
  const unknown = m.review_unknown_card();
  const looks = await Promise.all(
    cards.map(async ({ id, title }, i): Promise<[string, Look]> => {
      const card = library.get(id),
        url = coverOf(card);
      const image = url ? await (i < 5 ? shelf.big(url) : shelf.get(url)) : null;
      return [id, { id, title: shownTitle(card, title, unknown), image, withheld: !card }];
    }),
  );
  return new Map(looks);
}

/** The two fonts with the letters these words need; a canvas does not wait for them by itself. */
export async function loadFonts(text: string): Promise<void> {
  const faces = ["800 20px 'Plus Jakarta Sans Variable'", "600 12px 'Inter Variable'"];
  await Promise.all(faces.map((face) => document.fonts.load(face, text || "A").catch(() => [])));
}
