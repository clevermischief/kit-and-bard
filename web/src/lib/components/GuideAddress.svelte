<script lang="ts">
  // Setup guide: whether this instance is on HTTPS and what plain HTTP loses.
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let { https }: { https: boolean } = $props();
</script>

<h3>{m.guide_https_title()}</h3>
<p class="verdict" class:ok={https}>
  <Icon name={https ? "check" : "alert"} />{https
    ? m.guide_https_ok()
    : m.guide_https_plain_short()}
</p>
{#if !https}<p class="hint">{m.guide_https_plain()}</p>{/if}

<style>
  .verdict {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    font-weight: 600;
    color: var(--status-warn);
  }
  .verdict.ok {
    color: var(--status-ok);
  }
  .verdict :global(svg) {
    flex: none;
    margin-top: 0.15rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
</style>
