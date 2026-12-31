import { getToday, skipStartTime, steerRun } from "./routines";
import type { RoutinePlanned } from "./api/types.gen";
import { dateTime } from "./time-format";

export class TodaySchedule {
  planned = $state<RoutinePlanned[]>([]);
  failed = $state(false);
  actionFailed = $state(false);
  busy = $state(false);
  timezone = $state<string>();
  clock = $derived(dateTime({ timeStyle: "short", timeZone: this.timezone }));
  private read: AbortController | undefined;
  private player = "";
  private generation = 0;

  watch(player: string) {
    this.player = player;
    this.generation++;
    this.actionFailed = false;
    this.planned = [];
    this.failed = false;
    this.busy = false;
    this.timezone = undefined;
    const minute = setInterval(() => void this.load(), 60_000);
    return () => {
      clearInterval(minute);
      this.read?.abort();
      this.generation++;
    };
  }

  refresh() {
    const timer = setTimeout(() => void this.load(), 250);
    return () => clearTimeout(timer);
  }

  private async load(afterAction = false) {
    if (this.busy && !afterAction) return;
    this.read?.abort();
    const read = new AbortController();
    this.read = read;
    try {
      const view = await getToday(this.player, read.signal);
      if (!read.signal.aborted) {
        this.planned = view.planned;
        this.timezone = view.timezone;
        this.failed = false;
      }
    } catch {
      if (!read.signal.aborted) this.failed = true;
    }
  }

  async act(item: RoutinePlanned) {
    if (this.busy) return;
    const generation = this.generation;
    this.read?.abort();
    this.busy = true;
    this.actionFailed = false;
    let actionFailed = false;
    try {
      if (item.run_id && item.status !== "upcoming") await steerRun(item.run_id, "cancel");
      else await skipStartTime(item.routine_id, this.player, item.slot);
    } catch {
      actionFailed = true;
    }
    if (generation !== this.generation) return;
    await this.load(true);
    if (generation === this.generation) {
      this.busy = false;
      this.actionFailed = actionFailed;
    }
  }
}

// The tile passes its player's id from a player object that is replaced on every snapshot (every
// few seconds). Deriving the id first means only a different player starts over; reading it
// straight in the effects emptied the list and fetched it again each time, so it flashed.
export function todaySchedule(player: () => string, refresh: () => number) {
  const schedule = new TodaySchedule();
  const id = $derived(player());
  const changes = $derived(refresh());
  $effect(() => schedule.watch(id));
  $effect(() => {
    void id;
    void changes;
    return schedule.refresh();
  });
  return schedule;
}
