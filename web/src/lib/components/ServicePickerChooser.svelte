<script lang="ts">
  import type { ServiceConnection } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let {
    services,
    failed,
    onchoose,
    onsettings,
  }: {
    services: ServiceConnection[] | null;
    failed: boolean;
    onchoose: (service: ServiceConnection) => void;
    onsettings: () => void;
  } = $props();
</script>

{#if failed}<Notice tone="error">{m.services_failed()}</Notice>
{:else if !services}<p class="hint" role="status">{m.services_loading()}</p>
{:else if services.length === 0}
  <p>{m.services_picker_none()}</p>
  <div>
    <Button icon="link" label={m.services_picker_settings()} onclick={onsettings} />
  </div>
{:else}
  <h3>{m.services_picker_choose()}</h3>
  <ul class="list">
    {#each services as s (s.id)}
      <li>
        <button type="button" class="service" onclick={() => onchoose(s)}>
          <strong>{s.name}</strong><span class="hint">{s.host}</span>
        </button>
      </li>
    {/each}
  </ul>
{/if}

<style>
  h3 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .list {
    display: grid;
    gap: 0.4rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .service {
    display: grid;
    gap: 0.1rem;
    width: 100%;
    min-height: var(--hit-target);
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    text-align: start;
    cursor: pointer;
  }
  .service:hover,
  .service:focus-visible {
    border-color: var(--accent-kit);
  }
  .service strong {
    overflow-wrap: anywhere;
  }
</style>
