<script lang="ts">
  import { onDestroy, type Snippet } from "svelte";
  import type { CardDetail, PlayerView } from "../api/types.gen";
  import {
    cardPlayObserved,
    defaultCardPlayer,
    loadLastCardPlayer,
    playCard,
    saveLastCardPlayer,
  } from "../card-detail";
  import { cardStartEnabled, sendPlayerControl } from "../player-controls";
  import { checkStream, streamSummary } from "../streams";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";
  import PlayerPickGrid from "./PlayerPickGrid.svelte";
  let {
    detail,
    players,
    children,
    preferredPlayer = "",
    playLabel = "",
    externalLocked = false,
    onbusy = () => {},
  }: {
    detail: CardDetail;
    players: PlayerView[];
    children?: Snippet<[(chapter: string, track: string) => void, boolean]>;
    preferredPlayer?: string;
    playLabel?: string;
    externalLocked?: boolean;
    onbusy?: (value: boolean) => void;
  } = $props();
  type Target = { player: string; revision: string; card: string; chapter: string; track: string };
  // One or more players. Playing on more than one, or on a player that is
  // busy with another card, asks once more before anything is sent.
  let selected = $state<string[]>([]);
  let chosen = $state(false);
  let busy = $state(false);
  let waiting = $state<Record<string, Target>>({});
  let outcomes = $state<Record<string, "observed" | "failed">>({});
  let attempt = 0;
  let status = $state<"" | "sending" | "waiting" | "done" | "failed" | "checking">("");
  let confirm = $state<{ chapter: string; track: string } | null>(null);
  let request: AbortController | null = null;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  let networkDeadline: ReturnType<typeof setTimeout> | undefined;
  let targets = $derived(
    players.filter((p) => selected.includes(p.id) && p.connection === "online"),
  );
  let single = $derived(targets.length === 1 ? targets[0] : undefined);
  let locked = $derived(busy || Object.keys(waiting).length > 0);
  let ready = $derived(targets.length > 0 && targets.every(cardStartEnabled));
  let disabled = $derived(locked || externalLocked || !ready);
  let interrupted = $derived(
    targets.filter((p) => p.playback === "playing" && p.active_card_id !== detail.card.id),
  );
  const names = (list: PlayerView[]) => list.map((p) => p.name || m.player_unnamed()).join(", ");
  $effect(() => onbusy(locked));
  const remembered = loadLastCardPlayer(globalThis.localStorage);
  $effect(() => {
    if (!chosen && !locked) {
      const first = defaultCardPlayer(players, preferredPlayer || remembered);
      selected = first ? [first] : [];
    }
  });

  function toggle(id: string) {
    chosen = true;
    confirm = null;
    selected = selected.includes(id) ? selected.filter((item) => item !== id) : [...selected, id];
  }
  async function send(chapter: string, track: string) {
    if (disabled) return;
    const run = ++attempt,
      list = targets;
    chosen = true;
    confirm = null;
    outcomes = {};
    if (list.length === 1 && list[0]) saveLastCardPlayer(globalThis.localStorage, list[0].id);
    clearTimeout(deadline);
    busy = true;
    status = "sending";
    waiting = Object.fromEntries(
      list.map((p) => [
        p.id,
        { player: p.id, revision: p.control_revision, card: detail.card.id, chapter, track },
      ]),
    );
    const controller = new AbortController();
    request = controller;
    networkDeadline = setTimeout(() => controller.abort(), 6000);
    const sent = await Promise.allSettled(
      list.map((p) => playCard(detail, p, { chapter, track }, controller.signal)),
    );
    clearTimeout(networkDeadline);
    busy = false;
    request = null;
    if (run !== attempt) return;
    sent.forEach((result, index) => {
      const id = list[index]?.id;
      if (id && waiting[id] && result.status === "rejected") settle(id, "failed");
    });
    if (Object.keys(waiting).length === 0) return finish();
    status = "waiting";
    deadline = setTimeout(() => {
      if (run === attempt) {
        for (const id of Object.keys(waiting)) settle(id, "failed");
        finish();
      }
    }, 5000);
  }
  function settle(id: string, outcome: "observed" | "failed") {
    outcomes = { ...outcomes, [id]: outcome };
    waiting = Object.fromEntries(Object.entries(waiting).filter(([key]) => key !== id));
  }
  function finish() {
    clearTimeout(deadline);
    status = Object.values(outcomes).every((value) => value === "failed") ? "failed" : "done";
  }
  // Before a stream track starts, the server checks it; a stream that is down needs a second,
  // deliberate tap. A failed check never blocks playback.
  let preflight = $state<{ chapter: string; track: string; summary: string } | null>(null);
  let preflighting = $state(false);
  function streamTarget(chapter: string, track: string): { chapter: string; track: string } | null {
    const ch = chapter ? detail.chapters.find((item) => item.key === chapter) : detail.chapters[0];
    const tr = track ? ch?.tracks.find((item) => item.key === track) : ch?.tracks[0];
    return ch?.key && tr?.key && tr.type === "stream" ? { chapter: ch.key, track: tr.key } : null;
  }
  async function play(chapter: string, track: string) {
    if (disabled || preflighting) return;
    preflight = null;
    confirm = null;
    const target = streamTarget(chapter, track);
    if (target) {
      preflighting = true;
      try {
        const result = await checkStream(detail.card.id, target.chapter, target.track, false);
        if (result.status !== "up") {
          preflight = { chapter, track, summary: streamSummary(result) };
          return;
        }
      } catch {
        /* Unchecked: play as normal. */
      } finally {
        preflighting = false;
      }
    }
    guarded(chapter, track);
  }
  function guarded(chapter: string, track: string) {
    if (targets.length > 1 || interrupted.length > 0) confirm = { chapter, track };
    else void send(chapter, track);
  }
  function playAnyway() {
    if (!preflight) return;
    const { chapter, track } = preflight;
    preflight = null;
    guarded(chapter, track);
  }
  async function check() {
    if (!single?.can_refresh || locked || externalLocked) return;
    chosen = true;
    busy = true;
    status = "checking";
    const controller = new AbortController();
    request = controller;
    networkDeadline = setTimeout(() => controller.abort(), 6000);
    try {
      await sendPlayerControl(single, "refresh", controller.signal);
      if (status === "checking")
        deadline = setTimeout(() => {
          if (status === "checking") status = "failed";
        }, 5000);
    } catch {
      status = "failed";
    } finally {
      clearTimeout(networkDeadline);
      busy = false;
      request = null;
    }
  }
  $effect(() => {
    // A player can report the target before the HTTP handoff returns.
    const pending = Object.values(waiting);
    if (pending.length === 0) return;
    for (const target of pending) {
      const current = players.find((p) => p.id === target.player);
      if (current && cardPlayObserved(current, target)) settle(target.player, "observed");
      else if (!busy && !current?.can_refresh) settle(target.player, "failed");
    }
    if (Object.keys(waiting).length === 0) finish();
  });
  $effect(() => {
    if (status === "checking" && single?.can_start_card) {
      clearTimeout(deadline);
      status = "";
    }
  });
  onDestroy(() => {
    request?.abort();
    clearTimeout(deadline);
    clearTimeout(networkDeadline);
    onbusy(false);
  });
  let failedPlayers = $derived(players.filter((p) => outcomes[p.id] === "failed"));
  let playingCount = $derived(
    Object.values(outcomes).filter((value) => value === "observed").length,
  );
  let outcomeCount = $derived(Object.keys(outcomes).length);
</script>

<div class="playbar">
  <div class="choose">
    <p class="label">{m.card_player()}</p>
    <PlayerPickGrid
      {players}
      {selected}
      label={m.card_player()}
      disabled={locked || externalLocked}
      ontoggle={toggle}
    />
  </div>
  <ControlButton
    label={targets.length > 1
      ? m.card_play_on_count({ count: String(targets.length) })
      : playLabel || m.card_play()}
    icon="play"
    text={targets.length > 1
      ? m.card_play_on_count({ count: String(targets.length) })
      : playLabel || m.card_play()}
    {disabled}
    primary
    pending={busy && status === "sending"}
    onactivate={() => void play("", "")}
  />
  {#if single?.can_refresh}<ControlButton
      label={m.controls_refresh()}
      disabled={locked || externalLocked}
      onactivate={() => void check()}
    />{/if}
</div>
{#if confirm}
  {@const pendingPlay = confirm}
  <div class="confirm" role="alert">
    <p>
      {m.card_confirm_players({ names: names(targets) })}
      {#if interrupted.length}{m.card_confirm_interrupt({ names: names(interrupted) })}{/if}
    </p>
    <div class="confirm-actions">
      <ControlButton
        label={targets.length > 1
          ? m.card_play_on_count({ count: String(targets.length) })
          : playLabel || m.card_play()}
        text={targets.length > 1
          ? m.card_play_on_count({ count: String(targets.length) })
          : playLabel || m.card_play()}
        icon="play"
        primary
        {disabled}
        onactivate={() => void send(pendingPlay.chapter, pendingPlay.track)}
      />
      <ControlButton
        label={m.routine_cancel()}
        text={m.routine_cancel()}
        onactivate={() => (confirm = null)}
      />
    </div>
  </div>
{/if}
{#if preflighting}<p class="status" role="status">{m.stream_preflight_checking()}</p>{/if}
{#if preflight}<div class="preflight" role="alert">
    <p>{m.stream_preflight_down({ reason: preflight.summary })}</p>
    <ControlButton
      label={m.stream_preflight_play()}
      text={m.stream_preflight_play()}
      icon="play"
      {disabled}
      onactivate={playAnyway}
    />
  </div>{/if}
{#if status}<p class="status" role="status">
    {#if status === "sending"}{m.card_sending()}{:else if status === "waiting"}{m.card_waiting()}{:else if status === "checking"}{m.card_checking()}
    {:else if outcomeCount > 1}{m.card_observed_some({
        done: String(playingCount),
        total: String(outcomeCount),
      })}
      {#if failedPlayers.length}{m.card_failed_on({ names: names(failedPlayers) })}{/if}
    {:else if status === "done"}{m.card_observed()}{:else}{m.card_failed()}{/if}
  </p>{/if}
{#if targets.some((p) => !p.can_start_card) && !locked}<p class="hint">
    {m.card_fresh_hint()}
  </p>{/if}
{#if !players.some((item) => item.connection === "online")}<p class="hint">
    {m.card_no_players()}
  </p>{/if}
{@render children?.((chapter, track) => void play(chapter, track), disabled)}

<style>
  .playbar {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.6rem;
    padding-block: 1rem;
  }
  .choose {
    display: grid;
    gap: 0.4rem;
    flex: 1 1 100%;
    min-width: 0;
  }
  .label {
    font-size: 0.85rem;
    font-weight: 600;
  }
  .playbar > :global(.primary) {
    padding-inline: 1.5rem;
  }
  .preflight,
  .confirm {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
    margin-bottom: 1rem;
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--status-error);
    border-radius: var(--radius-md);
    font-size: 0.85rem;
  }
  .confirm {
    border-color: var(--accent-kit);
  }
  .preflight p,
  .confirm p {
    flex: 1 1 14rem;
  }
  .confirm-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .hint,
  .status {
    font-size: 0.85rem;
    margin-bottom: 1rem;
    color: var(--text-secondary);
  }
</style>
