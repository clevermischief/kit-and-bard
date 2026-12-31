// Original invented storybook cover and 16x16 icon SVGs for demo.kitandbard.com.
// Zero real covers, zero external URLs; every hash matches isLocalArtwork() (64 hex chars).

export interface DemoArtSpec {
  readonly id: string;
  readonly coverHash: string;
  readonly iconHash: string;
  readonly bgTop: string;
  readonly bgBottom: string;
  readonly accent: string;
  readonly fg: string;
  readonly motif:
    | "pine"
    | "bridge"
    | "hollow"
    | "stars"
    | "rain"
    | "train"
    | "planet"
    | "sun"
    | "dragon"
    | "snow";
}

function hash64(seed: string): string {
  return seed.padStart(64, "a");
}

export const DEMO_ART: readonly DemoArtSpec[] = [
  {
    id: "demoPine",
    coverHash: hash64("1001"),
    iconHash: hash64("2001"),
    bgTop: "#1a3c34",
    bgBottom: "#2f6b5a",
    accent: "#e9b949",
    fg: "#f4efe6",
    motif: "pine",
  },
  {
    id: "demoBridge",
    coverHash: hash64("1002"),
    iconHash: hash64("2002"),
    bgTop: "#22334a",
    bgBottom: "#3e5f82",
    accent: "#f2a65a",
    fg: "#f7f3eb",
    motif: "bridge",
  },
  {
    id: "demoHollow",
    coverHash: hash64("1003"),
    iconHash: hash64("2003"),
    bgTop: "#2b4228",
    bgBottom: "#557a46",
    accent: "#f0c869",
    fg: "#f8f4e8",
    motif: "hollow",
  },
  {
    id: "demoStars",
    coverHash: hash64("1004"),
    iconHash: hash64("2004"),
    bgTop: "#131b30",
    bgBottom: "#283963",
    accent: "#f7d674",
    fg: "#eef2ff",
    motif: "stars",
  },
  {
    id: "demoJazz",
    coverHash: hash64("1005"),
    iconHash: hash64("2005"),
    bgTop: "#36253b",
    bgBottom: "#634268",
    accent: "#7fd1c7",
    fg: "#faf5f0",
    motif: "rain",
  },
  {
    id: "demoTrain",
    coverHash: hash64("1006"),
    iconHash: hash64("2006"),
    bgTop: "#5c2b22",
    bgBottom: "#9c4d3b",
    accent: "#f2c14e",
    fg: "#fcf8f2",
    motif: "train",
  },
  {
    id: "demoSpace",
    coverHash: hash64("1007"),
    iconHash: hash64("2007"),
    bgTop: "#101828",
    bgBottom: "#2a2b5f",
    accent: "#ff8c61",
    fg: "#f4f6ff",
    motif: "planet",
  },
  {
    id: "demoMorning",
    coverHash: hash64("1008"),
    iconHash: hash64("2008"),
    bgTop: "#c96a2b",
    bgBottom: "#f2b84b",
    accent: "#fff4cc",
    fg: "#2d1b0f",
    motif: "sun",
  },
  {
    id: "demoDragon",
    coverHash: hash64("1009"),
    iconHash: hash64("2009"),
    bgTop: "#1e4b45",
    bgBottom: "#3a8c7a",
    accent: "#f59e0b",
    fg: "#f5f8f5",
    motif: "dragon",
  },
  {
    id: "demoSnow",
    coverHash: hash64("100a"),
    iconHash: hash64("200a"),
    bgTop: "#2b4d6e",
    bgBottom: "#6ea4cc",
    accent: "#ffffff",
    fg: "#f5fbff",
    motif: "snow",
  },
];

function coverMotif(spec: DemoArtSpec): string {
  const { accent: a, fg: f } = spec;
  switch (spec.motif) {
    case "pine":
      return `<polygon points="150,70 90,190 210,190" fill="${f}" opacity="0.9"/><polygon points="150,120 75,245 225,245" fill="${f}" opacity="0.75"/><rect x="136" y="245" width="28" height="45" rx="6" fill="${a}"/><circle cx="220" cy="88" r="18" fill="${a}"/>`;
    case "bridge":
      return `<path d="M40,220 Q150,140 260,220" stroke="${f}" stroke-width="18" fill="none"/><circle cx="150" cy="115" r="24" fill="${a}"/><rect x="75" y="185" width="12" height="55" fill="${f}"/><rect x="213" y="185" width="12" height="55" fill="${f}"/>`;
    case "hollow":
      return `<ellipse cx="150" cy="215" rx="75" ry="90" fill="${f}" opacity="0.25"/><ellipse cx="150" cy="225" rx="42" ry="54" fill="${a}" opacity="0.9"/><circle cx="100" cy="110" r="14" fill="${a}"/><circle cx="205" cy="130" r="10" fill="${a}"/>`;
    case "stars":
      return `<circle cx="155" cy="145" r="48" fill="${a}"/><circle cx="176" cy="134" r="42" fill="${spec.bgTop}"/><circle cx="84" cy="96" r="6" fill="${f}"/><circle cx="225" cy="215" r="5" fill="${f}"/><circle cx="98" cy="240" r="7" fill="${a}"/>`;
    case "rain":
      return `<ellipse cx="150" cy="140" rx="72" ry="38" fill="${f}" opacity="0.9"/><line x1="108" y1="196" x2="96" y2="238" stroke="${a}" stroke-width="8" stroke-linecap="round"/><line x1="150" y1="196" x2="138" y2="246" stroke="${a}" stroke-width="8" stroke-linecap="round"/><line x1="192" y1="196" x2="180" y2="238" stroke="${a}" stroke-width="8" stroke-linecap="round"/>`;
    case "train":
      return `<rect x="72" y="145" width="156" height="72" rx="14" fill="${f}"/><rect x="172" y="108" width="44" height="44" rx="8" fill="${a}"/><circle cx="110" cy="230" r="20" fill="${a}"/><circle cx="190" cy="230" r="20" fill="${a}"/>`;
    case "planet":
      return `<circle cx="150" cy="175" r="52" fill="${a}"/><ellipse cx="150" cy="175" rx="95" ry="24" transform="rotate(-18 150 175)" stroke="${f}" stroke-width="10" fill="none"/><circle cx="72" cy="94" r="6" fill="${f}"/><circle cx="232" cy="108" r="5" fill="${f}"/>`;
    case "sun":
      return `<circle cx="150" cy="175" r="56" fill="${a}"/><path d="M40,265 Q150,215 260,265 L260,340 L40,340 Z" fill="${f}" opacity="0.22"/>`;
    case "dragon":
      return `<path d="M85,245 C95,145 145,105 205,135 C225,145 232,175 210,192 C185,210 155,192 148,245 Z" fill="${a}"/><circle cx="192" cy="152" r="7" fill="${spec.bgTop}"/>`;
    case "snow":
      return `<g stroke="${a}" stroke-width="10" stroke-linecap="round"><line x1="150" y1="95" x2="150" y2="255"/><line x1="80" y1="135" x2="220" y2="215"/><line x1="220" y1="135" x2="80" y2="215"/></g>`;
  }
}

export function renderCoverSVG(spec: DemoArtSpec): string {
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 400" width="300" height="400">`,
    `<defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1">`,
    `<stop offset="0%" stop-color="${spec.bgTop}"/>`,
    `<stop offset="100%" stop-color="${spec.bgBottom}"/>`,
    `</linearGradient></defs>`,
    `<rect width="300" height="400" rx="22" fill="url(#g)"/>`,
    `<rect x="16" y="16" width="268" height="368" rx="14" fill="none" stroke="${spec.fg}" stroke-opacity="0.22" stroke-width="2"/>`,
    coverMotif(spec),
    `</svg>`,
  ].join("");
}

export function renderIconSVG(spec: DemoArtSpec): string {
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16" shape-rendering="crispEdges">`,
    `<rect width="16" height="16" fill="${spec.bgTop}"/>`,
    `<rect x="4" y="4" width="8" height="8" fill="${spec.accent}"/>`,
    `<rect x="6" y="6" width="4" height="4" fill="${spec.fg}"/>`,
    `</svg>`,
  ].join("");
}

export function coverURL(cardId: string): string {
  const spec = DEMO_ART.find((entry) => entry.id === cardId) ?? DEMO_ART[0];
  return `/api/v1/artwork/${spec?.coverHash ?? hash64("1001")}`;
}

export function iconURL(cardId: string): string {
  const spec = DEMO_ART.find((entry) => entry.id === cardId) ?? DEMO_ART[0];
  return `/api/v1/artwork/${spec?.iconHash ?? hash64("2001")}`;
}

export function heraldCoverURL(cardId: string): string {
  return `/api/herald/v1/art/${cardId}`;
}

export function buildDemoArtworkMap(): Map<string, string> {
  const files = new Map<string, string>();
  for (const spec of DEMO_ART) {
    const cover = renderCoverSVG(spec);
    const icon = renderIconSVG(spec);
    files.set(`/api/v1/artwork/${spec.coverHash}`, cover);
    files.set(`/api/v1/artwork/${spec.coverHash}/tile1`, cover);
    files.set(`/api/v1/artwork/${spec.iconHash}`, icon);
    files.set(`/api/herald/v1/art/${spec.id}`, cover);
    files.set(`/api/herald/v1/art/${spec.id}-icon`, icon);
  }
  return files;
}
