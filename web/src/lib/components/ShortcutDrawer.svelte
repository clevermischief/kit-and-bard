<script lang="ts">
  import { onMount } from "svelte";
  import type {
    Card as ShortcutCard,
    LibraryCard,
    List as ShortcutList,
    PlayerView,
  } from "../api/types.gen";
  import { activeCards, linkedListeners, loadPickSource, type PickSource } from "../card-picks";
  import {
    getShortcuts,
    launchShortcut,
    shortcutEnabled,
    type ShortcutAttempt,
  } from "../player-shortcuts";
  import { bookmarkObserved } from "../bookmarks";
  import { sendPlayerControl } from "../player-controls";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import Sheet from "./Sheet.svelte";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import CardPicks from "./CardPicks.svelte";
  import ShortcutCardList from "./ShortcutCardList.svelte";

  type Tab = "pinned" | "recent" | "picks";
  const TABS: Tab[] = ["pinned", "recent", "picks"];

  let {
    player,
    onclose,
    visiblePlayers,
  }: { player: PlayerView; onclose: () => void; visiblePlayers: string[] } = $props();
  let report = $state<ShortcutList | null>(null);
  let tab = $state<Tab>("pinned");
  // Picks load the library only when their tab is first opened.
  let picks = $state<PickSource | null>(null);
  let picksState = $state<"" | "loading" | "failed">("");
  let picksController: AbortController | null = null;
  let who = $derived(linkedListeners(picks?.listeners?.listeners ?? [], player.id));
  let loading = $state(true),
    failed = $state(false),
    busy = $state(false);
  let status = $state<"" | "preparing" | "sending" | "waiting" | "observed" | "checking">("");
  let error = $state<"" | "changed" | "unconfirmed">("");
  let pending = $state<ShortcutAttempt | null>(null);
  let lastCard = $state("");
  let listController: AbortController | null = null;
  let commandController: AbortController | null = null;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  const id = $props.id();
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });
  let cards = $derived(tab === "picks" ? [] : (report?.[tab] ?? []));
  let locked = $derived(busy || pending !== null);

  async function load() {
    listController?.abort();
    const current = new AbortController();
    listController = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    loading = true;
    failed = false;
    report = null;
    try {
      const next = await getShortcuts(player.id, current.signal);
      if (listController === current) report = next;
    } catch {
      if (listController === current) failed = true;
    } finally {
      clearTimeout(timeout);
      if (listController === current) loading = false;
    }
  }

  async function play(card: ShortcutCard, mode?: "continue" | "start_over") {
    if (locked || !shortcutEnabled(player)) return;
    busy = true;
    status = "preparing";
    error = "";
    const current = new AbortController();
    commandController = current;
    let timeout = setTimeout(() => current.abort(), 55000);
    try {
      const attempt = await launchShortcut({
        card,
        player,
        ...(mode ? { mode } : {}),
        current: () => player,
        signal: current.signal,
        onsending: () => {
          clearTimeout(timeout);
          timeout = setTimeout(() => current.abort(), 6000);
          status = "sending";
        },
      });
      if (commandController !== current) return;
      pending = attempt;
      status = "waiting";
      deadline = setTimeout(() => {
        pending = null;
        status = "";
        error = "unconfirmed";
      }, 5000);
    } catch (cause: unknown) {
      if (commandController === current) {
        status = "";
        error =
          cause instanceof Error && cause.message === "player_changed" ? "changed" : "unconfirmed";
      }
    } finally {
      clearTimeout(timeout);
      if (commandController === current) {
        busy = false;
        commandController = null;
      }
    }
  }

  async function check() {
    if (locked || !player.can_refresh) return;
    busy = true;
    status = "checking";
    error = "";
    const current = new AbortController();
    commandController = current;
    const timeout = setTimeout(() => current.abort(), 6000);
    try {
      await sendPlayerControl(player, "refresh", current.signal);
      if (commandController === current) status = "";
    } catch {
      if (commandController === current) {
        status = "";
        error = "unconfirmed";
      }
    } finally {
      clearTimeout(timeout);
      if (commandController === current) {
        busy = false;
        commandController = null;
      }
    }
  }

  $effect(() => {
    if (!pending) return;
    if (bookmarkObserved(player, pending)) {
      clearTimeout(deadline);
      pending = null;
      status = "observed";
    } else if (!player.can_refresh) {
      clearTimeout(deadline);
      pending = null;
      status = "";
      error = "changed";
    }
  });

  async function loadPicks() {
    if (picks || picksState === "loading") return;
    const current = new AbortController();
    picksController = current;
    const timeout = setTimeout(() => current.abort(), 15000);
    picksState = "loading";
    try {
      const next = await loadPickSource(current.signal);
      if (picksController === current) {
        picks = next;
        picksState = "";
      }
    } catch {
      if (picksController === current) picksState = "failed";
    } finally {
      clearTimeout(timeout);
    }
  }
  function changeTab(next: Tab) {
    tab = next;
    if (next === "picks") void loadPicks();
  }
  function tabKey(event: KeyboardEvent) {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const at = TABS.indexOf(tab),
      step = event.key === "ArrowLeft" ? -1 : 1;
    changeTab(
      event.key === "Home"
        ? "pinned"
        : event.key === "End"
          ? "picks"
          : (TABS[(at + step + TABS.length) % TABS.length] ?? "pinned"),
    );
    document.getElementById(`${id}-${tab}`)?.focus();
  }
  function playPick(card: LibraryCard) {
    lastCard = card.id;
    void play({ id: card.id, title: card.title, observed_at: 0, cover_url: card.cover_url });
  }
  const tabLabel = (key: Tab) =>
    key === "pinned"
      ? m.shortcut_favourites()
      : key === "recent"
        ? m.shortcut_recent()
        : m.picks_tab();

  onMount(() => {
    void load();
    return () => {
      listController?.abort();
      commandController?.abort();
      picksController?.abort();
      listController = commandController = picksController = null;
      clearTimeout(deadline);
    };
  });
</script>

<!-- Cover art first: parents and children pick a story by its picture. -->
<Sheet title={m.shortcut_title({ name: player.name })} {onclose}>
  <div class="tabs" role="tablist" aria-label={m.shortcut_open()}>
    {#each TABS as key (key)}
      <button
        role="tab"
        id={id + "-" + key}
        aria-selected={tab === key}
        tabindex={tab === key ? 0 : -1}
        aria-controls={id + "-panel"}
        onkeydown={tabKey}
        onclick={() => changeTab(key)}
      >
        {tabLabel(key)}
      </button>
    {/each}
  </div>
  {#if status}<p class="status" role="status">
      {status === "preparing"
        ? m.shortcut_preparing()
        : status === "sending"
          ? m.card_sending()
          : status === "waiting"
            ? m.card_waiting()
            : status === "observed"
              ? m.card_observed()
              : m.card_checking()}
    </p>{/if}
  {#if error}<p class="error" role="alert">
      <Icon name="alert" />{error === "changed" ? m.shortcut_changed() : m.shortcut_unconfirmed()}
    </p>{/if}
  {#if !shortcutEnabled(player)}<p class="hint">{m.card_fresh_hint()}</p>{/if}
  <div
    id={id + "-panel"}
    role="tabpanel"
    aria-labelledby={id + "-" + tab}
    tabindex="0"
    aria-busy={tab === "picks" ? picksState === "loading" : loading}
  >
    {#if tab === "picks"}
      {#if picksState === "loading"}<p role="status" class="hint">{m.picks_loading()}</p>{/if}
      {#if picksState === "failed"}<p role="alert" class="hint">{m.picks_failed()}</p>{/if}
      {#if picks}<CardPicks
          pool={activeCards(picks)}
          favourites={picks}
          {who}
          cover={(card) => card.cover_url}
          label={(card) => m.shortcut_play({ title: card.title })}
          disabled={locked || !shortcutEnabled(player)}
          pending={locked && status !== "checking" ? lastCard : ""}
          onpick={playPick}
        />{/if}
    {:else if loading}<p role="status" class="hint">{m.shortcut_loading()}</p>{/if}
    {#if failed && tab !== "picks"}<p role="alert" class="hint">{m.shortcut_failed()}</p>{/if}
    {#if report && tab !== "picks" && cards.length === 0}<p class="hint">
        {tab === "pinned" ? m.shortcut_empty_pinned() : m.shortcut_empty_recent()}
      </p>{/if}
    <ShortcutCardList
      {cards}
      showSeen={tab === "recent"}
      {visiblePlayers}
      disabled={locked || !shortcutEnabled(player)}
      pendingCard={locked && status !== "checking" ? lastCard : ""}
      {dates}
      onplay={(card, mode) => {
        lastCard = card.id;
        void play(card, mode);
      }}
    />
  </div>
  {#snippet footer()}
    <Button
      icon="refresh"
      label={m.history_refresh()}
      disabled={locked || loading}
      onclick={() => void load()}
    />
    {#if player.can_refresh}<Button
        label={m.controls_refresh()}
        pending={status === "checking"}
        disabled={locked}
        onclick={() => void check()}
      />{/if}
  {/snippet}
</Sheet>

<style>
  .tabs {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 0.25rem;
    padding: 0.25rem;
    margin-bottom: 1rem;
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  .tabs button {
    min-height: var(--hit-target);
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    font-weight: 550;
  }
  [aria-selected="true"] {
    background: var(--bg-surface);
    color: var(--text-primary);
    font-weight: 650;
    box-shadow: var(--shadow-raised);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-bottom: 0.75rem;
  }
  .status {
    margin-bottom: 0.75rem;
    font-size: 0.9rem;
    color: var(--accent-kit);
    font-weight: 600;
  }
  .error {
    display: flex;
    gap: 0.5rem;
    align-items: flex-start;
    margin-bottom: 0.75rem;
    font-size: 0.9rem;
    color: var(--status-warn);
  }
</style>
