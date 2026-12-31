<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import ScanPicker from "./ScanPicker.svelte";

  let {
    fronts,
    camera,
    nfc,
    working,
    sweeping,
    tapping,
    full,
    preview,
    review,
    rowCount,
    onfile,
    onlive,
    ontap,
    onpaste,
    oncleartap,
    ontogglereview,
  }: {
    fronts: string[];
    camera: boolean;
    nfc: boolean;
    working: boolean;
    sweeping: boolean;
    tapping: boolean;
    full: boolean;
    preview: string;
    review: boolean;
    rowCount: number;
    onfile: (input: HTMLInputElement) => void;
    onlive: () => void;
    ontap: (many: boolean) => void;
    onpaste: () => void;
    oncleartap: () => void;
    ontogglereview: () => void;
  } = $props();

  let take: HTMLInputElement;
  let choose: HTMLInputElement;
</script>

<input
  class="sr-only"
  tabindex="-1"
  bind:this={take}
  type="file"
  accept="image/*"
  capture="environment"
  aria-label={m.scan_take()}
  onchange={() => onfile(take)}
/>
<input
  class="sr-only"
  tabindex="-1"
  bind:this={choose}
  type="file"
  accept="image/*"
  aria-label={m.scan_choose()}
  onchange={() => onfile(choose)}
/>
{#if !sweeping}
  <ScanPicker
    {fronts}
    {camera}
    {nfc}
    busy={working}
    {full}
    intro={!preview && !rowCount && !tapping}
    choose={() => {
      oncleartap();
      choose.click();
    }}
    take={() => {
      oncleartap();
      take.click();
    }}
    live={() => {
      oncleartap();
      onlive();
    }}
    tap={ontap}
    paste={onpaste}
  />
  <div class="actions">
    {#if rowCount && (preview || !review)}<button disabled={working} onclick={ontogglereview}>
        {review ? m.scan_back() : m.scan_review({ n: rowCount })}
      </button>{/if}
  </div>
{/if}

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .actions button {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    padding: 0.45rem 0.75rem;
    border-radius: var(--radius-sm);
  }
  button:disabled {
    opacity: 0.55;
  }
</style>
