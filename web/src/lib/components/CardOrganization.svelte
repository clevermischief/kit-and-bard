<script lang="ts">
  import { onMount } from "svelte";
  import type { Annotation } from "../api/types.gen";
  import { getAnnotation, saveAnnotation } from "../card-annotations";
  import { m } from "../paraglide/messages.js";
  let {
    cardID,
    onsaved,
    onpending = () => {},
  }: {
    cardID: string;
    onsaved: (value: Annotation) => void;
    onpending?: (pending: boolean) => void;
  } = $props();
  let saved = $state<Annotation | null>(null);
  let pinned = $state(false);
  let visibility = $state("library");
  let notes = $state("");
  let busy = $state(false);
  let error = $state("");
  let confirmed = $state(false);
  let controller: AbortController | null = null;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  let dirty = $derived(
    saved !== null &&
      (visibility !== saved.visibility || pinned !== saved.pinned || notes !== saved.notes),
  );
  $effect(() => onpending(busy || dirty));
  function begin() {
    controller?.abort();
    clearTimeout(deadline);
    const current = new AbortController();
    controller = current;
    deadline = setTimeout(() => current.abort(), 10000);
    busy = true;
    error = "";
    confirmed = false;
    return current;
  }
  async function load() {
    const current = begin();
    try {
      const value = await getAnnotation(cardID, current.signal);
      if (controller !== current) return;
      saved = value;
      visibility = value.visibility;
      pinned = value.pinned;
      notes = value.notes;
      onsaved(value);
    } catch {
      if (controller === current) error = "load";
    } finally {
      if (controller === current) {
        busy = false;
        clearTimeout(deadline);
      }
    }
  }
  async function save() {
    if (!saved || busy || !dirty || error) return;
    const value = { ...saved, pinned, notes, visibility },
      current = begin();
    try {
      const next = await saveAnnotation(value, current.signal);
      if (controller !== current) return;
      saved = next;
      confirmed = true;
      onsaved(next);
    } catch (cause: unknown) {
      if (controller === current)
        error = cause instanceof Error && cause.message === "conflict" ? "conflict" : "save";
    } finally {
      if (controller === current) {
        busy = false;
        clearTimeout(deadline);
      }
    }
  }
  onMount(() => {
    void load();
    return () => {
      controller?.abort();
      controller = null;
      clearTimeout(deadline);
    };
  });
</script>

<section class="organization" aria-labelledby="card-organization-title">
  <h3 id="card-organization-title">{m.card_organization()}</h3>
  <p class="help">{m.card_organization_help()}</p>
  {#if busy}<p role="status">
      {saved ? m.card_organization_saving() : m.card_organization_loading()}
    </p>{/if}
  {#if error}<p role="alert">
      {error === "conflict"
        ? m.card_organization_conflict()
        : error === "load"
          ? m.card_organization_load_failed()
          : m.card_organization_save_failed()}
    </p>
    <button disabled={busy} onclick={() => void load()}>
      {saved ? m.card_organization_reload() : m.library_retry()}
    </button>{/if}
  {#if saved}
    <form
      onsubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <fieldset disabled={busy}>
        <label class="location">
          {m.card_library_location()}<select
            aria-label={m.card_library_location()}
            bind:value={visibility}
          >
            <option value="library">{m.library_active()}</option><option value="archived">
              {m.library_archived()}
            </option>
          </select>
        </label>
        <p class="help">{m.card_library_location_help()} {m.library_archive_notice()}</p>
        <label class="pin">
          <input type="checkbox" bind:checked={pinned} />{m.card_household_favourite()}
        </label>
        <label class="notes">
          {m.card_personal_notes()}<textarea
            bind:value={notes}
            maxlength="4000"
            rows="4"
            aria-describedby="card-notes-help"></textarea>
        </label>
        <p id="card-notes-help" class="help">
          {m.card_notes_limit({ count: String(notes.length) })}
        </p>
        <button type="submit" disabled={!dirty || !!error}>{m.card_organization_save()}</button>
      </fieldset>
    </form>
    {#if dirty}<p class="help" role="status">
        {m.card_organization_unsaved()}
      </p>{:else if confirmed}<p role="status">{m.card_organization_saved()}</p>{/if}
  {/if}
</section>

<style>
  .organization {
    margin-block: 1.2rem;
    padding: 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  h3 {
    font-size: 1.1rem;
    font-weight: 650;
    margin-bottom: 0.4rem;
  }
  .help {
    font-size: 0.8rem;
    color: var(--text-secondary);
    margin-block: 0.4rem;
  }
  fieldset {
    border: 0;
    padding: 0;
    min-width: 0;
  }
  label {
    font-size: 0.9rem;
  }
  .pin {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  .notes,
  .location {
    display: grid;
    gap: 0.4rem;
  }
  select {
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  textarea {
    width: 100%;
    resize: vertical;
    padding: 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font: inherit;
  }
  button {
    min-height: var(--hit-target);
    padding: 0.4rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  button:disabled {
    opacity: 0.55;
  }
</style>
