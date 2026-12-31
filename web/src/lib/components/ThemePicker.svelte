<script lang="ts">
  import { RadioGroup } from "bits-ui";
  import { m } from "../paraglide/messages.js";
  import { parseTheme, THEMES, type Theme } from "../theme";

  let { theme, onchange }: { theme: Theme; onchange: (theme: Theme) => void } = $props();
  const labels: Record<Theme, () => string> = {
    system: m.theme_system,
    light: m.theme_light,
    dark: m.theme_dark,
    dim: m.theme_dim,
  };
</script>

<RadioGroup.Root
  value={theme}
  onValueChange={(value) => onchange(parseTheme(value))}
  aria-label={m.theme_label()}
  orientation="horizontal"
  class="theme-picker"
>
  {#each THEMES as t (t)}
    <RadioGroup.Item value={t} class="option">
      {labels[t]()}
    </RadioGroup.Item>
  {/each}
</RadioGroup.Root>

<style>
  :global(.theme-picker) {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--space-1);
    padding: var(--space-1);
    max-width: 32rem;
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }

  :global(.theme-picker .option) {
    min-height: var(--hit-target);
    padding-inline: var(--space-2);
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    font-size: 0.875rem;
  }

  :global(.theme-picker .option[data-state="checked"]) {
    background: var(--bg-surface);
    color: var(--text-primary);
    font-weight: 600;
    box-shadow: var(--shadow-raised);
  }
</style>
