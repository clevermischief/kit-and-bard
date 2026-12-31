<script lang="ts">
  import { onMount } from "svelte";
  import type { BuilderLibraryCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { BuilderError } from "../builder";
  import { errorLabel } from "../builder-labels";
  import {
    categoryName,
    compare,
    editionName,
    restore,
    rowGroups,
    timeline,
  } from "../card-history";
  import type { Comparison, Edition, Selection } from "../card-history";
  import { recordingBoundaries } from "../recording-layout";
  import { duration } from "../builder";
  import RevisionChanges from "./RevisionChanges.svelte";
  import RevisionValue from "./RevisionValue.svelte";
  let {
    card,
    cards,
    onchanged,
  }: { card: BuilderLibraryCard; cards: BuilderLibraryCard[]; onchanged: () => Promise<void> } =
    $props();
  let left = $state<Edition[]>([]),
    right = $state<Edition[]>([]);
  let before = $state(0),
    after = $state(0),
    other = $state(""),
    bytes = $state(0);
  let result = $state<Comparison | null>(null),
    selected = $state<number[]>([]),
    group = $state("");
  let preview = $state<Awaited<ReturnType<typeof restore>> | null>(null),
    selection = $state<Selection | null>(null);
  let accept = $state(false),
    busy = $state(false),
    error = $state(""),
    saved = $state("");
  const editable = $derived(card.editable && !card.archived && !other);
  const groups = $derived(rowGroups(result?.changes ?? []));
  const categories = $derived([...new Set(result?.changes.map((c) => c.category))]);
  const boundaries = $derived(result ? recordingBoundaries(result.before, result.after) : []);
  const conflicts = $derived(preview?.changes.some((ch) => ch.conflict) ?? false);
  function reset() {
    preview = null;
    selection = null;
    accept = false;
    error = "";
  }
  function explain(e: unknown) {
    error = errorLabel(e instanceof BuilderError ? e.code : "request_failed");
  }
  async function loadDiff() {
    reset();
    selected = [];
    group = "";
    result = null;
    if (before && after) result = await compare(card.id, before, after, other);
  }
  async function load() {
    const data = await timeline(card.id);
    left = data.editions;
    right = left;
    bytes = data.bytes;
    other = "";
    before = left[0]?.number ?? 0;
    after = left[1]?.number ?? before;
    await loadDiff();
  }
  async function run(work: () => Promise<void>) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await work();
    } catch (e) {
      explain(e);
    } finally {
      busy = false;
    }
  }
  async function switchOther(id: string) {
    reset();
    result = null;
    right = [];
    other = id;
    right = other ? (await timeline(other)).editions : left;
    after = (other ? right[0] : (right[1] ?? right[0]))?.number ?? 0;
    await loadDiff();
  }
  function toggle(ids: number[]) {
    reset();
    const remove = ids.every((id) => selected.includes(id));
    selected = remove
      ? selected.filter((id) => !ids.includes(id))
      : [...new Set([...selected, ...ids])];
  }
  async function inspect(whole: boolean) {
    reset();
    saved = "";
    selection = { against: before, from: after, changes: [...selected], whole };
    preview = await restore(card.id, selection);
  }
  async function apply() {
    if (!preview || !selection) return;
    const token = preview.expected,
      action = selection,
      allowConflicts = accept;
    reset();
    await restore(card.id, action, token, allowConflicts);
    saved = m.card_history_done();
    await onchanged();
    await load();
  }
  onMount(() => {
    void run(load);
  });
</script>

<section aria-label={m.card_history_heading()}>
  <h4>{m.card_history_heading()}</h4>
  {#if error}<p role="alert">{error}</p>
    <button disabled={busy} onclick={() => void run(load)}>{m.card_history_reload()}</button>{/if}
  {#if saved}<p role="status">{saved}</p>{/if}
  {#if busy}<p role="status">{m.card_history_loading()}</p>{/if}
  {#if left.length}
    <fieldset disabled={busy}>
      <div class="controls">
        <label>
          {m.card_history_left()}<select
            value={before}
            onchange={(e) => {
              before = Number(e.currentTarget.value);
              void run(loadDiff);
            }}
          >
            {#each left as rev (rev.number)}<option value={rev.number}>
                {editionName(rev)}
              </option>{/each}
          </select>
        </label>
        <label>
          {m.card_history_comparison_card()}<select
            value={other}
            onchange={(e) =>
              void run(() =>
                switchOther(e.target instanceof HTMLSelectElement ? e.target.value : ""),
              )}
          >
            <option value="">
              {card.title || card.id}
            </option>{#each cards.filter((c) => c.id !== card.id && c.revision_count > 0) as c (c.id)}<option
                value={c.id}
              >
                {c.title || c.id}
              </option>{/each}
          </select>
        </label>
        <label>
          {m.card_history_right()}<select
            value={after}
            onchange={(e) => {
              after = Number(e.currentTarget.value);
              void run(loadDiff);
            }}
          >
            {#each right as rev (rev.number)}<option value={rev.number}>
                {editionName(rev)}
              </option>{/each}
          </select>
        </label>
      </div>
      {#if result}
        <details>
          <summary>{m.card_history_full()}</summary>
          <div class="documents">
            <article>
              <h5>{m.card_history_left()}</h5>
              <RevisionValue value={result.before} images={result.images} />
            </article>
            <article>
              <h5>{m.card_history_right()}</h5>
              <RevisionValue value={result.after} images={result.images} />
            </article>
          </div>
        </details>
        {#if boundaries.length}<details>
            <summary>{m.card_history_boundaries()}</summary>
            <p>{m.card_history_timing_hint()}</p>
            {#each boundaries as span (span.start)}<p>
                <b>{duration(span.start)}–{duration(span.end)}</b> · {span.left.join(" + ")} → {span.right.join(
                  " + ",
                )}
              </p>{/each}
          </details>{/if}
        {#if preview}
          <h5>{m.card_history_preview_heading({ n: after })}</h5>
          <RevisionChanges
            changes={preview.changes}
            images={{ ...result.images, ...preview.images }}
            preview
          />
          {#if preview.result}<details>
              <summary>{m.card_history_result()}</summary><RevisionValue
                value={preview.result}
                images={{ ...result.images, ...preview.images }}
              />
            </details>{/if}
          {#if conflicts}<label>
              <input type="checkbox" bind:checked={accept} />
              {m.card_history_accept()}
            </label>{/if}
          <div class="actions">
            <button onclick={reset}>{m.card_history_back()}</button>
            <button
              disabled={!preview.changes.length ||
                preview.changes.some((ch) => ch.blocked) ||
                (conflicts && !accept)}
              onclick={() => void run(apply)}
            >
              {m.card_history_confirm()}
            </button>
          </div>
        {:else}
          <h5>{m.card_history_differences({ count: result.changes.length })}</h5>
          {#if editable && result.changes.length}
            <div class="actions">
              {#each categories as cat (cat)}
                <label>
                  <input
                    type="checkbox"
                    checked={result.changes
                      .filter((c) => c.category === cat)
                      .every((c) => selected.includes(c.id))}
                    onchange={() =>
                      toggle(
                        result?.changes.filter((c) => c.category === cat).map((c) => c.id) ?? [],
                      )}
                  />
                  {categoryName(cat)}
                </label>
              {/each}
            </div>
            {#if groups.size}<label>
                {m.card_history_row()}
                <select bind:value={group}>
                  <option value="">{m.card_history_choose_row()}</option>
                  {#each Array.from(groups.keys()) as key (key)}<option value={key}>
                      {key}
                    </option>{/each}
                </select>
              </label>
              <button disabled={!group} onclick={() => toggle(groups.get(group) ?? [])}>
                {m.card_history_toggle_row()}
              </button>{/if}
          {/if}
          <RevisionChanges
            changes={result.changes}
            images={result.images}
            {selected}
            ontoggle={editable ? (id) => toggle([id]) : undefined}
          />
          {#if editable}
            <div class="actions">
              <button disabled={!selected.length} onclick={() => void run(() => inspect(false))}>
                {m.card_history_preview_selected({ count: selected.length })}
              </button>
              <button onclick={() => void run(() => inspect(true))}>
                {m.card_history_preview_whole({ n: after })}
              </button>
            </div>
          {/if}
        {/if}
      {/if}
    </fieldset>
    <small>{m.card_history_storage({ bytes: bytes.toLocaleString() })}</small>
  {:else if !busy && !error}<p>{m.card_history_no_editions()}</p>{/if}
</section>

<style>
  section,
  fieldset {
    display: grid;
    gap: 0.75rem;
    min-width: 0;
  }
  fieldset {
    border: 0;
    padding: 0;
    margin: 0;
  }
  .controls,
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.5rem;
  }
  .controls label {
    display: grid;
    flex: 1 1 12rem;
    min-width: 0;
    gap: 0.2rem;
  }
  button,
  select {
    color: var(--text-primary);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    padding: 0.35rem;
    min-height: var(--hit-target);
    max-width: 100%;
    border-radius: var(--radius-sm);
  }
  button:enabled,
  summary {
    cursor: pointer;
  }
  .documents {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.75rem;
    overflow-wrap: anywhere;
  }
  small {
    color: var(--text-secondary);
  }
  @media (max-width: 480px) {
    .documents {
      grid-template-columns: 1fr;
    }
  }
</style>
