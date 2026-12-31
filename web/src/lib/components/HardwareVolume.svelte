<script lang="ts">
  import { untrack } from "svelte";
  import { headphoneLimitLabel } from "../headphone-limit";
  import type { HardwareView, HardwareChange } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";

  let {
    view,
    disabled,
    ondraft,
    onsave,
  }: {
    view: HardwareView;
    disabled: boolean;
    ondraft: () => void;
    onsave: (change: HardwareChange) => Promise<boolean>;
  } = $props();
  const initial = untrack(() => view);
  let day = $state(initial.day_max ?? 0),
    night = $state(initial.night_max ?? 0);
  let dayStarts = $state(initial.day_starts ?? ""),
    nightStarts = $state(initial.night_starts ?? "");
  const times = initial.day_starts !== null && initial.night_starts !== null;
  let changed = $state(false);
  function edit() {
    changed = true;
    ondraft();
  }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (disabled || !changed) return;
    const change: HardwareChange = { action: "volume", revision: view.revision };
    if (initial.day_max !== null && day !== initial.day_max) change.day_max = day;
    if (initial.night_max !== null && night !== initial.night_max) change.night_max = night;
    if (times && dayStarts !== initial.day_starts) change.day_starts = dayStarts;
    if (times && nightStarts !== initial.night_starts) change.night_starts = nightStarts;
    await onsave(change);
  }
</script>

<form onsubmit={save} class="grid gap-3">
  <fieldset {disabled} class="grid min-w-0 gap-3 rounded border border-border p-3">
    <legend class="px-1 font-semibold">{m.hw_volume_heading()}</legend>
    <p class="text-sm text-muted">{m.hw_volume_help()}</p>
    <p class="text-sm">{headphoneLimitLabel(view.headphone_volume_limited)}</p>
    {#if initial.day_max !== null}
      <label class="grid gap-1">
        {initial.night_max !== null ? m.hw_day_max() : m.hw_max()}
        <input
          type="number"
          min="0"
          max="16"
          required
          bind:value={day}
          oninput={edit}
          class="min-h-11 w-24 rounded border border-border bg-surface px-3"
        />
      </label>
    {:else}<p class="text-sm">{m.hw_day_unavailable()}</p>{/if}
    {#if initial.night_max !== null}
      <label class="grid gap-1">
        {m.hw_night_max()}
        <input
          type="number"
          min="0"
          max="16"
          required
          bind:value={night}
          oninput={edit}
          class="min-h-11 w-24 rounded border border-border bg-surface px-3"
        />
      </label>
    {:else}<p class="text-sm">{m.hw_night_unavailable()}</p>{/if}
    {#if times}
      <label class="grid gap-1">
        {m.hw_day_starts()}
        <input
          type="time"
          required
          bind:value={dayStarts}
          oninput={edit}
          class="min-h-11 w-40 rounded border border-border bg-surface px-3"
        />
      </label>
      <label class="grid gap-1">
        {m.hw_night_starts()}
        <input
          type="time"
          required
          bind:value={nightStarts}
          oninput={edit}
          class="min-h-11 w-40 rounded border border-border bg-surface px-3"
        />
      </label>
    {:else}<p class="text-sm">{m.hw_times_unavailable()}</p>{/if}
    {#if (initial.day_max !== null && day === 0) || (initial.night_max !== null && night === 0)}<p
        class="text-sm"
      >
        {m.hw_silent()}
      </p>{/if}
    <button
      class="min-h-11 justify-self-start rounded border border-border bg-surface-raised px-3"
      disabled={!changed}
    >
      {m.hw_save_volume()}
    </button>
  </fieldset>
</form>
