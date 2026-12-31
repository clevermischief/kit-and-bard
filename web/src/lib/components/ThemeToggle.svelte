<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import type { Theme } from "../theme";
  import Icon from "./Icon.svelte";

  // One tap into Nursery Dim when walking into a dark bedroom, one tap back out.
  let { theme, onchange }: { theme: Theme; onchange: (theme: Theme) => void } = $props();
  let previous: Theme = "system";
  let dim = $derived(theme === "dim");

  function toggle() {
    if (dim) {
      onchange(previous);
      return;
    }
    previous = theme;
    onchange("dim");
  }
</script>

<button
  class="dim-toggle"
  class:dim
  aria-pressed={dim}
  aria-label={m.theme_dim_toggle()}
  title={m.theme_dim_toggle()}
  onclick={toggle}
>
  <Icon name={dim ? "sun" : "moon"} size="1.35rem" />
</button>

<style>
  .dim-toggle {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border-radius: 999px;
    color: var(--text-secondary);
    background: var(--bg-surface-raised);
  }
  .dim {
    color: var(--accent-bard);
  }
</style>
