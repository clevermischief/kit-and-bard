<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import type { HistoryRange } from "../history";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  let {
    simple,
    range,
    from = $bindable(),
    to = $bindable(),
    player = $bindable(),
    search = $bindable(),
    filtersOpen = $bindable(),
    playerOptions,
    invalid,
    loading,
    onselectview,
    onchooserange,
    onsubmit,
  }: {
    simple: boolean;
    range: HistoryRange | "custom";
    from: string;
    to: string;
    player: string;
    search: string;
    filtersOpen: boolean;
    playerOptions: readonly (readonly [string, string])[];
    invalid: boolean;
    loading: boolean;
    onselectview: (value: boolean) => void;
    onchooserange: (next: HistoryRange | "custom") => void;
    onsubmit: () => void;
  } = $props();

  const ranges: [HistoryRange | "custom", () => string][] = [
    ["today", m.history_today],
    ["week", m.history_week],
    ["month", m.history_month],
    ["custom", m.history_custom],
  ];
</script>

<div class="ranges" role="radiogroup" aria-label={m.activity_view()}>
  <button
    type="button"
    role="radio"
    aria-checked={simple}
    class:chosen={simple}
    onclick={() => onselectview(true)}
  >
    {m.activity_simple()}
  </button>
  <button
    type="button"
    role="radio"
    aria-checked={!simple}
    class:chosen={!simple}
    onclick={() => onselectview(false)}
  >
    {m.activity_advanced()}
  </button>
</div>
<div class="ranges" role="radiogroup" aria-label={m.history_range()}>
  {#each ranges as [key, label] (key)}
    <button
      type="button"
      role="radio"
      aria-checked={range === key}
      class:chosen={range === key}
      onclick={() => onchooserange(key)}
    >
      {label()}
    </button>
  {/each}
  <button
    type="button"
    class="filter-toggle"
    aria-expanded={filtersOpen}
    aria-controls="history-filters"
    onclick={() => (filtersOpen = !filtersOpen)}
  >
    <Icon name="filter" /><span>{m.library_filters()}</span>
  </button>
</div>
<form
  id="history-filters"
  class:open={filtersOpen}
  onsubmit={(event) => {
    event.preventDefault();
    onsubmit();
  }}
>
  <div class="field">
    <label for="history-search">{m.history_search()}</label><input
      id="history-search"
      type="search"
      bind:value={search}
      maxlength="128"
      placeholder={m.history_search_placeholder()}
    />
  </div>
  <div class="field">
    <label for="history-player">{m.history_player()}</label><select
      id="history-player"
      bind:value={player}
    >
      <option value="">
        {m.history_all_players()}
      </option>{#each playerOptions as [id, name] (id)}<option value={id}>{name}</option>{/each}
    </select>
  </div>
  {#if range === "custom"}
    <div class="field">
      <label for="history-from">{m.history_from()}</label><input
        id="history-from"
        type="date"
        bind:value={from}
        required
      />
    </div>
    <div class="field">
      <label for="history-to">{m.history_to()}</label><input
        id="history-to"
        type="date"
        bind:value={to}
        min={from}
        required
      />
    </div>
  {/if}
  <Button type="submit" variant="primary" label={m.history_apply()} disabled={invalid || loading} />
</form>

<style>
  .ranges {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  .ranges button {
    min-height: var(--hit-target);
    padding: 0.4rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.9rem;
    font-weight: 550;
  }
  .ranges .chosen {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .ranges .filter-toggle {
    display: none;
    align-items: center;
    gap: 0.4rem;
    margin-inline-start: auto;
  }
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.75rem;
    margin-bottom: 1.25rem;
  }
  .field {
    display: grid;
    gap: 0.35rem;
    font-size: 0.85rem;
  }
  input,
  select {
    background: var(--bg-surface);
    color: var(--text-primary);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    padding: 0.55rem 0.7rem;
    min-height: var(--hit-target);
  }
  @media (max-width: 639px) {
    .ranges .filter-toggle {
      display: inline-flex;
    }
    form {
      display: none;
      padding: 0.75rem;
      border: 1px solid var(--border-subtle);
      border-radius: var(--radius-md);
      background: var(--bg-surface);
    }
    form.open {
      display: grid;
      grid-template-columns: 1fr 1fr;
    }
    form.open .field:first-child,
    form.open > :global(.kb-button) {
      grid-column: 1 / -1;
    }
    select,
    input {
      width: 100%;
      min-width: 0;
    }
  }
</style>
