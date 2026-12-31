<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { getBatteryReport } from "../battery";
  import { getPlayers } from "../players";
  import { watchPlayers } from "../player-stream";
  import type { BatteryReport, PlayerView } from "../api/types.gen";
  import BatteryFleet from "./BatteryFleet.svelte";
  import BatteryTimeline from "./BatteryTimeline.svelte";

  // linked is the player the address names; none shows every player together.
  let { player: linked = "", onchoose }: { player?: string; onchoose?: (id: string) => void } =
    $props();
  let players = $state<PlayerView[]>([]);
  // svelte-ignore state_referenced_locally (initial player selection from the URL; user changes it in this view)
  let player = $state(linked);
  let refreshed = $state(0);
  let hours = $state(36);
  let report = $state<BatteryReport | null>(null);
  let loading = $state(false);
  let failure = $state("");
  let controller: AbortController | null = null;

  async function load() {
    controller?.abort();
    report = null;
    failure = "";
    onchoose?.(player);
    if (!player) {
      loading = false;
      refreshed++;
      return;
    }
    const pending = new AbortController();
    controller = pending;
    const timeout = setTimeout(() => pending.abort(), 15000);
    loading = true;
    try {
      const next = await getBatteryReport(player, hours, pending.signal);
      if (controller === pending && !pending.signal.aborted) report = next;
    } catch (error) {
      if (controller === pending)
        failure = error instanceof Error ? error.message : "battery_request_failed";
    } finally {
      clearTimeout(timeout);
      if (controller === pending) loading = false;
    }
  }

  function fleetChanged(visible: PlayerView[]) {
    const first = players.length === 0;
    players = visible;
    if (player && visible.some((p) => p.id === player)) {
      if (first) void load();
      return;
    }
    controller?.abort();
    controller = null;
    report = null;
    loading = false;
    if (player || first) {
      player = "";
      onchoose?.("");
    }
  }

  onMount(() => {
    let generation = 0,
      active = true;
    const stop = watchPlayers(
      (fleet) => {
        generation++;
        fleetChanged(fleet.status === "ready" ? fleet.players : []);
      },
      () => {},
    );
    void getPlayers()
      .then((fleet) => {
        if (active && generation === 0) fleetChanged(fleet.status === "ready" ? fleet.players : []);
      })
      .catch(() => {
        failure = "battery_request_failed";
      });
    return () => {
      active = false;
      controller?.abort();
      stop();
    };
  });
</script>

<section aria-labelledby="battery-title" class="grid gap-3 pt-3">
  <h3 id="battery-title" class="font-semibold">{m.battery_title()}</h3>
  <p class="text-sm text-muted">{player ? m.battery_help() : m.battery_fleet_help()}</p>
  <form
    onsubmit={(event) => {
      event.preventDefault();
      void load();
    }}
    class="flex flex-wrap gap-3 items-end"
  >
    <div class="grid gap-1 field">
      <label for="battery-player">{m.battery_player()}</label><select
        id="battery-player"
        bind:value={player}
        onchange={() => load()}
        disabled={loading}
      >
        <option value="">{m.battery_all_players()}</option>{#each players as p (p.id)}<option
            value={p.id}
          >
            {p.name}
          </option>{/each}
      </select>
    </div>
    <div class="grid gap-1 field">
      <label for="battery-range">{m.battery_range()}</label><select
        id="battery-range"
        bind:value={hours}
        onchange={() => load()}
        disabled={loading}
      >
        <option value={36}>{m.battery_range_36h()}</option><option value={168}>
          {m.battery_range_7d()}
        </option><option value={720}>{m.battery_range_30d()}</option>
      </select>
    </div>
    <button class="rounded border border-border px-3 py-2" disabled={loading}>
      {m.battery_refresh()}
    </button>
  </form>
  {#if loading}<p role="status">{m.battery_loading()}</p>{/if}
  {#if failure}<p role="alert">
      {failure === "battery_report_too_large" ? m.battery_too_large() : m.battery_failed()}
    </p>{/if}
  {#if !players.length}<p>{m.battery_no_players()}</p>{/if}
  {#if !player && players.length}
    {#key refreshed}<BatteryFleet
        {players}
        {hours}
        onchoose={(id) => {
          player = id;
          void load();
        }}
      />{/key}
  {/if}
  {#if report}
    {#if !report.config.enabled}<p>{m.battery_recording_disabled()}</p>{/if}
    {#key player}<BatteryTimeline {report} {player} />{/key}
  {/if}
</section>

<style>
  select {
    max-width: 100%;
    min-height: 44px;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem;
  }
  .field {
    min-width: 0;
    max-width: 100%;
  }
</style>
