// Invented library card seeds for demo.kitandbard.com.
import type {
  Annotation,
  CardChapter,
  CardDetail,
  LibraryCard,
  ListenerCard,
} from "../api/types.gen";
import { coverURL, iconURL } from "./art";

const DAY_MS = 86_400_000;

export interface DemoCardSeed {
  card: LibraryCard;
  chapters: CardChapter[];
  annotation: Annotation;
  listenerCard: ListenerCard;
  stream: boolean;
  quarantined: boolean;
}

interface CardSpec {
  id: string;
  title: string;
  author: string;
  series: string;
  description: string;
  kind: "official" | "myo";
  chapters: readonly string[];
  daysAgo: number;
  playedDaysAgo: number | null;
  pinned?: boolean;
  notes?: string;
  visibility?: "library" | "archived";
  stars?: number;
  listeners?: number[];
  stream?: boolean;
  quarantined?: boolean;
  shelfPosition?: number;
}

const CARD_SPECS: readonly CardSpec[] = [
  {
    id: "demoPine",
    title: "The Whispering Pine",
    author: "Clara Meadow",
    series: "Woodland Tales",
    description: "A calm evening adventure through lantern-lit pine woods.",
    kind: "official",
    chapters: ["The Mossy Gate", "Lantern Hollow", "The Owl's Riddle", "Home by Starlight"],
    daysAgo: 45,
    playedDaysAgo: 0,
    pinned: true,
    notes: "Best bedtime card; gentle narrator and steady pacing.",
    stars: 5,
    listeners: [1, 2],
    shelfPosition: 1,
  },
  {
    id: "demoBridge",
    title: "The Lantern Bridge",
    author: "Clara Meadow",
    series: "Woodland Tales",
    description: "Pip the badger crosses the old stone bridge to find a missing map.",
    kind: "official",
    chapters: ["Mist on the River", "Two Stepping Stones", "The Paper Boat", "Lanterns Lit"],
    daysAgo: 38,
    playedDaysAgo: 2,
    stars: 5,
    listeners: [1],
    shelfPosition: 2,
  },
  {
    id: "demoHollow",
    title: "The Mossy Hollow",
    author: "Clara Meadow",
    series: "Woodland Tales",
    description: "Autumn preparations inside the cozy tree hollow.",
    kind: "official",
    chapters: ["Acorn Bread", "Rain on the Bark", "The Warm Hearth"],
    daysAgo: 29,
    playedDaysAgo: 5,
    stars: 4,
    listeners: [1],
    shelfPosition: 3,
  },
  {
    id: "demoStars",
    title: "Starlight Lullabies",
    author: "Quiet Strings Ensemble",
    series: "",
    description: "Soft acoustic lullabies for winding down at bedtime.",
    kind: "official",
    chapters: ["Moonlit Meadow", "Firefly Drift", "Sleepy Clouds"],
    daysAgo: 60,
    playedDaysAgo: 1,
    pinned: true,
    notes: "Works well with a 15-minute sleep timer.",
    stars: 5,
    listeners: [2],
  },
  {
    id: "demoJazz",
    title: "Cozy Rainy Day Radio",
    author: "Family Stream",
    series: "",
    description: "Gentle instrumental stream for drawing and quiet afternoons.",
    kind: "myo",
    chapters: ["Rainy Afternoon Jazz"],
    daysAgo: 21,
    playedDaysAgo: 0,
    pinned: true,
    notes: "Sample internet radio stream card.",
    stars: 4,
    listeners: [1, 2],
    stream: true,
  },
  {
    id: "demoTrain",
    title: "Grandpa's Train Stories",
    author: "Grandpa Arthur",
    series: "Family Recordings",
    description: "Home-recorded tales of steam engines and mountain tunnels.",
    kind: "myo",
    chapters: ["The Red Caboose", "Crossing Pine Pass", "Whistle at Dusk"],
    daysAgo: 18,
    playedDaysAgo: 1,
    pinned: true,
    notes: "Recorded in Studio on Thanksgiving weekend.",
    stars: 5,
    listeners: [1, 2],
  },
  {
    id: "demoSpace",
    title: "Little Explorer's Space Atlas",
    author: "Dr. M. Nova",
    series: "Curious Minds",
    description: "Audio field guide to planets, moons, and comets.",
    kind: "official",
    chapters: ["Liftoff", "Rings of Saturn", "Icy Comets", "Red Dust of Mars", "Back to Earth"],
    daysAgo: 14,
    playedDaysAgo: 3,
    stars: 4,
    listeners: [1],
  },
  {
    id: "demoMorning",
    title: "Morning Stretch & Songs",
    author: "Kit & Bard Demo",
    series: "",
    description: "Upbeat songs for getting dressed and brushing teeth.",
    kind: "myo",
    chapters: ["Stretch to the Ceiling", "Two-Minute Brush", "Shoes by the Door"],
    daysAgo: 12,
    playedDaysAgo: 0,
    stars: 4,
    listeners: [2],
  },
  {
    id: "demoDragon",
    title: "Secret Birthday Dragon",
    author: "H. Spark",
    series: "",
    description: "Held until the birthday surprise next month.",
    kind: "official",
    chapters: ["The Warm Egg", "First Spark", "Wing Practice"],
    daysAgo: 2,
    playedDaysAgo: null,
    quarantined: true,
  },
  {
    id: "demoSnow",
    title: "Winter Snowflakes",
    author: "Clara Meadow",
    series: "Seasonal",
    description: "Archived out of everyday view until winter returns.",
    kind: "official",
    chapters: ["First Flurry", "Mitten Weather", "Hot Cocoa"],
    daysAgo: 90,
    playedDaysAgo: 40,
    visibility: "archived",
    stars: 4,
  },
];

function makeChapters(cardId: string, titles: readonly string[], stream: boolean): CardChapter[] {
  const icon = iconURL(cardId);
  return titles.map((title, idx) => {
    const key = String(idx + 1).padStart(2, "0");
    const duration = stream ? null : 280 + idx * 65;
    return {
      key,
      title,
      icon_url: icon,
      duration,
      label: String(idx + 1),
      tracks: [
        {
          key,
          title,
          icon_url: icon,
          duration,
          type: stream ? "stream" : "audio",
          format: stream ? "mp3" : "aac",
          label: String(idx + 1),
        },
      ],
    };
  });
}

function buildSeed(now: number, spec: CardSpec): DemoCardSeed {
  const stream = Boolean(spec.stream);
  const chapters = makeChapters(spec.id, spec.chapters, stream);
  const duration = stream ? null : chapters.reduce((sum, ch) => sum + (ch.duration ?? 0), 0);
  const addedAt = now - spec.daysAgo * DAY_MS;
  return {
    card: {
      id: spec.id,
      title: spec.title,
      cover_url: coverURL(spec.id),
      author: spec.author,
      series: spec.series,
      description: spec.description,
      kind: spec.kind,
      duration,
      added_at: addedAt,
      changed_at: addedAt,
      played_at: spec.playedDaysAgo === null ? null : now - spec.playedDaysAgo * DAY_MS,
      ...(spec.shelfPosition ? { shelf_position: spec.shelfPosition } : {}),
    },
    chapters,
    annotation: {
      card_id: spec.id,
      visibility: spec.visibility ?? "library",
      pinned: Boolean(spec.pinned),
      notes: spec.notes ?? "",
      revision: 1,
    },
    listenerCard: {
      card_id: spec.id,
      listeners: spec.listeners ?? [],
      stars: spec.stars ?? 0,
      revision: 1,
    },
    stream,
    quarantined: Boolean(spec.quarantined),
  };
}

export function createDemoCards(now: number): DemoCardSeed[] {
  return CARD_SPECS.map((spec) => buildSeed(now, spec));
}

export function buildCardDetail(seed: DemoCardSeed): CardDetail {
  return {
    card: { ...seed.card },
    chapters: seed.chapters,
    metadata: [
      ...(seed.card.author ? [{ key: "author", value: seed.card.author }] : []),
      ...(seed.card.series ? [{ key: "series", value: seed.card.series }] : []),
    ],
    contents_available: true,
    revision: `detail-${seed.card.id}-1`,
  };
}
