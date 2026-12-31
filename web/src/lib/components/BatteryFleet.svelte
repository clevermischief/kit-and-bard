<script lang="ts">
  // Every player's battery at once: each player's level now, then one chart with a line
  // per player in its shell colour and its forecast dashed, without the likely range, which
  // would hide the other players. Tapping a player opens its own chart with the range.
  // Time when no player has a line is cut down to a narrow break, as on one player's chart.
  import type { PlayerView } from "../api/types.gen";
  import { stretches } from "../battery-curve";
  import { getBatteryReport } from "../battery";
  import { getBatteryOutlook } from "../battery-forecast";
  import { fleetWindow, type FleetLine } from "../battery-fleet";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import BatteryFleetChart from "./BatteryFleetChart.svelte";

  let {
    players,
    hours,
    onchoose,
  }: { players: PlayerView[]; hours: number; onchoose: (id: string) => void } = $props();

  let lines = $state.raw<FleetLine[]>([]);
  let loading = $state(false);
  let failed = $state(false);
  let now = $state(Date.now());
  let win = $derived(fleetWindow(now, hours));
  let ids = $derived(players.map((p) => p.id).join(","));
  let paint = $derived(new Map(players.map((p) => [p.id, shellPaint(p.shell_colour)])));
  let names = $derived(new Map(players.map((p) => [p.id, p.name])));

  // One report and one forecast per player; a forecast that fails only leaves its dashes out.
  $effect(() => {
    // Only a change of players or range fetches again, not each live level.
    const range = hours;
    const shown = ids.split(",").filter(Boolean);
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 20000);
    loading = true;
    failed = false;
    void Promise.all(
      shown.map(async (id) => {
        const [report, outlook] = await Promise.all([
          getBatteryReport(id, range, controller.signal),
          getBatteryOutlook(id, controller.signal).catch(() => null),
        ]);
        return { id, stretches: stretches(report), forecast: outlook?.forecast ?? null };
      }),
    )
      .then((next) => {
        if (!controller.signal.aborted) {
          lines = next;
          now = Date.now();
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) failed = true;
      })
      .finally(() => {
        clearTimeout(timeout);
        if (!controller.signal.aborted) loading = false;
      });
    return () => {
      clearTimeout(timeout);
      controller.abort();
    };
  });

  let empty = $derived(
    !loading && lines.length > 0 && lines.every((line) => line.stretches.length === 0),
  );
</script>

<ul class="levels" aria-label={m.battery_fleet_now()}>
  {#each players as p (p.id)}
    <li>
      <button type="button" onclick={() => onchoose(p.id)} style={`--line:${paint.get(p.id)}`}>
        <i aria-hidden="true"></i><span class="name">{p.name}</span>
        <b>
          {p.battery === null ? m.battery_fleet_unknown() : m.battery_percent({ level: p.battery })}
        </b>
        <small>
          {p.connection !== "online"
            ? m.battery_fleet_last_known()
            : p.charging
              ? m.player_charging()
              : ""}
        </small>
      </button>
    </li>
  {/each}
</ul>
{#if failed}<p role="alert">{m.battery_failed()}</p>{/if}
{#if loading && lines.length === 0}<p role="status">{m.battery_loading()}</p>{/if}
{#if empty}<p class="muted">{m.battery_empty()}</p>{:else if lines.length}
  <BatteryFleetChart {lines} {win} {paint} {names} {onchoose} />
{/if}

<style>
  .levels {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(11rem, calc(50% - 0.25rem)), 1fr));
    gap: 0.5rem;
    list-style: none;
  }
  .levels button {
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: 0.1rem 0.5rem;
    width: 100%;
    min-height: var(--hit-target);
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    text-align: start;
  }
  .levels button:hover,
  .levels button:focus-visible {
    border-color: var(--line);
    outline: none;
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .levels i {
    width: 0.75rem;
    height: 0.75rem;
    border-radius: 50%;
    background: var(--line);
    border: 1px solid var(--shell-outline);
  }
  .levels .name {
    min-width: 0;
    overflow-wrap: anywhere;
    font-weight: 600;
  }
  .levels b {
    font-variant-numeric: tabular-nums;
  }
  .levels small {
    grid-column: 2 / -1;
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
</style>
