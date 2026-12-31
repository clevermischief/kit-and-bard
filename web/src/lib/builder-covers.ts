// Yoto's ready-made MYO covers: the list comes from the server, each picture through
// this server's artwork cache. Names are "<picture>_<colour>".
import type { BuilderCover, BuilderCoverList } from "./api/types.gen";
import { record } from "./api";
import { isLocalArtwork } from "./artwork";
import { call } from "./builder";
import { isKeptCover } from "./cover-store";
import { randomIndex } from "./shuffle";
import { m } from "./paraglide/messages.js";

export const COVER_NAME = /^[a-z]+(?:-[a-z]+)?_[a-z]+$/;

const PICTURES: Record<string, () => string> = {
  apple: m.cover_picture_apple,
  bee: m.cover_picture_bee,
  book: m.cover_picture_book,
  cactus: m.cover_picture_cactus,
  "cat-keytar": m.cover_picture_cat_keytar,
  cherries: m.cover_picture_cherries,
  cloud: m.cover_picture_cloud,
  diamond: m.cover_picture_diamond,
  drum: m.cover_picture_drum,
  fish: m.cover_picture_fish,
  flower: m.cover_picture_flower,
  ghost: m.cover_picture_ghost,
  "ice-cream": m.cover_picture_ice_cream,
  lolly: m.cover_picture_lolly,
  microphone: m.cover_picture_microphone,
  radio: m.cover_picture_radio,
  rocket: m.cover_picture_rocket,
  skull: m.cover_picture_skull,
  star: m.cover_picture_star,
  strawberry: m.cover_picture_strawberry,
  sun: m.cover_picture_sun,
  unicorn: m.cover_picture_unicorn,
};
const COLOURS: Record<string, () => string> = {
  blue: m.cover_colour_blue,
  grapefruit: m.cover_colour_grapefruit,
  green: m.cover_colour_green,
  lilac: m.cover_colour_lilac,
  mint: m.cover_colour_mint,
  orange: m.cover_colour_orange,
  red: m.cover_colour_red,
  yellow: m.cover_colour_yellow,
};

// RANDOM is a cover choice's half left to chance: "random_green", "star_random".
export const RANDOM = "random";
// OWN is the Picture choice for the parent's own cover.
export const OWN = "own";

const UPLOADED = /^https:\/\/card-content\.yotoplay\.com\/[A-Za-z0-9._~%/-]{1,400}$/;

// isOwnCover tells the parent's own cover, kept here or already on Yoto, from a
// ready-made cover's name.
export function isOwnCover(cover: string): boolean {
  return isKeptCover(cover) || UPLOADED.test(cover);
}

export function coverColour(colour: string): string {
  return COLOURS[colour]?.() ?? colour;
}
export function coverPicture(picture: string): string {
  return PICTURES[picture]?.() ?? picture;
}

// coverLabel names a cover choice in the parent's language, such as "Star, Green" or
// "Any picture, Green".
export function coverLabel(name: string): string {
  if (isOwnCover(name)) return m.builder_cover_own_name();
  const [picture = "", colour = ""] = name.split("_");
  return m.builder_cover_name({
    picture: picture === RANDOM ? m.builder_cover_any_picture() : coverPicture(picture),
    colour: colour === RANDOM ? m.builder_cover_any_colour() : coverColour(colour),
  });
}

// startingChoice is what the Picture and Colour choices show when the editor opens: both
// random for a new card with no cover yet, "keep" (picture "") for an edit with none, else
// the halves of the draft's cover.
export function startingChoice(
  cover: string,
  editing: boolean,
): { picture: string; colour: string } {
  if (!cover) return { picture: editing ? "" : RANDOM, colour: RANDOM };
  if (isOwnCover(cover)) return { picture: OWN, colour: RANDOM };
  const [picture = RANDOM, colour = RANDOM] = cover.split("_");
  return { picture, colour };
}

// rollCover draws one cover matching the choice, each random half left open; "" keeps an
// edited card's cover (picture "") or when nothing matches. The parent sees the result and
// can draw again.
export function rollCover(
  covers: readonly BuilderCover[],
  picture: string,
  colour: string,
  random: (n: number) => number = randomIndex,
): string {
  if (picture === "" || picture === OWN) return "";
  const matches = covers.filter(
    (cover) =>
      (picture === RANDOM || cover.picture === picture) &&
      (colour === RANDOM || cover.colour === colour),
  );
  return matches.length ? (matches[random(matches.length)]?.name ?? "") : "";
}

function text(row: Record<string, unknown>, key: string, pattern: RegExp): string {
  const value = row[key];
  if (typeof value !== "string" || !pattern.test(value)) throw new Error("invalid_response");
  return value;
}

export function decodeCovers(value: unknown): BuilderCoverList {
  const row = record(value),
    covers = row["covers"];
  if (!Array.isArray(covers) || covers.length > 1000) throw new Error("invalid_response");
  return {
    covers: covers.map((item: unknown): BuilderCover => {
      const cover = record(item),
        image = cover["image"];
      if (typeof image !== "string" || (image !== "" && !isLocalArtwork(image)))
        throw new Error("invalid_response");
      const name = text(cover, "name", COVER_NAME),
        picture = text(cover, "picture", /^[a-z]+(?:-[a-z]+)?$/),
        colour = text(cover, "colour", /^[a-z]+$/);
      if (name !== `${picture}_${colour}`) throw new Error("invalid_response");
      return { name, picture, colour, image };
    }),
  };
}

export async function getCovers(): Promise<BuilderCoverList> {
  return decodeCovers(await call("/api/v1/builder/covers", "GET"));
}
