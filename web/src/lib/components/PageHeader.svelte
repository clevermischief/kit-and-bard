<script lang="ts">
  import type { Snippet } from "svelte";
  let {
    title,
    id,
    badge = "",
    intro = "",
    actions,
  }: { title: string; id: string; badge?: string; intro?: string; actions?: Snippet } = $props();
</script>

<header class="page-header">
  <div class="copy">
    <div class="title-row">
      <h2 {id}>{title}</h2>
      {#if badge}<span class="badge">{badge}</span>{/if}
    </div>
    {#if intro}<p>{intro}</p>{/if}
  </div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</header>

<style>
  .page-header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem 1rem;
    margin-bottom: 1.25rem;
  }
  .copy {
    min-width: 0;
  }
  .title-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .badge {
    padding: 0.12rem 0.55rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
    font-size: var(--font-size-min);
    font-weight: 600;
    line-height: 1.3;
  }
  h2 {
    font-family: var(--font-heading);
    font-size: 1.9rem;
    font-weight: 700;
    letter-spacing: -0.03em;
    line-height: 1.15;
  }
  p {
    margin-top: 0.25rem;
    color: var(--text-secondary);
    font-size: 0.95rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  @media (max-width: 639px) {
    .page-header {
      flex-wrap: nowrap;
      align-items: flex-start;
      margin-bottom: 1rem;
    }
    .copy {
      flex: 1;
    }
    .actions {
      flex-shrink: 0;
      justify-content: flex-end;
      max-width: 50%;
    }
    h2 {
      font-size: 1.5rem;
    }
    p {
      font-size: 0.875rem;
    }
  }
</style>
