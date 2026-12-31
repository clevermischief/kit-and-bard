<script lang="ts">
  import { onMount } from "svelte";
  import type { CheckinStatus } from "../api/types.gen";
  import { formatCheckinTime, getCheckinStatus, saveCheckinEnabled } from "../checkin";
  import { m } from "../paraglide/messages.js";

  let { compact = false }: { compact?: boolean } = $props();

  let status = $state<CheckinStatus | null>(null);
  let busy = $state(false);
  let failed = $state(false);
  let saved = $state(false);

  const lastSentFormatted = $derived(status ? formatCheckinTime(status.last_sent_at) : "");

  async function load(signal?: AbortSignal) {
    busy = true;
    failed = false;
    try {
      status = await getCheckinStatus(signal);
    } catch {
      if (!signal?.aborted) failed = true;
    } finally {
      busy = false;
    }
  }

  async function toggle(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    if (!status || busy) return;
    const next = input.checked;
    busy = true;
    failed = false;
    saved = false;
    try {
      status = await saveCheckinEnabled(next);
      saved = true;
    } catch {
      failed = true;
      input.checked = status.enabled;
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  });
</script>

<section class="checkin-card" class:compact aria-labelledby="checkin-heading">
  <div class="header">
    <h3 id="checkin-heading">{m.checkin_title()}</h3>
    <p class="hint">{m.checkin_help()}</p>
  </div>

  {#if status}
    {#if !status.endpoint_configured}
      <p class="hint" role="status">{m.checkin_disabled_by_server()}</p>
    {:else}
      <label class="toggle">
        <input
          type="checkbox"
          checked={status.enabled}
          disabled={busy}
          onchange={(event) => void toggle(event)}
        />
        <span>{m.checkin_toggle_label()}</span>
      </label>
      {#if saved}
        <p class="status-note" role="status">
          {status.enabled
            ? m.checkin_saved_on()
            : status.last_status === "delete_unconfirmed"
              ? m.checkin_unconfirmed()
              : m.checkin_saved_off()}
        </p>
      {/if}
    {/if}

    <div class="payload-block">
      <p class="label">
        {status.enabled ? m.checkin_preview_heading_on() : m.checkin_preview_heading_off()}
      </p>
      <pre class="code"><code>{status.preview_json}</code></pre>
    </div>

    {#if !compact && status.enabled}
      <div class="last-sent">
        {#if status.last_sent_at > 0 && status.last_payload_json !== ""}
          <p class="label">
            {m.checkin_last_sent_heading({ time: lastSentFormatted })}
          </p>
          <pre class="code"><code>{status.last_payload_json}</code></pre>
        {:else if status.last_status === "error"}
          <p class="hint" role="status">{m.checkin_last_error()}</p>
        {:else}
          <p class="hint">{m.checkin_not_sent_yet()}</p>
        {/if}
      </div>
    {/if}

    <p class="hint">{m.checkin_retention()}</p>

    {#if status.worker_url}
      <p class="link-row">
        <a href={status.worker_url} target="_blank" rel="noopener noreferrer">
          {m.checkin_inspect_code()}
        </a>
      </p>
    {/if}
  {:else if failed}
    <p role="alert" class="error">{m.checkin_failed()}</p>
  {:else}
    <p role="status" class="hint">{m.checkin_loading()}</p>
  {/if}
</section>

<style>
  .checkin-card {
    display: grid;
    gap: 0.85rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .checkin-card.compact {
    padding: 0;
    border: 0;
    background: transparent;
  }
  .header {
    display: grid;
    gap: 0.35rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
    line-height: 1.5;
  }
  .toggle {
    display: flex;
    align-items: flex-start;
    gap: 0.65rem;
    min-height: 2.75rem;
    padding: 0.65rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    font-weight: 600;
    cursor: pointer;
  }
  .toggle input {
    margin-top: 0.2rem;
    width: 1.1rem;
    height: 1.1rem;
    accent-color: var(--accent-kit);
  }
  .payload-block,
  .last-sent {
    display: grid;
    gap: 0.35rem;
  }
  .label {
    font-size: 0.85rem;
    font-weight: 650;
    color: var(--text-primary);
  }
  .code {
    margin: 0;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-canvas);
    color: var(--text-primary);
    font-family: var(--font-mono);
    font-size: 0.8125rem;
    line-height: 1.45;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .status-note {
    color: var(--accent-kit);
    font-size: 0.875rem;
    font-weight: 600;
  }
  .error {
    color: var(--status-error);
    font-size: 0.875rem;
  }
  .link-row {
    font-size: 0.875rem;
  }
  .link-row a {
    color: var(--accent-kit);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
</style>
