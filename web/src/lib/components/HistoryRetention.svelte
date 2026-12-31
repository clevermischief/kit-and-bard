<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { getRetention, saveRetention } from "../history-retention";
  import type { RetentionPolicy } from "../api/types.gen";

  let policy = $state<RetentionPolicy | null>(null);
  let value = $state<number | undefined>(365);
  let fallback = $state(false);
  let confirmed = $state(false);
  let busy = $state(false);
  let failed = $state(false);
  let saved = $state(false);
  const target = $derived(fallback ? policy?.fallback_days : value);
  const shortening = $derived(policy !== null && target !== undefined && target < policy.days);
  const valid = $derived(
    target !== undefined && Number.isInteger(target) && target >= 1 && target <= 3650,
  );
  const changed = $derived(
    policy !== null && (target !== policy.days || fallback !== (policy.source === "fallback")),
  );

  async function load() {
    busy = true;
    failed = false;
    try {
      policy = await getRetention();
      value = policy.days;
      fallback = policy.source === "fallback";
      confirmed = false;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!policy || busy || !valid || !changed || (shortening && !confirmed) || target === undefined)
      return;
    busy = true;
    failed = false;
    saved = false;
    try {
      policy = await saveRetention(policy, fallback ? 0 : target, confirmed);
      confirmed = false;
      saved = true;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    void load();
  });
</script>

<section aria-labelledby="retention-heading" class="grid gap-3">
  <h3 id="retention-heading" class="font-semibold">{m.retention_heading()}</h3>
  {#if policy}
    <p>
      {m.retention_effective({
        days: policy.days,
        source:
          policy.source === "settings"
            ? m.retention_source_settings()
            : m.retention_source_fallback(),
      })}
    </p>
    <p class="text-sm text-muted">{m.retention_help()}</p>
    <form
      onsubmit={save}
      class="grid gap-3"
      oninput={() => {
        confirmed = false;
        saved = false;
      }}
    >
      <label>
        <input type="checkbox" bind:checked={fallback} disabled={busy} />
        {m.retention_use_default({ days: policy.fallback_days })}
      </label>
      <label>
        {m.retention_days()}
        <input
          type="number"
          min="1"
          max="3650"
          step="1"
          required
          bind:value
          disabled={fallback || busy}
        />
      </label>
      {#if shortening}
        <p role="alert">{m.retention_warning({ days: target ?? 0 })}</p>
        <label>
          <input
            type="checkbox"
            bind:checked={confirmed}
            disabled={busy}
            oninput={(event) => event.stopPropagation()}
          />
          {m.retention_confirm()}
        </label>
      {/if}
      <button
        class="rounded border border-border px-3 py-2 justify-self-start"
        disabled={busy || !valid || !changed || (shortening && !confirmed)}
      >
        {m.retention_save()}
      </button>
    </form>
    {#if saved}<p role="status">{m.retention_saved()}</p>{/if}
  {/if}
  {#if failed}<p role="alert">{m.retention_failed()}</p>{/if}
  <button
    class="rounded border border-border px-3 py-2 justify-self-start"
    disabled={busy}
    onclick={load}
  >
    {m.retention_reload()}
  </button>
</section>

<style>
  input[type="number"] {
    width: 6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
</style>
