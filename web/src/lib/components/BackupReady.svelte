<script lang="ts">
  // A built backup: its name, size and SHA-256, the one-time download and how to check it.
  import type { Ready } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { ready, href, size }: { ready: Ready; href: string; size: string } = $props();
  let copied = $state(false),
    taken = $state(false);
  let expires = $derived(
    new Date(ready.expires_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
  );

  async function copy() {
    try {
      await navigator.clipboard.writeText(ready.sha256);
      copied = true;
    } catch {
      copied = false;
    }
  }
</script>

<section class="ready" aria-labelledby="backup-ready-heading">
  <h4 id="backup-ready-heading">{m.backup_ready()}</h4>
  <dl>
    <div>
      <dt>{m.backup_ready_name()}</dt>
      <dd>{ready.file_name}</dd>
    </div>
    <div>
      <dt>{m.backup_ready_size()}</dt>
      <dd>{size}</dd>
    </div>
    <div>
      <dt>{m.backup_ready_hash()}</dt>
      <dd><code>{ready.sha256}</code></dd>
    </div>
  </dl>
  <div class="actions">
    {#if taken}<span role="status">{m.backup_downloaded()}</span>
    {:else}<a
        class="download"
        {href}
        download={ready.file_name}
        onclick={() => {
          taken = true;
        }}
      >
        {m.backup_download()}
      </a>{/if}
    <Button
      variant="quiet"
      label={copied ? m.backup_hash_copied() : m.backup_hash_copy()}
      onclick={() => void copy()}
    />
  </div>
  <p class="hint">{m.backup_once({ time: expires })}</p>
  <p class="hint">{m.backup_compare()}</p>
  <ul class="hint commands">
    <li>
      {m.backup_compare_windows()} <code>Get-FileHash -Algorithm SHA256 "{ready.file_name}"</code>
    </li>
    <li>{m.backup_compare_unix()} <code>shasum -a 256 "{ready.file_name}"</code></li>
  </ul>
  <p class="check">{ready.encrypted ? m.backup_test_encrypted() : m.backup_test_plain()}</p>
</section>

<style>
  .ready {
    display: grid;
    gap: 0.6rem;
    padding: 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    min-width: 0;
  }
  h4 {
    font-weight: 650;
  }
  dl > div {
    display: grid;
    grid-template-columns: minmax(5rem, auto) 1fr;
    gap: 0.75rem;
    padding-block: 0.2rem;
    font-size: 0.9rem;
  }
  dt {
    color: var(--text-secondary);
  }
  dd {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  code {
    font-family: ui-monospace, monospace;
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  .download {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    padding: 0 1rem;
    border-radius: var(--radius-md);
    background: var(--accent-kit);
    color: var(--text-on-accent);
    font-weight: 650;
    text-decoration: none;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .commands {
    display: grid;
    gap: 0.3rem;
    padding-left: 1.1rem;
    list-style: disc;
  }
  .check {
    font-weight: 600;
    font-size: 0.9rem;
  }
</style>
