<script lang="ts">
  import { onMount } from "svelte";
  import type { CardDetail, PlayerView, View } from "../api/types.gen";
  import {
    getBookmark,
    setBookmark,
    bookmarkSuggested,
    bookmarkLabel,
    bookmarkCanStart,
    bookmarkSelection,
    launchBookmark,
    bookmarkObserved,
    type BookmarkAttempt,
  } from "../bookmarks";
  import { defaultCardPlayer } from "../card-detail";
  import { getLocale } from "../paraglide/runtime.js";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";

  let {
    detail,
    players,
    disabled = false,
    preferredPlayer = "",
    onbusy = () => {},
    ondirty = () => {},
  }: {
    detail: CardDetail;
    players: PlayerView[];
    disabled?: boolean;
    preferredPlayer?: string;
    onbusy?: (value: boolean) => void;
    ondirty?: (value: boolean) => void;
  } = $props();
  let view = $state<View | null>(null),
    enabled = $state(false),
    busy = $state(true),
    failed = $state(false),
    saved = $state(false);
  let selected = $state(""),
    chosen = false,
    pointID = $state("");
  let status = $state<"" | "preparing" | "sending" | "waiting" | "observed" | "failed">("");
  let pending = $state<BookmarkAttempt | null>(null);
  let controller: AbortController | null = null;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  const id = $props.id();
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });
  let player = $derived(players.find((p) => p.id === selected));
  let visiblePoints = $derived(
    view?.points.filter((p) => players.some((player) => player.id === p.player_id)) ?? [],
  );
  let point = $derived(visiblePoints.find((p) => p.id === pointID) ?? null);
  let locked = $derived(busy || pending !== null);
  let canPlay = $derived(
    !locked && !disabled && !failed && player !== undefined && bookmarkCanStart(player),
  );
  $effect(() => {
    if (!chosen && !locked) selected = defaultCardPlayer(players, preferredPlayer);
  });
  $effect(() => onbusy(locked));
  $effect(() => ondirty(view !== null && enabled !== view.enabled));

  async function load(save = false) {
    if ((save && disabled) || pending) return;
    controller?.abort();
    const current = new AbortController();
    controller = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    busy = true;
    failed = false;
    saved = false;
    try {
      const result =
        save && view
          ? await setBookmark(view, enabled, current.signal)
          : await getBookmark(detail.card.id, current.signal);
      if (controller !== current) return;
      view = result;
      enabled = result.enabled;
      pointID = result.points[0]?.id ?? "";
      saved = save;
    } catch {
      if (controller === current) failed = true;
    } finally {
      clearTimeout(timeout);
      if (controller === current) busy = false;
    }
  }

  async function play(startOver: boolean) {
    if (!canPlay || !player || !view?.enabled) return;
    chosen = true;
    busy = true;
    status = "preparing";
    const current = new AbortController();
    controller = current;
    let timeout = setTimeout(() => current.abort(), 55000);
    try {
      const result = await launchBookmark({
        cardID: detail.card.id,
        point,
        startOver,
        shortcut: false,
        player,
        current: () => players.find((p) => p.id === selected),
        signal: current.signal,
        onsending: () => {
          clearTimeout(timeout);
          timeout = setTimeout(() => current.abort(), 6000);
          status = "sending";
        },
      });
      if (controller !== current) return;
      pending = result;
      status = "waiting";
      deadline = setTimeout(() => {
        pending = null;
        status = "failed";
      }, 5000);
    } catch {
      if (controller === current) status = "failed";
    } finally {
      clearTimeout(timeout);
      if (controller === current) busy = false;
    }
  }

  $effect(() => {
    if (pending && player && bookmarkObserved(player, pending)) {
      clearTimeout(deadline);
      pending = null;
      status = "observed";
    }
  });
  onMount(() => {
    void load();
    return () => {
      controller?.abort();
      controller = null;
      clearTimeout(deadline);
      onbusy(false);
      ondirty(false);
    };
  });
</script>

<section class="bookmarks" aria-labelledby={id + "-heading"}>
  <h3 id={id + "-heading"}>{m.bookmark_heading()}</h3>
  <p class="help">{m.bookmark_help()}</p>
  {#if bookmarkSuggested(detail)}<p class="help">{m.bookmark_suggested()}</p>{/if}
  {#if busy && !status}<p role="status">{m.bookmark_loading()}</p>{/if}
  {#if failed}<p role="alert">{m.bookmark_failed()}</p>{/if}
  {#if view}
    <form
      onsubmit={(event) => {
        event.preventDefault();
        void load(true);
      }}
    >
      <label class="check">
        <input
          type="checkbox"
          bind:checked={enabled}
          disabled={disabled || locked}
          onchange={() => (saved = false)}
        />{m.bookmark_remember()}
      </label>
      <button disabled={disabled || locked || failed || enabled === view.enabled}>
        {m.bookmark_save()}
      </button>
      {#if enabled !== view.enabled}<p class="help">{m.bookmark_unsaved()}</p>{/if}
    </form>
    {#if saved}<p role="status">{m.bookmark_saved()}</p>{/if}
    {#if visiblePoints.length > 0}
      <label for={id + "-point"}>{m.bookmark_saved_position()}</label>
      <select id={id + "-point"} bind:value={pointID} disabled={locked || disabled}>
        {#each visiblePoints as p (p.id)}<option value={p.id}>
            {bookmarkLabel(p)} · {p.player_name} · {dates.format(p.observed_at)}
          </option>{/each}
      </select>
      {#if point}<p class="help">
          {m.bookmark_source({ name: point.player_name, date: dates.format(point.observed_at) })}
        </p>{/if}
    {:else}<p class="help">{m.bookmark_empty()}</p>{/if}
    {#if view.enabled}
      <label for={id + "-player"}>{m.bookmark_player()}</label>
      <select
        id={id + "-player"}
        bind:value={selected}
        disabled={locked || disabled}
        onchange={() => (chosen = true)}
      >
        <option value="">{m.card_choose_player()}</option>{#each players as p (p.id)}<option
            value={p.id}
            disabled={p.connection !== "online"}
          >
            {p.name}
          </option>{/each}
      </select>
      <div class="actions">
        <ControlButton
          label={m.bookmark_continue()}
          disabled={!canPlay || !point || bookmarkSelection(detail, point) === null}
          onactivate={() => void play(false)}
        /><ControlButton
          label={m.bookmark_start_over()}
          disabled={!canPlay || bookmarkSelection(detail, null) === null}
          onactivate={() => void play(true)}
        />
      </div>
      <p class="help">{m.bookmark_start_hint()}</p>
      {#if bookmarkSelection(detail, point) === null}<p class="help">
          {m.bookmark_unseekable()}
        </p>{/if}
    {/if}
  {/if}
  {#if status === "failed"}<p role="alert">{m.bookmark_play_failed()}</p>{:else if status}<p
      role="status"
    >
      {status === "preparing"
        ? m.shortcut_preparing()
        : status === "sending"
          ? m.card_sending()
          : status === "waiting"
            ? m.bookmark_waiting()
            : m.bookmark_observed()}
    </p>{/if}
  <button disabled={locked || disabled} onclick={() => void load()}>{m.bookmark_reload()}</button>
</section>

<style>
  .bookmarks {
    margin-block: 1rem;
    padding: 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    display: grid;
    gap: 0.6rem;
  }
  h3 {
    font-size: 1.1rem;
    font-weight: 650;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .check,
  .actions {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .check {
    min-height: var(--hit-target);
  }
  button,
  select {
    min-height: var(--hit-target);
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
  }
  select {
    width: 100%;
    min-width: 0;
  }
</style>
