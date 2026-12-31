// Mutable in-memory state for demo.kitandbard.com with instant reset and live SSE emission.
import type {
  BatteryConfig,
  CommandEntry,
  Entry,
  HardwareView,
  HeraldCard,
  HeraldPlayer,
  Listener,
  PlayerList,
  PlayerPreference,
  PlayerView,
  RoutineRunView,
  RoutineView,
  View as BookmarkView,
} from "../api/types.gen";
import { coverURL, heraldCoverURL, iconURL } from "./art";
import {
  createDemoBookmarks,
  createDemoCards,
  createDemoHardware,
  createDemoHistory,
  createDemoListeners,
  createDemoPlayers,
  createDemoPreferences,
  createDemoRoutines,
  type DemoCardSeed,
} from "./fixtures";
import type { SyntheticEventSource } from "./http";

export class DemoState {
  now: number;
  players: PlayerView[] = [];
  preferences: PlayerPreference[] = [];
  prefRevision = 1;
  cards: DemoCardSeed[] = [];
  hardware = new Map<string, HardwareView>();
  listeners: Listener[] = [];
  routines: RoutineView[] = [];
  routineRuns: RoutineRunView[] = [];
  history: Entry[] = [];
  bookmarks = new Map<string, BookmarkView>();
  commands: CommandEntry[] = [];
  batteryConfig: BatteryConfig = {
    revision: 1,
    enabled: true,
    retention_days: 365,
    card_context: true,
  };
  quarantineEnabled = true;
  timezone = "America/New_York";
  nextId = 200;
  revCounter = 1;

  #streams = new Set<SyntheticEventSource>();
  #heraldStreams = new Set<SyntheticEventSource>();

  constructor(now = Date.now()) {
    this.now = now;
    this.reset(now);
  }

  reset(now = Date.now()): void {
    this.now = now;
    this.players = createDemoPlayers(now);
    this.preferences = createDemoPreferences(this.players);
    this.prefRevision = 1;
    this.cards = createDemoCards(now);
    this.hardware = createDemoHardware(this.players, now);
    this.listeners = createDemoListeners();
    const { routines, runs } = createDemoRoutines(now);
    this.routines = routines;
    this.routineRuns = runs;
    this.history = createDemoHistory(now);
    this.bookmarks = createDemoBookmarks(now);
    this.commands = [];
    this.quarantineEnabled = true;
    this.revCounter = 1;
    this.broadcastPlayers();
  }

  nextControlRev(): string {
    this.revCounter += 1;
    return this.revCounter.toString(16).padStart(64, "0");
  }

  visiblePlayers(): PlayerView[] {
    const hidden = new Set(this.preferences.filter((p) => p.hidden).map((p) => p.id));
    const order = new Map(this.preferences.map((p, idx) => [p.id, idx]));
    const aliases = new Map(this.preferences.map((p) => [p.id, p.alias]));
    const colours = new Map(this.preferences.map((p) => [p.id, p.shell_colour]));
    return this.players
      .filter((p) => !hidden.has(p.id))
      .sort((a, b) => (order.get(a.id) ?? 99) - (order.get(b.id) ?? 99))
      .map((p) => ({
        ...p,
        name: aliases.get(p.id) || p.name,
        shell_colour: colours.get(p.id) || p.shell_colour,
      }));
  }

  playerList(): PlayerList {
    return { status: "ready", players: this.visiblePlayers() };
  }

  subscribePlayers(es: SyntheticEventSource): () => void {
    this.#streams.add(es);
    queueMicrotask(() => es.emit("snapshot", this.playerList()));
    return () => this.#streams.delete(es);
  }

  subscribeHerald(es: SyntheticEventSource): () => void {
    this.#heraldStreams.add(es);
    queueMicrotask(() => es.emit("players", this.heraldPlayersEvent()));
    return () => this.#heraldStreams.delete(es);
  }

  broadcastPlayers(): void {
    const snap = this.playerList();
    for (const es of this.#streams) es.emit("snapshot", snap);
    const herald = this.heraldPlayersEvent();
    for (const es of this.#heraldStreams) es.emit("players", herald);
  }

  broadcastRoutine(run: RoutineRunView): void {
    const ev = {
      run_id: run.id,
      routine_id: run.routine_id,
      player_id: run.player_id,
      status: run.status,
      step: run.step,
    };
    for (const es of this.#streams) es.emit("routine", ev);
  }

  tickPlayback(now = Date.now()): void {
    this.now = now;
    let changed = false;
    for (const p of this.players) {
      if (p.connection !== "online") continue;
      p.observed_at = now;
      p.last_message_at = now;
      if (p.playback === "playing" && p.position !== null && p.duration !== null) {
        p.position = p.position + 1 >= p.duration ? 0 : p.position + 1;
        p.position_observed_at = now;
        changed = true;
      }
      if (p.sleep_timer_active && p.sleep_timer_seconds !== null && p.sleep_timer_seconds > 0) {
        p.sleep_timer_seconds -= 1;
        p.sleep_timer_observed_at = now;
        if (p.sleep_timer_seconds === 0) {
          p.sleep_timer_active = false;
          p.playback = "paused";
        }
        changed = true;
      }
    }
    if (changed) this.broadcastPlayers();
  }

  recordCommand(player: PlayerView, action: string, detail: CommandEntry["detail"] = {}): void {
    this.nextId += 1;
    this.commands.unshift({
      id: this.nextId,
      at: Date.now(),
      player_id: player.id,
      player_name: player.name,
      action,
      detail,
      source: { kind: "dashboard", id: 0, name: "Demo browser", via: "web", client_ip: "local" },
      result: "confirmed",
    });
    if (this.commands.length > 50) this.commands.length = 50;
  }

  startCardOnPlayer(
    player: PlayerView,
    cardId: string,
    chapterKey?: string,
    secondsIn?: number | null,
  ): boolean {
    const seed = this.cards.find((c) => c.card.id === cardId);
    if (!seed || player.connection !== "online") return false;
    const chapter = seed.chapters.find((c) => c.key === chapterKey) ?? seed.chapters[0];
    const now = Date.now();
    this.#applyCardMeta(player, seed);
    this.#applyChapterMeta(player, seed, chapter, secondsIn);
    player.position_observed_at = now;
    player.observed_at = now;
    player.last_update_at = now;
    player.control_revision = this.nextControlRev();
    this.recordCommand(player, "play", {
      card_id: seed.card.id,
      chapter_key: player.active_chapter_key,
    });
    this.broadcastPlayers();
    return true;
  }

  #applyCardMeta(player: PlayerView, seed: DemoCardSeed): void {
    player.active_card_id = seed.card.id;
    player.display_card_id = seed.card.id;
    player.last_card_id = seed.card.id;
    player.card_title = seed.card.title;
    player.last_card = seed.card.title;
    player.cover_url = coverURL(seed.card.id);
    player.last_cover_url = coverURL(seed.card.id);
    player.icon_url = iconURL(seed.card.id);
    player.stream = seed.stream;
    player.card_presence =
      player.card_inserted && player.slot_card_title === seed.card.title ? "physical" : "remote";
    player.playback = "playing";
  }

  #applyChapterMeta(
    player: PlayerView,
    seed: DemoCardSeed,
    chapter: DemoCardSeed["chapters"][number] | undefined,
    secondsIn?: number | null,
  ): void {
    if (!chapter) {
      player.active_chapter_key = "01";
      player.active_track_key = "01";
      player.chapter_title = "";
      player.track_title = "";
      player.chapter_number = 1;
      player.chapter_label = "1";
      player.duration = null;
      player.position = seed.stream ? null : Math.max(0, secondsIn ?? 0);
      return;
    }
    const track = chapter.tracks[0];
    player.active_chapter_key = chapter.key;
    player.active_track_key = track ? track.key : chapter.key;
    player.chapter_title = chapter.title;
    player.track_title = track ? track.title : chapter.title;
    player.chapter_number = Math.max(1, seed.chapters.indexOf(chapter) + 1);
    player.chapter_label = chapter.label || String(player.chapter_number);
    player.duration = chapter.duration;
    player.position = seed.stream ? null : Math.max(0, secondsIn ?? 0);
  }

  heraldPlayers(): HeraldPlayer[] {
    return this.visiblePlayers().map((p) => ({
      id: p.id,
      name: p.name,
      model: p.model,
      shell_colour: p.shell_colour,
      online: p.connection === "online",
      connection: p.connection,
      commandable: p.connection === "online",
      can_control: p.can_control_playback,
      can_control_playback: p.can_control_playback,
      can_start_card: p.can_start_card,
      card_presence: p.card_presence,
      playback: p.playback,
      card_id: p.active_card_id,
      card_title: p.card_title,
      cover: p.active_card_id ? heraldCoverURL(p.active_card_id) : "",
      chapter_key: p.active_chapter_key,
      chapter_title: p.chapter_title,
      track_key: p.active_track_key,
      track_title: p.track_title,
      position: p.position,
      duration: p.duration,
      position_observed_at: p.position_observed_at ?? p.observed_at,
      volume: p.volume_step,
      volume_max: p.volume_max,
      day_mode: p.day_mode,
      day_night: p.day_night,
      battery: p.battery,
      charging: p.charging,
    }));
  }

  heraldCards(): HeraldCard[] {
    return this.cards
      .filter((c) => !c.quarantined && c.annotation.visibility === "library")
      .map((c) => ({
        id: c.card.id,
        title: c.card.title,
        cover: heraldCoverURL(c.card.id),
        series: c.card.series,
        added_at: c.card.added_at,
        played_at: c.card.played_at,
        favourite: c.annotation.pinned,
        stars: c.listenerCard.stars,
        people: c.listenerCard.listeners,
        ...(c.card.shelf_position ? { shelf_position: c.card.shelf_position } : {}),
      }));
  }

  heraldPlayersEvent(): {
    open: boolean;
    closed: string;
    status: string;
    players: HeraldPlayer[];
    viewers: number;
  } {
    return { open: true, closed: "", status: "ready", players: this.heraldPlayers(), viewers: 1 };
  }
}
