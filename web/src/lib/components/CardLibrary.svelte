<script lang="ts">
  // The household's own MYO cards, opened from the builder to add chapters ("add") or
  // from Studio to pick a card to edit ("choose"). Cards show their covers and are
  // searched by card, chapter or track title; a card opens to its chapters in card order.
  // Listen plays one track at a time on this device. Shared cards are never listed.
  import { onMount } from "svelte";
  import type {
    BuilderAudio,
    BuilderLibrary,
    BuilderLibraryCard,
    BuilderLibraryTrack,
    BuilderLimits,
  } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { duration } from "../builder";
  import {
    getCardLibrary,
    listenAddress,
    refreshCardLibrary,
    searchCards,
  } from "../builder-library";
  import { orderedCards, revisionCount } from "../card-history";
  import CardHistory from "./CardHistory.svelte";
  import CardLibraryGrid from "./CardLibraryGrid.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";
  import CardLibraryTracks from "./CardLibraryTracks.svelte";

  const POLL = 3000;
  let {
    limits,
    mode,
    onaddtrack,
    onaddcard,
    onaddupload,
    onchoose,
    onclose,
  }: {
    limits: BuilderLimits;
    mode: "add" | "choose";
    onaddtrack?: (card: BuilderLibraryCard, track: BuilderLibraryTrack) => void;
    onaddcard?: (card: BuilderLibraryCard) => void;
    onaddupload?: (audio: BuilderAudio) => void;
    onchoose?: (card: BuilderLibraryCard) => void;
    onclose: () => void;
  } = $props();
  let library = $state<BuilderLibrary | null>(null);
  let failed = $state(false),
    query = $state(""),
    opened = $state(""),
    added = $state("");
  let playing = $state(-1),
    playingTitle = $state(""),
    listenURL = $state(""),
    listenFailed = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined,
    live = true;
  let filter = $state("editable"),
    sort = $state("changed"),
    history = $state(false);
  const shown = $derived(
    library
      ? searchCards(
          mode === "choose"
            ? orderedCards(library.cards, filter, sort)
            : library.cards.filter((c) => !c.archived),
          query,
        )
      : [],
  );
  const card = $derived(library?.cards.find((c) => c.id === opened) ?? null);
  const uploads = $derived(mode === "add" ? (library?.uploads ?? []) : []);

  async function load(keepFailure = false) {
    clearTimeout(timer);
    try {
      library = await getCardLibrary();
      if (!keepFailure) failed = false;
    } catch {
      failed = true;
    }
    if (live && library?.indexing) timer = setTimeout(() => void load(), POLL);
  }

  async function refresh() {
    let refreshFailed = false;
    try {
      await refreshCardLibrary();
    } catch {
      refreshFailed = true;
      failed = true;
    }
    await load(refreshFailed);
  }

  function stop() {
    playing = -1;
    listenURL = "";
    playingTitle = "";
  }

  async function listen(track: BuilderLibraryTrack, index: number) {
    if (playing === index) {
      stop();
      return;
    }
    if (!card) return;
    playing = index;
    listenFailed = false;
    listenURL = "";
    playingTitle = track.title || track.chapter_title;
    try {
      listenURL = await listenAddress(card.id, track);
    } catch {
      listenFailed = true;
      playing = -1;
    }
  }

  function note(title: string) {
    added = m.builder_library_added({ title });
  }

  function open(id: string) {
    stop();
    history = false;
    opened = id;
    added = "";
  }

  onMount(() => {
    void load();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  });
</script>

<Sheet
  title={m.builder_library_title()}
  size="wide"
  {onclose}
  footer={added || listenFailed || listenURL ? status : undefined}
>
  <div class="library">
    {#if opened}
      <Button
        variant="quiet"
        icon="previous"
        label={m.builder_library_back()}
        onclick={() => open("")}
      />
    {:else}
      <input
        class="search"
        type="search"
        bind:value={query}
        placeholder={m.builder_library_search()}
        aria-label={m.builder_library_search()}
        autocomplete="off"
      />
      {#if mode === "choose"}<div class="filters">
          <label>
            {m.card_history_filter()}
            <select bind:value={filter}>
              <option value="editable">{m.card_history_editable()}</option><option
                value="revisions"
              >
                {m.card_history_multiple()}
              </option>
              <option value="external">{m.card_history_external()}</option><option value="draft">
                {m.card_history_drafts()}
              </option>
              <option value="archived">{m.card_history_archived()}</option>
            </select>
          </label>
          <label>
            {m.card_history_sort()}
            <select bind:value={sort}>
              <option value="changed">{m.card_history_recent()}</option><option value="oldest">
                {m.card_history_oldest()}
              </option>
              <option value="title">{m.card_history_alphabetical()}</option><option value="count">
                {m.card_history_most()}
              </option>
            </select>
          </label>
        </div>{/if}
    {/if}
    {#if failed}<Notice tone="error">{m.builder_error_unavailable()}</Notice>{/if}
    {#if library?.indexing}<p class="hint" role="status">{m.builder_reuse_indexing()}</p>{/if}

    {#if card}
      {#if mode === "choose" && card.revision_count > 0}
        <Button
          variant="quiet"
          label={history
            ? m.card_history_close()
            : m.card_history_open({ count: revisionCount(card.revision_count) })}
          onclick={() => {
            stop();
            history = !history;
          }}
        />
      {/if}
      {#if history && library}{#key card.id}<CardHistory
            {card}
            cards={library.cards}
            onchanged={load}
          />{/key}
      {:else}<CardLibraryTracks
          {card}
          {query}
          {limits}
          {mode}
          {playing}
          onlisten={listen}
          onadd={(t) => {
            onaddtrack?.(card, t);
            note(t.title || t.chapter_title);
          }}
          onaddall={() => {
            onaddcard?.(card);
            note(card.title);
          }}
          onchoose={() => onchoose?.(card)}
        />{/if}
    {:else if opened === "uploads"}
      <ul class="uploads">
        {#each uploads as u (u.audio.sha256)}
          <li>
            <span class="title">{u.title}</span><span class="hint">
              {duration(u.audio.duration)}
            </span>
            <Button
              iconOnly
              variant="quiet"
              icon="plus"
              label={m.builder_reuse_add({ title: u.title })}
              onclick={() => {
                onaddupload?.(u);
                note(u.title);
              }}
            />
          </li>
        {/each}
      </ul>
    {:else if library}
      <CardLibraryGrid
        {library}
        {shown}
        {uploads}
        {query}
        {mode}
        onopen={open}
        onrefresh={() => void refresh()}
      />
    {:else if !failed}<p class="hint" role="status">{m.builder_library_loading()}</p>{/if}
  </div>
</Sheet>

<!-- Only a sheet with something to say gets a footer bar. -->
{#snippet status()}
  <div class="footer">
    {#if added}<span class="added" role="status">{added}</span>{/if}
    {#if listenFailed}<span class="error" role="alert">
        {m.builder_library_listen_failed()}
      </span>{/if}
    {#if listenURL}
      <span class="hint">{m.builder_library_playing({ title: playingTitle })}</span>
      <audio
        controls
        autoplay
        src={listenURL}
        onended={stop}
        onerror={() => {
          listenFailed = true;
          stop();
        }}
      ></audio>
    {/if}
  </div>
{/snippet}

<style>
  .filters {
    display: flex;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  select {
    min-height: var(--hit-target);
    color: var(--text-primary);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  .library {
    display: grid;
    gap: 0.75rem;
  }
  .search {
    min-height: var(--hit-target);
    width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.7rem;
    font-size: 1rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .uploads {
    display: grid;
    gap: 0.25rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .uploads li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .footer {
    display: grid;
    gap: 0.35rem;
  }
  .added {
    color: var(--status-ok);
    font-size: 0.85rem;
    font-weight: 600;
  }
  .error {
    color: var(--status-error);
    font-size: 0.85rem;
  }
  audio {
    width: 100%;
  }
</style>
