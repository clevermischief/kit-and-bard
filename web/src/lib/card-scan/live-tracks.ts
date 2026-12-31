import { overlap } from "./edges";
import type { Look } from "./follow";
import type { Moved } from "./motion";
import type { Crop, Point } from "./photo";
import { move, type PlaneMap } from "./quad";

// What the live view knows about each card in front of the camera. A search
// finds a card once; after that it is followed from frame to frame, and it is
// confirmed when the followed picture keeps agreeing, not by a second search.
// Between those measurements every outline is carried along by the camera's own
// motion (motion.ts). An outline is drawn only while it can be trusted: the card
// was seen there a moment ago, the camera's motion has been followed since, and
// the picture under the outline is moving with the camera. On a mobile camera
// nearly half the outlines on screen were ones the follower could no longer
// find, and they hung over turned pages.
export interface Track {
  // The cover picture the outline is followed with.
  key: string;
  // Where the card is in the newest frame, in percent of the frame.
  corners: Point[];
  // The identified library card, or "" for a close match.
  id: string;
  candidates: string[];
  sure: boolean;
  steps: number;
  agreeing: number;
  // Follower looks in a row that did not find the card.
  misses: number;
  // Counts each time a search moved the outline, so an answer the follower
  // gave for the old place is not applied to the new one.
  placed: number;
  // The camera frame on which the follower last found the card, and when the
  // card was last seen for certain: placed by a search or found by the follower.
  heldAt: number;
  seenAt: number;
  // Motion steps lost since then, and frames in a row in which the picture under
  // the outline did not move with the camera.
  adrift: number;
  disturbed: number;
  // The order of the follower's looks, so every card gets its turn.
  looked: number;
  // The review row, once this card has been added to the scan.
  row?: number;
  since: number;
}
export interface LiveMark {
  key: string;
  corners: Point[];
  id: string;
  state: "sure" | "seen" | "maybe";
}
export interface Step {
  key: string;
  placed: number;
  look: Look;
}

// Picture agreement that counts, agreeing looks to confirm an identified card,
// looks before a close match is kept for review, and misses before a card is
// gone (more for a confirmed card).
const AGREE = 0.5,
  CONFIRM = 2,
  SETTLE = 4,
  LOSE = 4,
  LOSE_SURE = 6,
  // Milliseconds an outline stays drawn without the card being seen again, and
  // milliseconds before a card nobody has seen is forgotten.
  FRESH = 600,
  GONE = 2500,
  // Lost motion steps, and frames of a disturbed picture, that hide an outline.
  ADRIFT = 2,
  DISTURBED = 2;

function bounds(corners: readonly Point[]): Crop {
  const xs = corners.map((p) => p.x),
    ys = corners.map((p) => p.y);
  return {
    left: Math.min(...xs),
    right: Math.max(...xs),
    top: Math.min(...ys),
    bottom: Math.max(...ys),
  };
}
const carry = (corners: readonly Point[], map: PlaneMap | null) =>
  map ? corners.map((p) => move(map, p)) : [...corners];
// Small corrections are blended in so the outline does not shimmer; large ones are taken as they are.
function settle(before: Point[], after: Point[]) {
  const jump = Math.max(
    ...after.map((p, i) => Math.hypot(p.x - (before[i]?.x ?? p.x), p.y - (before[i]?.y ?? p.y))),
  );
  if (jump > 1.2 || before.length !== after.length) return after;
  return after.map((p, i) => ({
    x: (p.x + (before[i]?.x ?? p.x)) / 2,
    y: (p.y + (before[i]?.y ?? p.y)) / 2,
  }));
}
// More than half out of the picture: the follower cannot see such a card.
function inView(corners: readonly Point[]) {
  const x = corners.reduce((sum, p) => sum + p.x, 0) / Math.max(1, corners.length),
    y = corners.reduce((sum, p) => sum + p.y, 0) / Math.max(1, corners.length);
  return x > -3 && x < 103 && y > -3 && y < 103;
}
function inside(corners: readonly Point[], x: number, y: number) {
  let sign = 0;
  for (let i = 0; i < corners.length; i++) {
    const a = corners[i],
      b = corners[(i + 1) % corners.length];
    if (!a || !b) return false;
    const cross = (b.x - a.x) * (y - a.y) - (b.y - a.y) * (x - a.x);
    if (cross && sign && Math.sign(cross) !== sign) return false;
    if (cross) sign = Math.sign(cross);
  }
  return true;
}
// Whether the picture under an outline moved with the camera in this step. When
// most of the corners followed there did not, a hand is over the card, the page
// is turning, or the card is being taken away.
function disturbed(corners: readonly Point[], followed: Float32Array) {
  let under = 0,
    moving = 0;
  for (let i = 0; i + 2 < followed.length; i += 3) {
    if (!inside(corners, followed[i] ?? 0, followed[i + 1] ?? 0)) continue;
    under++;
    moving += followed[i + 2] ?? 0;
  }
  return under >= 4 && moving < 0.4 * under;
}

// Cards that just became confirmed, or close matches steady enough to keep.
function due(tracks: Map<string, Track>) {
  const ready: Track[] = [];
  for (const track of tracks.values()) {
    if (track.id && !track.sure && track.agreeing >= CONFIRM) {
      track.sure = true;
      ready.push(track);
    } else if (!track.id && track.row === undefined && track.steps >= SETTLE) ready.push(track);
  }
  return ready;
}
const agrees = (face: Crop) => !!face.verifiedID && (face.evidence?.distinct ?? 0) >= AGREE;
// The follower has this card in hand: it found it on its latest look, and that
// look was not older than the frame a search is reporting on.
const held = (track: Track, frame: number) =>
  track.misses === 0 && track.steps > 0 && track.heldAt >= frame;
const shown = (track: Track, time: number) =>
  time - track.seenAt <= FRESH && track.adrift < ADRIFT && track.disturbed < DISTURBED;

interface Sighting {
  face: Crop;
  corners: Point[];
  // The search frame was carried to the present by the camera's motion.
  current: boolean;
  following: boolean;
  time: number;
  // The camera frame the search looked at.
  frame: number;
}
function place(track: Track, sighting: Sighting) {
  track.corners = sighting.corners;
  track.misses = 0;
  track.seenAt = sighting.time;
  // A place that could not be carried to the present is out of date: the
  // outline waits for the follower to find the card before it is drawn.
  track.adrift = sighting.current ? 0 : ADRIFT;
  track.disturbed = 0;
  track.placed++;
}
function refresh(track: Track, sighting: Sighting) {
  const { face, following } = sighting;
  if (face.verifiedID) track.id = face.verifiedID;
  track.candidates = face.candidates ?? [];
  // The search saw the card somewhere else than it is being followed. When its
  // frame was carried to the present the search is right: the follower has
  // drifted, perhaps onto a neighbour. The card then earns its confirmation again.
  const apart =
    sighting.current && overlap(bounds(track.corners), bounds(sighting.corners)).iou < 0.5;
  if (apart && !track.sure) track.agreeing = 0;
  if (apart || !following || !held(track, sighting.frame)) place(track, sighting);
  if (following) return;
  // Without a follower, a repeat sighting in a later search stands in for a look.
  track.steps++;
  if (agrees(face)) track.agreeing++;
}
function begin(sighting: Sighting, via: string): Track {
  const { face, following } = sighting;
  return {
    key: via,
    corners: sighting.corners,
    id: face.verifiedID ?? "",
    candidates: face.candidates ?? [],
    sure: false,
    steps: following ? 0 : 1,
    agreeing: !following && agrees(face) ? 1 : 0,
    misses: 0,
    placed: 0,
    heldAt: 0,
    seenAt: sighting.time,
    adrift: sighting.current ? 0 : ADRIFT,
    disturbed: 0,
    looked: 0,
    since: sighting.time,
  };
}
// Take one found face into the tracks. Returns the key of a new track and of one it replaced.
function admit(
  tracks: Map<string, Track>,
  sighting: Sighting,
): { fresh?: string; dropped?: string } {
  const { face } = sighting;
  // A printed card that matches no cover closely cannot be followed, so it is left to a photo.
  if (!face.via || sighting.corners.length < 4 || (!face.verifiedID && !face.candidates?.length))
    return {};
  const known = tracks.get(face.via);
  if (known) {
    refresh(known, sighting);
    return {};
  }
  // Another cover already outlines this spot. A confirmed card the follower has
  // seen there since the searched frame stays. Otherwise an identified card
  // replaces what was there: a card from the page before, or a look-alike that
  // never confirmed.
  const clash = [...tracks.values()].find(
    (track) => overlap(bounds(track.corners), bounds(sighting.corners)).iou > 0.5,
  );
  if (clash && ((clash.sure && held(clash, sighting.frame)) || !face.verifiedID)) return {};
  if (clash) tracks.delete(clash.key);
  tracks.set(face.via, begin(sighting, face.via));
  return { fresh: face.via, ...(clash ? { dropped: clash.key } : {}) };
}
interface Answer {
  // How the picture moved since the frame the follower looked at, and that frame's number.
  since: PlaneMap | null;
  frame: number;
}
// One answer from the follower for one card. Returns true when the card is given up.
function apply(track: Track, look: Look, answer: Answer, time: number) {
  if (!look.found) return ++track.misses >= (track.sure ? LOSE_SURE : LOSE);
  track.corners = settle(track.corners, carry(look.found.corners, answer.since));
  track.misses = 0;
  track.heldAt = answer.frame;
  track.seenAt = time;
  track.adrift = 0;
  track.disturbed = 0;
  track.steps++;
  if (look.found.distinct >= AGREE) track.agreeing++;
  return false;
}

function moveTracks(
  tracks: Map<string, Track>,
  step: Pick<Moved, "shift" | "corners">,
  time: number,
) {
  const dropped: string[] = [];
  for (const track of tracks.values()) {
    if (step.shift) {
      track.disturbed = disturbed(track.corners, step.corners) ? track.disturbed + 1 : 0;
      track.corners = carry(track.corners, step.shift);
    } else track.adrift++;
    if (inView(track.corners) && time - track.seenAt <= GONE) continue;
    tracks.delete(track.key);
    dropped.push(track.key);
  }
  return dropped;
}

function visibleMarks(tracks: Map<string, Track>, time: number): LiveMark[] {
  return [...tracks.values()]
    .filter((track) => shown(track, time))
    .map((track) => ({
      key: track.key,
      corners: track.corners,
      id: track.id,
      state: track.sure ? "sure" : track.id ? "seen" : "maybe",
    }));
}

export function tracker(now: () => number) {
  const tracks = new Map<string, Track>();
  let looks = 0;
  return {
    tracks,
    // One camera frame: carry every outline into it. Returns the cards given up:
    // those that left the view, and those nobody has seen for too long.
    moved: (step: Pick<Moved, "shift" | "corners">) => moveTracks(tracks, step, now()),
    // Fold one search result in. `since` maps the searched frame, number `frame`,
    // to the present one, or is null when the camera's motion could not be
    // followed that far. `fresh` cards need registering with the follower.
    seen(faces: readonly Crop[], following: boolean, since: PlaneMap | null = null, frame = 0) {
      const fresh: string[] = [],
        dropped: string[] = [];
      for (const face of faces) {
        const corners = carry(face.corners ?? [], since),
          change = admit(tracks, {
            face,
            corners,
            current: !!since,
            following,
            time: now(),
            frame,
          });
        if (change.fresh) fresh.push(change.fresh);
        if (change.dropped) dropped.push(change.dropped);
      }
      return { fresh, dropped, ready: due(tracks) };
    },
    // The cards the follower should look at next: unconfirmed ones first, then
    // whichever it has not looked at for longest.
    wanted(most: number) {
      const order = [...tracks.values()]
        .sort((a, b) => Number(a.sure) - Number(b.sure) || a.looked - b.looked)
        .slice(0, most);
      for (const track of order) track.looked = ++looks;
      return order;
    },
    // Apply one answer from the follower, measured on an earlier frame.
    followed(results: readonly Step[], answer: Partial<Answer> = {}) {
      const dropped: string[] = [],
        full: Answer = { since: null, frame: 0, ...answer };
      for (const result of results) {
        const track = tracks.get(result.key);
        if (!track || track.placed !== result.placed) continue;
        if (!apply(track, result.look, full, now())) continue;
        tracks.delete(track.key);
        dropped.push(track.key);
      }
      return { dropped, ready: due(tracks) };
    },
    // Every card in view is confirmed and the follower found each on its latest look.
    settled() {
      if (!tracks.size) return false;
      for (const track of tracks.values()) if (!track.sure || track.misses) return false;
      return true;
    },
    // The outlines to draw: only those that can be trusted right now.
    marks: (): LiveMark[] => visibleMarks(tracks, now()),
  };
}
