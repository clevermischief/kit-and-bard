<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { fullFace, type Crop } from "../card-scan/photo";
  let {
    preview,
    regions,
    label = m.scan_read_face(),
    busy,
    onread,
  }: {
    preview: string;
    regions: Crop[];
    label?: string;
    busy: boolean;
    onread: (crops: Crop[]) => void;
  } = $props();
  let crop = $state<Crop>({ ...fullFace });
  let first = $state<{ x: number; y: number } | null>(null);
  const edges = ["left", "top", "right", "bottom"] as const;
  const labels = { left: m.scan_left, top: m.scan_top, right: m.scan_right, bottom: m.scan_bottom };
  function point(e: MouseEvent) {
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const x = Math.max(0, Math.min(100, (100 * (e.clientX - rect.left)) / rect.width));
    const y = Math.max(0, Math.min(100, (100 * (e.clientY - rect.top)) / rect.height));
    if (!first) {
      first = { x, y };
      return;
    }
    if (Math.abs(x - first.x) > 2 && Math.abs(y - first.y) > 2) {
      crop = {
        left: Math.min(first.x, x),
        right: Math.max(first.x, x),
        top: Math.min(first.y, y),
        bottom: Math.max(first.y, y),
      };
    }
    first = null;
  }
</script>

<div class="photo">
  <button
    type="button"
    class="surface"
    aria-label={m.scan_crop_hint()}
    onclick={point}
    disabled={busy}
  >
    <img src={preview} alt={m.scan_photo_alt()} />
    <span
      class="outline"
      style:left={crop.left + "%"}
      style:top={crop.top + "%"}
      style:width={crop.right - crop.left + "%"}
      style:height={crop.bottom - crop.top + "%"}
    ></span>
    {#if first}<span class="point" style:left={first.x + "%"} style:top={first.y + "%"}></span>{/if}
  </button>
</div>
<p>{first ? m.scan_second_corner() : m.scan_crop_hint()}</p>
{#if regions.length > 0}<div class="actions">
    {#each regions as region, i (i)}<button
        disabled={busy}
        onclick={() => {
          crop = { left: region.left, right: region.right, top: region.top, bottom: region.bottom };
          first = null;
        }}
      >
        {m.scan_face({ n: i + 1 })}
      </button>{/each}
  </div>{/if}
{#if regions.length > 1}<button class="read" disabled={busy} onclick={() => onread(regions)}>
    {m.scan_read_all({ n: regions.length })}
  </button>{/if}
<details>
  <summary>{m.scan_adjust()}</summary>
  {#each edges as edge (edge)}
    <label>
      {labels[edge]()}<input
        type="range"
        min={edge === "right" ? crop.left + 1 : edge === "bottom" ? crop.top + 1 : 0}
        max={edge === "left" ? crop.right - 1 : edge === "top" ? crop.bottom - 1 : 100}
        step="any"
        bind:value={crop[edge]}
        disabled={busy}
      />
    </label>
  {/each}
</details>
<button class="read" disabled={busy} onclick={() => onread([{ ...crop }])}>{label}</button>

<style>
  .photo {
    display: flex;
    justify-content: center;
    margin-block: 0.65rem;
  }
  .surface {
    display: block;
    position: relative;
    padding: 0;
    border: 0;
    cursor: crosshair;
    max-width: 100%;
  }
  img {
    display: block;
    max-height: 42dvh;
    max-width: 100%;
    width: auto;
  }
  .outline,
  .point {
    position: absolute;
    pointer-events: none;
    border: 3px solid var(--status-warn);
    box-shadow: inset 0 0 0 1px var(--bg-page);
  }
  .point {
    width: 0.65rem;
    height: 0.65rem;
    transform: translate(-50%, -50%);
    border-radius: 100%;
    background: var(--bg-page);
  }
  p {
    color: var(--text-secondary);
  }
  label {
    display: grid;
    grid-template-columns: 6rem 1fr;
    align-items: center;
    min-height: var(--hit-target);
  }
  .actions {
    display: flex;
    gap: 0.4rem;
    flex-wrap: wrap;
  }
  .actions button,
  .read,
  summary {
    min-height: var(--hit-target);
    padding: 0.5rem;
  }
  .read {
    color: var(--text-on-accent);
    background: var(--accent-kit);
    border-radius: var(--radius-sm);
  }
</style>
