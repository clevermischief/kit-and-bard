<script lang="ts">
  import { onDestroy } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import {
    beginPause,
    finishPauses,
    observePauses,
    pauseEligible,
    pauseReceipts,
    pauseRequest,
    sendPauseAll,
  } from "../player-pause-all";
  import type { PauseRow, PauseStatus } from "../player-pause-all";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { players }: { players: PlayerView[] } = $props();
  let busy = $state(false);
  let rows = $state<PauseRow[]>([]);
  let controller: AbortController | null = null;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  let waiting = $derived(rows.some((row) => row.status === "waiting" || row.status === "sending"));
  let visible = $derived(rows.filter((row) => players.some((player) => player.id === row.id)));

  function label(status: PauseStatus): string {
    if (status === "sending") return m.pause_all_sending();
    if (status === "waiting") return m.pause_all_waiting();
    if (status === "paused") return m.pause_all_paused();
    if (status === "changed") return m.pause_all_changed();
    if (status === "unavailable") return m.pause_all_unavailable();
    if (status === "skipped") return m.pause_all_skipped();
    if (status === "not_sent") return m.pause_all_not_sent();
    return m.pause_all_unconfirmed();
  }

  async function send() {
    if (busy || waiting || !players.some(pauseEligible)) return;
    const input = pauseRequest(players);
    rows = beginPause(players);
    busy = true;
    clearTimeout(deadline);
    controller = new AbortController();
    const request = controller;
    const networkDeadline = setTimeout(() => request.abort(), 6000);
    try {
      rows = pauseReceipts(rows, await sendPauseAll(input, request.signal));
      rows = observePauses(rows, players);
      deadline = setTimeout(() => (rows = finishPauses(rows)), 5000);
    } catch {
      rows = finishPauses(rows);
    } finally {
      clearTimeout(networkDeadline);
      busy = false;
      controller = null;
    }
  }

  $effect(() => {
    const next = observePauses(rows, players);
    if (next !== rows) rows = next;
  });

  onDestroy(() => {
    clearTimeout(deadline);
    controller?.abort();
  });
</script>

<!-- The bedtime button: one tap pauses every visible player that is playing. -->
<div class="grid min-w-0 gap-2">
  <div class="pause-all">
    <Button
      variant="primary"
      icon="pause"
      label={m.pause_all_action()}
      pending={busy}
      disabled={waiting || !players.some(pauseEligible)}
      onclick={() => void send()}
    />
  </div>
  {#if visible.length > 0}
    <section
      aria-label={m.pause_all_results()}
      class="grid gap-2 rounded-lg border border-border bg-surface p-3 text-sm"
    >
      <p role="status">{busy || waiting ? m.pause_all_progress() : m.pause_all_finished()}</p>
      <p class="text-muted">{m.pause_all_hint()}</p>
      <ul class="grid gap-2">
        {#each visible as row (row.id)}
          <li>{players.find((player) => player.id === row.id)?.name}: {label(row.status)}</li>
        {/each}
      </ul>
    </section>
  {/if}
</div>

<style>
  @media (max-width: 639px) {
    .pause-all :global(.kb-button) {
      width: 100%;
      min-height: 3.25rem;
      font-size: 1rem;
    }
  }
</style>
