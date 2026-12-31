<script lang="ts">
  import { untrack } from "svelte";
  import type { SeriesSetting } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  const {
    value,
    disabled,
    onsave,
    ondirty,
  }: {
    value: SeriesSetting;
    disabled: boolean;
    onsave: (value: SeriesSetting) => void;
    ondirty: (dirty: boolean) => void;
  } = $props();
  let mode = $state(untrack(() => value.mode)),
    title = $state(untrack(() => value.title)),
    position = $state<number | undefined>(untrack(() => value.position ?? undefined));
  let dirty = $derived(
    mode !== value.mode ||
      (mode === "local" && (title !== value.title || (position ?? null) !== value.position)),
  );
  let invalid = $derived(
    mode === "local" &&
      (!title.trim() ||
        (position !== undefined &&
          (!Number.isInteger(position) || position < 1 || position > 10000))),
  );
  $effect(() => ondirty(dirty));
</script>

<details>
  <summary>{m.series_edit()}</summary>
  <p>{m.series_edit_help()}</p>
  <form
    onsubmit={(event) => {
      event.preventDefault();
      if (!disabled && dirty && !invalid)
        onsave({
          mode,
          title: mode === "local" ? title : "",
          position: mode === "local" ? (position ?? null) : null,
        });
    }}
  >
    <fieldset {disabled}>
      <label>
        {m.series_source()}<select aria-label={m.series_source()} bind:value={mode}>
          <option value="provider">{m.series_provider()}</option><option value="local">
            {m.series_local()}
          </option><option value="none">{m.series_none()}</option>
        </select>
      </label>
      {#if mode === "local"}
        <label>{m.series_name()}<input bind:value={title} maxlength="128" required /></label>
        <label>
          {m.series_position()}<input
            type="number"
            bind:value={position}
            min="1"
            max="10000"
            step="1"
          />
        </label>
        <p>{m.series_position_help()}</p>
      {/if}
      <button type="submit" disabled={!dirty || invalid}>{m.series_save()}</button>
    </fieldset>
  </form>
  {#if dirty}<p role="status">{m.relations_unsaved()}</p>{/if}
</details>

<style>
  details {
    margin-block: 0.8rem;
  }
  summary {
    cursor: pointer;
    min-height: var(--hit-target);
    padding-block: 0.5rem;
  }
  p {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-block: 0.5rem;
  }
  fieldset {
    display: grid;
    gap: 0.7rem;
    border: 0;
    padding: 0;
    min-width: 0;
  }
  label {
    display: grid;
    gap: 0.3rem;
  }
  input,
  select,
  button {
    min-height: var(--hit-target);
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    min-width: 0;
    width: 100%;
  }
  button {
    width: auto;
    justify-self: start;
  }
</style>
