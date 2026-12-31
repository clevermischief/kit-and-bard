// Invented players, hardware, listeners, routines, history & battery fixtures for demo.kitandbard.com.
import type {
  Entry,
  HardwareView,
  Listener,
  PlayerPreference,
  PlayerView,
  RoutineRunView,
  RoutineView,
  View as BookmarkView,
} from "../api/types.gen";
import { coverURL, iconURL } from "./art";
export { createDemoBatterySamples } from "./fixtures-battery";
export { buildCardDetail, createDemoCards, type DemoCardSeed } from "./fixtures-cards";

const DAY_MS = 86_400_000;
const HOUR_MS = 3_600_000;

const INITIAL_REV = "1".padStart(64, "0");

function readingNookPlayer(now: number): PlayerView {
  return {
    id: "demo-reading-nook",
    name: "Reading Nook",
    model: "v3",
    firmware: "v2.24.0",
    shell_colour: "sage",
    connection: "online",
    mqtt_session: "connected",
    playback: "playing",
    card_presence: "physical",
    card_inserted: true,
    active_card_id: "demoPine",
    display_card_id: "demoPine",
    last_card_id: "demoPine",
    active_chapter_key: "02",
    active_track_key: "02",
    card_title: "The Whispering Pine",
    last_card: "The Whispering Pine",
    slot_card_title: "The Whispering Pine",
    chapter_title: "Lantern Hollow",
    track_title: "Lantern Hollow",
    chapter_number: 2,
    chapter_label: "2",
    cover_url: coverURL("demoPine"),
    last_cover_url: coverURL("demoPine"),
    slot_cover_url: coverURL("demoPine"),
    icon_url: iconURL("demoPine"),
    stream: false,
    position: 118,
    duration: 345,
    position_observed_at: now,
    battery: 86,
    charging: true,
    volume: 38,
    volume_step: 6,
    volume_max: 12,
    day_mode: true,
    day_night: { day_max: 12, night_max: 5, day_starts: "07:00", night_starts: "19:30" },
    observed_at: now,
    last_message_at: now,
    last_update_at: now,
    control_revision: INITIAL_REV,
    can_control_playback: true,
    can_start_card: true,
    can_refresh: true,
    can_control_light: true,
    sleep_timer_active: false,
    sleep_timer_seconds: null,
    sleep_timer_observed_at: now,
    streaming_since: 0,
    session: null,
  };
}

function backpackMiniPlayer(now: number): PlayerView {
  return {
    id: "demo-backpack-mini",
    name: "Backpack Mini",
    model: "minie",
    firmware: "v2.24.0",
    shell_colour: "orange",
    connection: "online",
    mqtt_session: "connected",
    playback: "paused",
    card_presence: "remote",
    card_inserted: false,
    active_card_id: "demoJazz",
    display_card_id: "demoJazz",
    last_card_id: "demoJazz",
    active_chapter_key: "01",
    active_track_key: "01",
    card_title: "Cozy Rainy Day Radio",
    last_card: "Cozy Rainy Day Radio",
    slot_card_title: "",
    chapter_title: "Rainy Afternoon Jazz",
    track_title: "Rainy Afternoon Jazz",
    chapter_number: 1,
    chapter_label: "1",
    cover_url: coverURL("demoJazz"),
    last_cover_url: coverURL("demoJazz"),
    slot_cover_url: "",
    icon_url: iconURL("demoJazz"),
    stream: true,
    position: null,
    duration: null,
    position_observed_at: now,
    battery: 42,
    charging: false,
    headphone_connection: "wired",
    headphone_volume_limited: true,
    volume: 32,
    volume_step: 5,
    volume_max: 10,
    day_mode: true,
    day_night: { day_max: 10, night_max: 4, day_starts: "07:00", night_starts: "19:30" },
    observed_at: now,
    last_message_at: now,
    last_update_at: now,
    control_revision: INITIAL_REV,
    can_control_playback: true,
    can_start_card: true,
    can_refresh: true,
    can_control_light: false,
    sleep_timer_active: false,
    sleep_timer_seconds: null,
    sleep_timer_observed_at: now,
    streaming_since: now - 600_000,
    session: null,
  };
}

function bedtimeMiniPlayer(now: number): PlayerView {
  return {
    id: "demo-bedtime-mini",
    name: "Bedtime Mini",
    model: "mini",
    firmware: "v2.23.4",
    shell_colour: "blue",
    connection: "offline",
    mqtt_session: "disconnected",
    playback: "stopped",
    card_presence: "none",
    card_inserted: false,
    active_card_id: "",
    display_card_id: "",
    last_card_id: "demoStars",
    active_chapter_key: "",
    active_track_key: "",
    card_title: "",
    last_card: "Starlight Lullabies",
    slot_card_title: "",
    chapter_title: "",
    track_title: "",
    chapter_number: 0,
    chapter_label: "",
    cover_url: "",
    last_cover_url: coverURL("demoStars"),
    slot_cover_url: "",
    icon_url: "",
    stream: false,
    position: null,
    duration: null,
    position_observed_at: now - 4 * HOUR_MS,
    battery: 18,
    charging: false,
    volume: 25,
    volume_step: null,
    volume_max: null,
    day_mode: null,
    day_night: null,
    observed_at: now - 4 * HOUR_MS,
    last_message_at: now - 4 * HOUR_MS,
    last_update_at: now - 4 * HOUR_MS,
    control_revision: INITIAL_REV,
    can_control_playback: false,
    can_start_card: false,
    can_refresh: false,
    can_control_light: false,
    sleep_timer_active: null,
    sleep_timer_seconds: null,
    sleep_timer_observed_at: 0,
    streaming_since: 0,
    session: null,
  };
}

export function createDemoPlayers(now: number): PlayerView[] {
  return [readingNookPlayer(now), backpackMiniPlayer(now), bedtimeMiniPlayer(now)];
}

export function createDemoPreferences(players: PlayerView[]): PlayerPreference[] {
  return players.map((p) => ({
    id: p.id,
    name: p.name,
    alias: "",
    shell_colour: p.shell_colour,
    hidden: false,
    history_paused: false,
  }));
}

export function createDemoHardware(players: PlayerView[], now: number): Map<string, HardwareView> {
  const map = new Map<string, HardwareView>();
  for (const p of players) {
    map.set(p.id, {
      player_id: p.id,
      revision: "hw-rev-1",
      read_at: now,
      day_max: p.day_night?.day_max ?? 12,
      night_max: p.day_night?.night_max ?? 5,
      day_starts: p.day_night?.day_starts ?? "07:00",
      night_starts: p.day_night?.night_starts ?? "19:30",
      alarms_supported: true,
      headphone_volume_limited: p.headphone_volume_limited ?? false,
      alarms: [
        {
          index: 0,
          editable: true,
          copyable: true,
          setting: {
            days: [false, true, true, true, true, true, false],
            time: "07:00",
            sound: "demoMorning",
            volume: 6,
            enabled: true,
          },
        },
      ],
    });
  }
  return map;
}

export function createDemoListeners(): Listener[] {
  return [
    {
      id: 1,
      name: "Pip",
      colour: "sage",
      players: ["demo-reading-nook", "demo-backpack-mini"],
      revision: 1,
    },
    {
      id: 2,
      name: "Wren",
      colour: "orange",
      players: ["demo-bedtime-mini", "demo-reading-nook"],
      revision: 1,
    },
  ];
}

export function createDemoRoutines(now: number): {
  routines: RoutineView[];
  runs: RoutineRunView[];
} {
  const routines: RoutineView[] = [
    {
      id: 1,
      revision: 1,
      updated_at: now - 3 * DAY_MS,
      name: "Bedtime Wind-Down",
      enabled: true,
      days: "1111111",
      times: ["19:30"],
      players: ["demo-reading-nook"],
      steps: [
        { type: "light", colour: "#f59e0b" },
        { type: "volume", level: 5 },
        { type: "play", card_id: "demoPine", chapter_key: "01", track_key: "01" },
        { type: "sleep", seconds: 1800 },
      ],
    },
    {
      id: 2,
      revision: 1,
      updated_at: now - 5 * DAY_MS,
      name: "Gentle Morning Wake-Up",
      enabled: true,
      days: "0111110",
      times: ["07:00"],
      players: ["demo-reading-nook", "demo-backpack-mini"],
      steps: [
        { type: "volume", level: 4 },
        { type: "play", card_id: "demoMorning", chapter_key: "01", track_key: "01" },
        { type: "ramp", from: 4, level: 8, seconds: 180 },
      ],
    },
  ];
  const runs: RoutineRunView[] = [
    {
      id: 101,
      routine_id: 1,
      name: "Bedtime Wind-Down",
      player_id: "demo-reading-nook",
      scheduled: true,
      slot: "19:30",
      status: "done",
      step: 4,
      step_count: 4,
      step_type: "sleep",
      notes: [],
      started_at: now - 20 * HOUR_MS,
      ended_at: now - 20 * HOUR_MS + 15_000,
    },
  ];
  return { routines, runs };
}

const HISTORY_SEEDS = [
  {
    h: 1,
    m: 18,
    p: "demo-reading-nook",
    pn: "Reading Nook",
    c: "demoPine",
    t: "The Whispering Pine",
    k: "02",
    ct: "Lantern Hollow",
    s: "physical",
  },
  {
    h: 5,
    m: 12,
    p: "demo-backpack-mini",
    pn: "Backpack Mini",
    c: "demoMorning",
    t: "Morning Stretch & Songs",
    k: "01",
    ct: "Stretch to the Ceiling",
    s: "routine",
  },
  {
    h: 20,
    m: 26,
    p: "demo-bedtime-mini",
    pn: "Bedtime Mini",
    c: "demoStars",
    t: "Starlight Lullabies",
    k: "01",
    ct: "Moonlit Meadow",
    s: "physical",
  },
  {
    h: 27,
    m: 22,
    p: "demo-reading-nook",
    pn: "Reading Nook",
    c: "demoTrain",
    t: "Grandpa's Train Stories",
    k: "02",
    ct: "Crossing Pine Pass",
    s: "remote",
  },
  {
    h: 44,
    m: 31,
    p: "demo-reading-nook",
    pn: "Reading Nook",
    c: "demoBridge",
    t: "The Lantern Bridge",
    k: "03",
    ct: "The Paper Boat",
    s: "physical",
  },
  {
    h: 70,
    m: 19,
    p: "demo-backpack-mini",
    pn: "Backpack Mini",
    c: "demoSpace",
    t: "Little Explorer's Space Atlas",
    k: "02",
    ct: "Rings of Saturn",
    s: "physical",
  },
] as const;

export function createDemoHistory(now: number): Entry[] {
  return HISTORY_SEEDS.map((r, i) => {
    const end = now - r.h * HOUR_MS;
    return {
      id: `demo-entry-${i + 1}`,
      player_id: r.p,
      player_name: r.pn,
      card_id: r.c,
      card_title: r.t,
      chapter_key: r.k,
      track_key: r.k,
      chapter_title: r.ct,
      track_title: r.ct,
      chapter_label: String(Number(r.k)),
      started_at: end - r.m * 60_000,
      ended_at: end,
      inspectable: true,
      cover_url: coverURL(r.c),
      icon_url: iconURL(r.c),
      source: r.s,
    };
  });
}

export function createDemoBookmarks(now: number): Map<string, BookmarkView> {
  return new Map([
    [
      "demoSpace",
      {
        card_id: "demoSpace",
        enabled: true,
        revision: 1,
        points: [
          {
            id: "bm-1",
            card_id: "demoSpace",
            player_id: "demo-backpack-mini",
            player_name: "Backpack Mini",
            chapter_key: "02",
            track_key: "02",
            chapter_title: "Rings of Saturn",
            track_title: "Rings of Saturn",
            position: 142,
            observed_at: now - 70 * HOUR_MS,
          },
        ],
      },
    ],
  ]);
}
