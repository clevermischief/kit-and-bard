<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let { id }: { id: string } = $props();
  let field: HTMLInputElement;
  let feedback = $state("");

  async function copyID() {
    try {
      await navigator.clipboard.writeText(id);
      feedback = m.scan_id_copied();
    } catch {
      field.focus();
      field.select();
      feedback = m.scan_id_selected();
    }
  }
</script>

<div class="missing">
  <span class="badge"><Icon name="cardMissing" size="2.5rem" /></span>
  <div class="description">
    <p role="status">{m.scan_no_id_match()} <span class="sr-only">{m.scan_card_id()} {id}</span></p>
    <label>
      {m.scan_card_id()} <input readonly value={id} size={id.length} bind:this={field} />
    </label>
    <details>
      <summary>{m.scan_lookup()}</summary>
      <p>{m.scan_lookup_hint()}</p>
      <div class="actions">
        <button onclick={copyID}>{m.scan_copy_id()}</button>
        <a href="https://ui.yackorder.org/catalog" target="_blank" rel="noopener noreferrer">
          {m.scan_open_catalog()} ↗
        </a>
      </div>
      <small role="status">{feedback}</small>
    </details>
  </div>
</div>

<style>
  .missing {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    min-width: 0;
  }
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 3rem;
    height: 3.5rem;
    color: var(--status-error);
  }
  .description {
    min-width: 0;
  }
  p {
    margin: 0;
    font-weight: 600;
  }
  label,
  details p,
  small {
    color: var(--text-secondary);
    font-size: 0.9rem;
    font-weight: 400;
  }
  label {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    flex-wrap: wrap;
    margin-top: 0.2rem;
  }
  input {
    min-width: 0;
    max-width: 100%;
    font-family: monospace;
    background: transparent;
    border: 0;
    color: var(--text-primary);
  }
  summary,
  a,
  button {
    min-height: var(--hit-target);
    align-content: center;
    cursor: pointer;
  }
  details p {
    max-width: 36ch;
  }
  .actions {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.75rem;
  }
  button {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.35rem 0.65rem;
  }
  a {
    color: var(--accent-kit);
    display: inline-grid;
  }
</style>
