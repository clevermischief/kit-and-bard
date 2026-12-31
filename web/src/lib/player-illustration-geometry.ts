// Approximate body dimensions in millimeters. Keep measured values separate from display scale.
export const MINI_MM = {
  width: 70.5,
  height: 70.3,
  jacketThickness: 2.6,
  jacketScreenOpening: 23.25,
  jacketSpeakerOpening: 23.25,
  knobDiameter: 21.7,
  thumbGripWidth: 8.7,
  knobGap: 8.5,
  knobTopGap: 8.8,
  knobToScreenGap: 6.6,
  screenSize: 26,
  screenToSpeakerGap: 6,
  speakerHoleDiameter: 2.7,
  speakerWidth: 23.5,
  speakerHeight: 23,
  knobToSpeakerGap: 8.25,
  cardExposure: 22, // Approximate, above the bare housing.
} as const;

// Full-size v3 body measurements, except where marked.
export const FULLSIZE_MM = {
  width: 110,
  height: 110,
  knobDiameter: 20,
  knobTopRise: 7.5, // Highest point of the angled knob above the body top.
  knobSideRise: 6.5, // Outermost point of the angled knob beyond the body side.
  outerRim: 2.8,
  innerRim: 2.25,
  cardExposure: 30.5, // Above the bare body.
  jacketThickness: 4, // Added on every side.
  jacketFrontCover: 6, // How far the jacket's lip reaches over the front, from the body edge.
  cornerRadius: 21.4, // Visual estimate, not measured.
} as const;

// 11 staggered grille rows: 3, 4, ... 3 (38 holes).
export const MINI_SPEAKER_ROWS = [3, 4, 3, 4, 3, 4, 3, 4, 3, 4, 3] as const;

const knobBottom = MINI_MM.knobTopGap + MINI_MM.knobDiameter;
const lowerWidth = MINI_MM.speakerWidth + MINI_MM.screenToSpeakerGap + MINI_MM.screenSize;
const lowerLeft = (MINI_MM.width - lowerWidth) / 2;

// Symmetric knob pair and centred lower assembly; lateral offsets were not measured separately.
export const MINI_FACE = {
  knobCentres: [
    (MINI_MM.width - MINI_MM.knobDiameter - MINI_MM.knobGap) / 2,
    (MINI_MM.width + MINI_MM.knobDiameter + MINI_MM.knobGap) / 2,
  ],
  knobY: MINI_MM.knobTopGap + MINI_MM.knobDiameter / 2,
  screen: {
    x: lowerLeft + MINI_MM.speakerWidth + MINI_MM.screenToSpeakerGap,
    y: knobBottom + MINI_MM.knobToScreenGap,
    size: MINI_MM.screenSize,
  },
  speaker: {
    x: lowerLeft,
    y: knobBottom + MINI_MM.knobToSpeakerGap,
    cx: lowerLeft + MINI_MM.speakerWidth / 2,
    cy: knobBottom + MINI_MM.knobToSpeakerGap + MINI_MM.speakerHeight / 2,
  },
} as const;

// Spread hole edges over the measured field. The jacket masks its outer corners.
const holePitchX = (MINI_MM.speakerWidth - MINI_MM.speakerHoleDiameter) / 3;
const holePitchY =
  (MINI_MM.speakerHeight - MINI_MM.speakerHoleDiameter) / (MINI_SPEAKER_ROWS.length - 1);
export const MINI_SPEAKER_HOLES = MINI_SPEAKER_ROWS.flatMap((count, row) =>
  Array.from({ length: count }, (_, column) => ({
    x: MINI_FACE.speaker.cx + (column - (count - 1) / 2) * holePitchX,
    y: MINI_FACE.speaker.y + MINI_MM.speakerHoleDiameter / 2 + row * holePitchY,
  })),
);

export function miniScreenWindow(jacket: boolean): {
  x: number;
  y: number;
  size: number;
  radius: number;
} {
  const size = jacket ? MINI_MM.jacketScreenOpening : MINI_MM.screenSize;
  const inset = (MINI_MM.screenSize - size) / 2;
  return {
    x: MINI_FACE.screen.x + inset,
    y: MINI_FACE.screen.y + inset,
    size,
    radius: jacket ? 4 : 5,
  };
}

// Deliberate dashboard scale: Mini 156 px, full-size 144 px. The Mini is drawn 50%
// larger: at 104 px it read as too small beside its card. Cards remain
// equal width. Card exposure uses the card's 54 mm width, preserving the shared card scale.
export const MINI_WIDTH_PX = 156;
const miniScale = MINI_WIDTH_PX / MINI_MM.width;
const miniTop = 198 - MINI_MM.height * miniScale;
export const MINI_ART = {
  x: (176 - MINI_WIDTH_PX) / 2,
  y: miniTop,
  scale: miniScale,
  cardTop: miniTop - (70 * MINI_MM.cardExposure) / 54,
} as const;

export function miniScreenPixels(jacket: boolean): {
  x: number;
  y: number;
  size: number;
  radius: number;
} {
  const screen = miniScreenWindow(jacket);
  return {
    x: MINI_ART.x + screen.x * miniScale,
    y: MINI_ART.y + screen.y * miniScale,
    size: screen.size * miniScale,
    radius: screen.radius * miniScale,
  };
}

// The full-size body is drawn 144 px wide with its top-left at (16, 54); local units are mm.
export const FULLSIZE_ART = { x: 16, y: 54, scale: 144 / FULLSIZE_MM.width } as const;

/** Where a knob sits, given how far it rises above the body top and beyond its side. */
export type KnobFit = { angle: number; length: number; mountX: number; mountY: number };

// Inferred model: each knob is a cylinder whose axis is normal to the rounded corner and
// whose base sits on the corner arc. Its silhouette's far corners give the two measured
// rises, which fixes the tilt and the visible length. Angle is in degrees from vertical.
export function fitFullsizeKnob(): KnobFit {
  const { cornerRadius: r, knobTopRise: top, knobSideRise: side, knobDiameter } = FULLSIZE_MM;
  const half = knobDiameter / 2;
  const reach = (theta: number) =>
    (2 * r + top + side) / (Math.cos(theta) + Math.sin(theta)) - half;
  const miss = (theta: number) =>
    (reach(theta) - half) * (Math.cos(theta) - Math.sin(theta)) - (top - side);
  let low = 0;
  let high = Math.PI / 2;
  for (let step = 0; step < 50; step++) {
    const mid = (low + high) / 2;
    if (miss(mid) > 0) low = mid;
    else high = mid;
  }
  const theta = (low + high) / 2;
  return {
    angle: (theta * 180) / Math.PI,
    length: reach(theta) - r,
    mountX: r - r * Math.sin(theta),
    mountY: r - r * Math.cos(theta),
  };
}

export const FULLSIZE_KNOB = fitFullsizeKnob();

// Card exposure uses the shared 70 px card scale (70 / 54), like the Mini.
export const FULLSIZE_CARD_TOP = FULLSIZE_ART.y - (70 * FULLSIZE_MM.cardExposure) / 54;
