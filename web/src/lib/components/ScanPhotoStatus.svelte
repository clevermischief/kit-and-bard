<script lang="ts">
  import type { Crop } from "../card-scan/photo";
  import type { IndexProgress } from "../card-scan/scan-index";
  import { m } from "../paraglide/messages.js";
  import ScanPhotoCrop from "./ScanPhotoCrop.svelte";

  let {
    progress,
    cardsTotal,
    working,
    sweeping,
    failed,
    sizeHint,
    cropBudgetFull,
    preview,
    review,
    regions,
    full,
    onretry,
    onread,
  }: {
    progress: IndexProgress | undefined;
    cardsTotal: number;
    working: boolean;
    sweeping: boolean;
    failed: boolean;
    sizeHint: boolean;
    cropBudgetFull: boolean;
    preview: string;
    review: boolean;
    regions: Crop[];
    full: boolean;
    onretry: () => void;
    onread: (crops: Crop[]) => void;
  } = $props();
</script>

{#if progress?.phase === "stopped"}
  <p role="alert">
    {m.scan_matching_stopped()} <button onclick={onretry}>{m.library_retry()}</button>
  </p>
{:else if progress}
  {#if progress.phase === "ready"}<details class="readout">
      <summary>{m.scan_coverage({ n: progress.cards, total: cardsTotal })}</summary>
      <p>
        {m.scan_readout({ kept: progress.kept, covers: progress.covers, ms: progress.lastMs })}
      </p>
    </details>{:else}<p role="status">
      {m.scan_indexing({ n: progress.done, total: progress.covers })}
    </p>{/if}
  {#if working}<p role="status">{m.scan_working()}</p>{/if}
{/if}
{#if !sweeping && !working && !failed && sizeHint}<p role="status">{m.scan_small_faces()}</p>{/if}
{#if cropBudgetFull}<p role="status">{m.scan_crop_budget()}</p>{/if}
{#if failed}<p role="alert">{m.scan_failed()}</p>{/if}
{#if working && preview && !review}
  <div class="processing">
    <img src={preview} alt={m.scan_photo_alt()} />
    {#each regions as box, i (i)}<span
        style:left={box.left + "%"}
        style:top={box.top + "%"}
        style:width={box.right - box.left + "%"}
        style:height={box.bottom - box.top + "%"}
      >
        {m.scan_face({ n: i + 1 })}
      </span>{/each}
  </div>
{/if}
{#if !sweeping && !review && preview && !working}{#key preview}<ScanPhotoCrop
      {preview}
      {regions}
      busy={working || full}
      {onread}
    />{/key}{/if}

<style>
  .processing {
    position: relative;
    width: fit-content;
    max-width: 100%;
    margin: auto;
  }
  .processing img {
    display: block;
    max-width: 100%;
    max-height: 42dvh;
  }
  .processing span {
    position: absolute;
    border: 3px solid var(--status-warn);
    color: var(--text-primary);
    text-shadow: 0 1px var(--bg-page);
  }
  p button {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    padding: 0.45rem 0.75rem;
    border-radius: var(--radius-sm);
  }
  p {
    color: var(--text-secondary);
    margin-block: 0.6rem;
  }
  .readout {
    font-size: 0.8rem;
  }
</style>
