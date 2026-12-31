<script lang="ts">
  import { onMount } from "svelte";
  import type { SupportSummary } from "../api/types.gen";
  import { formatSupportSummary, getSupportSummary } from "../support";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let summary = $state<SupportSummary | null>(null);
  let loading = $state(false);
  let failed = $state(false);
  let copied = $state(false);
  let copyFailed = $state(false);

  const formatted = $derived(summary ? formatSupportSummary(summary) : "");

  async function refresh() {
    if (loading) return;
    loading = true;
    failed = false;
    copied = false;
    copyFailed = false;
    try {
      summary = await getSupportSummary();
    } catch {
      summary = null;
      failed = true;
    } finally {
      loading = false;
    }
  }

  async function copySummary() {
    if (!formatted) return;
    copied = false;
    copyFailed = false;
    try {
      await navigator.clipboard.writeText(formatted);
      copied = true;
    } catch {
      copyFailed = true;
    }
  }

  onMount(() => {
    void refresh();
  });
</script>

<section class="support-card" aria-labelledby="support-summary-heading">
  <div class="header">
    <div>
      <h3 id="support-summary-heading">{m.support_summary_heading()}</h3>
      <p class="hint">{m.support_summary_help()}</p>
    </div>
    <div class="actions">
      <Button
        label={copied ? m.support_summary_copied() : m.support_summary_copy()}
        variant="primary"
        disabled={!formatted || loading}
        onclick={() => void copySummary()}
      />
      <Button
        label={loading ? m.status_checking() : m.status_refresh()}
        variant="secondary"
        pending={loading}
        onclick={() => void refresh()}
      />
    </div>
  </div>
  {#if failed}<p role="alert" class="error">{m.support_summary_load_failed()}</p>{/if}
  {#if copied}<p role="status" class="feedback">{m.support_summary_copied_notice()}</p>{/if}
  {#if copyFailed}<p role="alert" class="error">{m.support_summary_copy_failed()}</p>{/if}
  {#if formatted}
    <pre class="summary-text" aria-label={m.support_summary_heading()}>{formatted}</pre>
  {/if}
  <p class="privacy">{m.support_summary_privacy()}</p>
</section>

<style>
  .support-card {
    display: grid;
    gap: 0.75rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  .hint,
  .privacy {
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
  .feedback {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--status-ok);
  }
  .error {
    font-size: 0.875rem;
    color: var(--status-error);
  }
  .summary-text {
    margin: 0;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    font-size: var(--font-size-min);
    line-height: 1.45;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
