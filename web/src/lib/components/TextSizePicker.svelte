<script lang="ts">
  import { RadioGroup } from "bits-ui";
  import { m } from "../paraglide/messages.js";
  import {
    chooseTextSize,
    loadTextSize,
    parseTextSize,
    TEXT_SIZES,
    type TextSize,
  } from "../text-size";

  // Bigger words and buttons for whoever holds this phone. Each choice shows its own
  // size, so the difference is seen before it is picked.
  let size = $state<TextSize>(loadTextSize(globalThis.localStorage));
  const labels: Record<TextSize, () => string> = {
    standard: m.text_size_standard,
    large: m.text_size_large,
    larger: m.text_size_larger,
  };

  function choose(value: string) {
    size = parseTextSize(value);
    chooseTextSize(document, globalThis.localStorage, size);
  }
</script>

<RadioGroup.Root
  value={size}
  onValueChange={choose}
  aria-label={m.settings_text_size()}
  orientation="horizontal"
  class="text-size-picker"
>
  {#each TEXT_SIZES as option (option)}
    <RadioGroup.Item value={option} class="option {option}">
      <span class="sample" aria-hidden="true">{m.text_size_sample()}</span>{labels[option]()}
    </RadioGroup.Item>
  {/each}
</RadioGroup.Root>

<style>
  :global(.text-size-picker) {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-1);
    padding: var(--space-1);
    max-width: 32rem;
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  :global(.text-size-picker .option) {
    display: grid;
    justify-items: center;
    gap: 0.1rem;
    min-height: var(--hit-target);
    padding: var(--space-2);
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  :global(.text-size-picker .option[data-state="checked"]) {
    background: var(--bg-surface);
    color: var(--text-primary);
    font-weight: 600;
    box-shadow: var(--shadow-raised);
  }
  /* The samples are in px on purpose: they show the three sizes whichever one is on. */
  .sample {
    font-family: var(--font-heading);
    font-weight: 700;
    line-height: 1.2;
    font-size: 16px;
  }
  :global(.text-size-picker .large) .sample {
    font-size: 19px;
  }
  :global(.text-size-picker .larger) .sample {
    font-size: 22px;
  }
</style>
