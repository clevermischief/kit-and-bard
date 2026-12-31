<script lang="ts">
  import { onMount } from "svelte";
  import type {
    RelatedCard,
    RelationshipRequest,
    RelationshipView,
    SeriesSetting,
  } from "../api/types.gen";
  import { relationshipRequest } from "../card-relationships";
  import { m } from "../paraglide/messages.js";
  import RelatedCardList from "./RelatedCardList.svelte";
  import CardSeriesEditor from "./CardSeriesEditor.svelte";
  import CardVersionPicker from "./CardVersionPicker.svelte";
  const {
    cardID,
    locked = false,
    onopen,
    onpending,
  }: {
    cardID: string;
    locked?: boolean;
    onopen: (card: RelatedCard) => void;
    onpending: (pending: boolean) => void;
  } = $props();
  let view = $state<RelationshipView | null>(null),
    busy = $state(false),
    dirty = $state(false),
    error = $state(""),
    saved = $state(false);
  let controller: AbortController | null = null;
  let editorVersion = $state(0);
  let disabled = $derived(locked || busy || dirty || !!error);
  $effect(() => onpending(busy || dirty));
  async function request(change?: RelationshipRequest) {
    controller?.abort();
    const current = new AbortController();
    controller = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    busy = true;
    error = "";
    saved = false;
    try {
      const next = await relationshipRequest(cardID, current.signal, change);
      if (controller === current) {
        view = next;
        dirty = false;
        saved = change !== undefined;
        editorVersion++;
      }
    } catch (cause) {
      if (controller === current)
        error = cause instanceof Error && cause.message === "conflict" ? "conflict" : "failed";
    } finally {
      clearTimeout(timeout);
      if (controller === current) busy = false;
    }
  }
  function change(
    action: string,
    targetID = "",
    setting: SeriesSetting = { mode: "", title: "", position: null },
  ) {
    if (!view || busy || locked || error || (dirty && action !== "series")) return;
    void request({ action, revision: view.revision, target_id: targetID, setting });
  }
  onMount(() => {
    void request();
    return () => {
      controller?.abort();
      controller = null;
    };
  });
</script>

<section class="relationships" aria-labelledby="relationships-title">
  <h3 id="relationships-title">{m.relations_heading()}</h3>
  <p class="help">{m.relations_help()}</p>
  {#if busy}<p role="status">{m.relations_working()}</p>{/if}
  {#if error}<p role="alert">
      {error === "conflict" ? m.relations_conflict() : m.relations_failed()}
    </p>
    <button type="button" disabled={busy || locked} onclick={() => void request()}>
      {view ? m.relations_reload() : m.library_retry()}
    </button>{/if}
  {#if saved}<p role="status">{m.relations_saved()}</p>{/if}
  {#if view}
    <h4>{m.versions_heading()}</h4>
    {#if view.versions.length}<RelatedCardList
        cards={view.versions}
        currentID={cardID}
        {disabled}
        {onopen}
      /><button type="button" {disabled} onclick={() => change("unlink")}>
        {m.versions_unlink()}
      </button>{:else}<p class="help">{m.versions_empty()}</p>{/if}
    {#if view.suggestions.length}
      <details>
        <summary>{m.versions_suggested()}</summary>
        <p class="help">{m.versions_suggestion_help()}</p>
        <ul class="suggestions">
          {#each view.suggestions as card (card.id)}<li>
              <span>
                {card.title} · {card.kind === "myo"
                  ? m.library_myo()
                  : card.kind === "official"
                    ? m.card_yoto()
                    : m.library_other()}
              </span><button type="button" {disabled} onclick={() => change("link", card.id)}>
                {m.versions_link_named({ title: card.title })}
              </button>
            </li>{/each}
        </ul>
      </details>
    {/if}
    {#key editorVersion}<CardVersionPicker
        {cardID}
        excluded={view.versions.map((c) => c.id)}
        {disabled}
        onlink={(id) => change("link", id)}
      />{/key}
    <h4>{m.series_heading()}</h4>
    {#if view.series_title}
      <p>
        <strong>{view.series_title}</strong>{#if view.position !== null}
          · {m.series_position_value({ position: String(view.position) })}{:else}
          · {m.series_order_unknown()}{/if}
      </p>
      <p class="help">{m.series_library_help()}</p>
      {#if view.previous.length}<h5>{m.series_previous()}</h5>
        <RelatedCardList cards={view.previous} currentID={cardID} {disabled} {onopen} />{/if}
      {#if view.next.length}<h5>{m.series_next()}</h5>
        <RelatedCardList cards={view.next} currentID={cardID} {disabled} {onopen} />{/if}
      <details>
        <summary>{m.series_all({ count: String(view.series.length) })}</summary><RelatedCardList
          cards={view.series}
          currentID={cardID}
          {disabled}
          {onopen}
        />
      </details>
    {:else}<p class="help">{m.series_empty()}</p>{/if}
    {#key editorVersion}<CardSeriesEditor
        value={view.setting}
        disabled={locked || busy || !!error}
        onsave={(setting) => change("series", "", setting)}
        ondirty={(value) => (dirty = value)}
      />{/key}
  {/if}
  {#if locked || dirty}<p class="help">{m.relations_navigation_locked()}</p>{/if}
</section>

<style>
  .relationships {
    margin-block: 1.2rem;
    padding: 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  h3 {
    font-size: 1.1rem;
    font-weight: 650;
  }
  h4 {
    font-weight: 650;
    margin-block: 1rem 0.4rem;
  }
  h5 {
    font-weight: 600;
    margin-top: 0.7rem;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-block: 0.5rem;
  }
  details {
    margin-block: 0.7rem;
  }
  summary {
    cursor: pointer;
    min-height: var(--hit-target);
    padding-block: 0.5rem;
  }
  button {
    min-height: var(--hit-target);
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    text-align: start;
    overflow-wrap: anywhere;
  }
  .suggestions {
    padding-inline-start: 1rem;
  }
  .suggestions li {
    margin-block: 0.5rem;
    display: grid;
    gap: 0.4rem;
  }
</style>
