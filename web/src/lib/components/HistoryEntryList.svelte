<script lang="ts">
  import { dateTime } from "../time-format";
  import { m } from "../paraglide/messages.js";
  import { groupByDay, relativeDay } from "../history";
  import type { Entry } from "../api/types.gen";
  import HistoryEntryRow from "./HistoryEntryRow.svelte";
  import Button from "./Button.svelte";

  let {
    entries,
    shells,
    next,
    loading,
    oninspect,
    onmore,
  }: {
    entries: Entry[];
    shells: ReadonlyMap<string, string>;
    next: string;
    loading: boolean;
    oninspect: (entry: Entry, event: MouseEvent) => void;
    onmore: () => void;
  } = $props();

  const dates = dateTime({ dateStyle: "medium", timeStyle: "short" });
  const times = dateTime({ timeStyle: "short" });
  const days = dateTime({ weekday: "long", day: "numeric", month: "long" });
  let groups = $derived(groupByDay(entries));

  function dayTitle(day: string): string {
    const relative = relativeDay(day, new Date());
    return relative === "today"
      ? m.history_today()
      : relative === "yesterday"
        ? m.history_yesterday()
        : days.format(new Date(`${day}T12:00:00`));
  }

  function listened(entry: Entry): string {
    const seconds = Math.floor((entry.ended_at - entry.started_at) / 1000);
    return seconds < 60
      ? m.history_listened_seconds({ seconds: String(seconds) })
      : m.history_listened_minutes({ minutes: String(Math.round(seconds / 60)) });
  }
</script>

{#each groups as group (group.day)}
  <h3 class="day">{dayTitle(group.day)}</h3>
  <ol class="entries">
    {#each group.entries as entry (entry.id)}
      <HistoryEntryRow
        {entry}
        shell={shells.get(entry.player_id) ?? "var(--border-subtle)"}
        time={times.format(entry.started_at)}
        exact={dates.format(entry.started_at)}
        listened={entry.ended_at > entry.started_at ? listened(entry) : ""}
        {oninspect}
      />
    {/each}
  </ol>
{/each}
{#if next}<div class="more">
    <Button label={m.history_more()} pending={loading} onclick={onmore} />
  </div>{/if}

<style>
  .day {
    margin: 1.25rem 0 0.5rem;
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  .entries {
    list-style: none;
    padding: 0;
    display: grid;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    overflow: hidden;
    container: history-day / inline-size;
  }
  .more {
    display: flex;
    justify-content: center;
    margin-block: 1.25rem;
  }
</style>
