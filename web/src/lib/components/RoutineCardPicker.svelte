<script lang="ts">
  // Picks the card of a play or next-chapter step. A play step may also start at a chapter
  // (wait for that chapter) or one track (wait for that track); keys come from the card's
  // details, so the player gets a chapter and track key together.
  import type { CardChapter, LibraryCard, Step } from "../api/types.gen";
  import { getCardDetail } from "../card-detail";
  import { pickerCards } from "../library";
  import { m } from "../paraglide/messages.js";

  let {
    step = $bindable(),
    cards,
    favourites,
    chapters: allowChapters,
  }: {
    step: Step;
    cards: LibraryCard[];
    favourites: ReadonlySet<string>;
    chapters: boolean;
  } = $props();
  const id = $props.id();
  let filter = $state("");
  let chapters = $state<CardChapter[]>([]);
  let loading = $state(false),
    failed = $state(false);
  const shown = $derived(pickerCards(cards, filter, step.card_id));
  const liked = $derived(shown.filter((card) => favourites.has(card.id)));
  const others = $derived(shown.filter((card) => !favourites.has(card.id)));
  const chapter = $derived(chapters.find((c) => c.key === step.chapter_key));

  $effect(() => {
    const card = step.card_id;
    chapters = [];
    failed = false;
    if (!allowChapters || !card) return;
    const abort = new AbortController();
    loading = true;
    getCardDetail(card, abort.signal)
      .then((detail) => {
        chapters = detail.chapters.filter((c) => c.key && c.tracks[0]?.key);
      })
      .catch(() => {
        if (!abort.signal.aborted) failed = true;
      })
      .finally(() => {
        if (!abort.signal.aborted) loading = false;
      });
    return () => abort.abort();
  });

  function pickCard(value: string) {
    step.card_id = value;
    delete step.chapter_key;
    delete step.track_key;
    delete step.scope;
  }

  function pickChapter(key: string) {
    const found = chapters.find((c) => c.key === key);
    const first = found?.tracks[0];
    if (!found || !first) {
      delete step.chapter_key;
      delete step.track_key;
      delete step.scope;
      return;
    }
    step.chapter_key = found.key;
    step.track_key = first.key;
    step.scope = "chapter";
  }

  function pickTrack(key: string) {
    const first = chapter?.tracks[0];
    if (!first) return;
    step.track_key = key || first.key;
    step.scope = key ? "track" : "chapter";
  }
</script>

<div class="card-picker">
  <label for={id + "-filter"}>{m.routine_card()}</label>
  <input
    id={id + "-filter"}
    type="search"
    placeholder={m.routine_card_filter()}
    bind:value={filter}
  />
  <select
    aria-label={m.routine_card()}
    value={step.card_id ?? ""}
    onchange={(event) => pickCard(event.currentTarget.value)}
  >
    <option value="" disabled>{m.routine_card_choose()}</option>
    {#if liked.length > 0}
      <optgroup label={m.routine_card_favourites()}>
        {#each liked as card (card.id)}<option value={card.id}>{card.title}</option>{/each}
      </optgroup>
      <optgroup label={m.routine_card_others()}>
        {#each others as card (card.id)}<option value={card.id}>{card.title}</option>{/each}
      </optgroup>
    {:else}
      {#each others as card (card.id)}<option value={card.id}>{card.title}</option>{/each}
    {/if}
  </select>
  {#if allowChapters && step.card_id}
    {#if loading}<p class="hint" role="status">{m.routine_chapters_loading()}</p>
    {:else if failed}<p class="hint">{m.routine_chapters_failed()}</p>
    {:else if chapters.length > 0}
      <label for={id + "-chapter"}>{m.routine_start_at()}</label>
      <select
        id={id + "-chapter"}
        value={step.chapter_key ?? ""}
        onchange={(event) => pickChapter(event.currentTarget.value)}
      >
        <option value="">{m.routine_whole_card()}</option>
        {#each chapters as c, i (c.key)}<option value={c.key}>
            {c.title || m.player_chapter({ number: i + 1 })}
          </option>{/each}
      </select>
      {#if chapter && chapter.tracks.length > 1}
        <label for={id + "-track"}>{m.routine_track()}</label>
        <select
          id={id + "-track"}
          value={step.scope === "track" ? step.track_key : ""}
          onchange={(event) => pickTrack(event.currentTarget.value)}
        >
          <option value="">{m.routine_whole_chapter()}</option>
          {#each chapter.tracks as t, i (t.key)}<option value={t.key}>
              {t.title || m.routine_track_number({ number: i + 1 })}
            </option>{/each}
        </select>
      {/if}
    {/if}
  {/if}
</div>

<style>
  .card-picker {
    display: grid;
    gap: 0.35rem;
    max-width: 36rem;
  }
  label {
    font-size: 0.85rem;
    font-weight: 600;
  }
  input,
  select {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    width: 100%;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
