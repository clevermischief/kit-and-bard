<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import type { Shape } from "../review/pen";
  import { WIDTHS, videoHeight, type VideoWidth } from "../review/video";
  import Button from "./Button.svelte";

  type Engine = "device" | "server";

  let {
    shape,
    engine,
    device,
    server,
    width,
    available,
    times,
    coverFile,
    hasFiles,
    making,
    progress,
    onengine,
    onwidth,
    onmake,
    onsavecover,
  }: {
    shape: Shape;
    engine: Engine;
    device: VideoWidth[];
    server: VideoWidth[];
    width: VideoWidth | undefined;
    available: VideoWidth[];
    times: Record<string, string>;
    coverFile: File | null;
    hasFiles: boolean;
    making: boolean;
    progress: number;
    onengine: (engine: Engine) => void;
    onwidth: (width: VideoWidth) => void;
    onmake: () => void;
    onsavecover: () => void;
  } = $props();
</script>

{#if server.length || engine === "server"}
  <fieldset>
    <legend>{m.review_encode_where()}</legend>
    <label class="option">
      <input
        type="radio"
        name="review-engine"
        checked={engine === "device"}
        disabled={!device.length}
        onchange={() => onengine("device")}
      />{m.review_device()}
    </label>
    <label class="option">
      <input
        type="radio"
        name="review-engine"
        checked={engine === "server"}
        disabled={!server.length}
        onchange={() => onengine("server")}
      />{m.review_server()}
    </label>
  </fieldset>
{/if}
<fieldset>
  <legend>{m.review_resolution()}</legend>
  {#each WIDTHS as size (size)}
    <label class="option">
      <input
        type="radio"
        name="review-size"
        checked={width === size}
        disabled={!available.includes(size)}
        onchange={() => onwidth(size)}
      />
      {m.review_size_pixels({
        name: size === 2160 ? "4K" : `${size}p`,
        width: size,
        height: videoHeight(shape, size),
      })}
    </label>
  {/each}
</fieldset>
{#each ["device", "server"] as where (where)}
  {@const seconds = times[`${where}-${shape}-${width}`]}
  {#if seconds}<p class="help">
      {m.review_encode_time({
        where: where === "device" ? m.review_device() : m.review_server(),
        seconds,
      })}
    </p>{/if}
{/each}
{#if coverFile}<Button label={m.review_save_cover()} onclick={onsavecover} />{/if}
{#if !hasFiles}
  <Button wide label={m.review_make_video()} pending={making} disabled={!width} onclick={onmake} />
  {#if making}<progress
      max="1"
      value={engine === "device" ? progress : undefined}
      aria-label={m.review_making_video()}
    ></progress>
    <p class="help" role="status">{m.review_making_video()}</p>{/if}
{/if}

<style>
  fieldset {
    margin-top: 0.75rem;
  }
  legend {
    font-weight: 600;
    margin-bottom: 0.35rem;
  }
  .option {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
  }
  .option input {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent-kit);
  }
  .help {
    margin-top: 0.75rem;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  progress {
    width: 100%;
    margin-top: 0.75rem;
    accent-color: var(--accent-kit);
  }
</style>
