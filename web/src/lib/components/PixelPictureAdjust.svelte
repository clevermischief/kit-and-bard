<script lang="ts">
  import { untrack } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { Picture } from "../pixel-resample";
  import type { PictureChoice } from "../pixel-trace";
  import { fullMask } from "../pixel-processing/mask";
  import { cutoutTrace } from "../pixel-processing/prepare";
  import type { Result } from "../pixel-processing/worker";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";
  import PixelCutoutCanvas from "./PixelCutoutCanvas.svelte";
  import PixelPicturePreview from "./PixelPicturePreview.svelte";

  let {
    picture,
    name,
    onapply,
    onclose,
  }: {
    picture: Picture;
    name: string;
    onapply: (choice: PictureChoice) => void;
    onclose: () => void;
  } = $props();
  let sheet = $state<Sheet>(),
    mask = $state.raw(untrack(() => fullMask(picture))),
    history = $state.raw<Uint8Array[]>([]);
  let tool = $state<"select" | "erase" | "restore">("select"),
    view = $state<"cutout" | "original" | "mask">("cutout");
  let tolerance = $state(0),
    radius = $state(5),
    fit = $state(false),
    padding = $state(1);
  let simplify = $state(false),
    colours = $state(8),
    busy = $state(true),
    error = $state(false);
  let pixels = $state.raw<Uint8ClampedArray>(new Uint8ClampedArray(1024));
  const tools = {
    select: m.pixel_adjust_remove,
    erase: m.pixel_adjust_erase,
    restore: m.pixel_adjust_restore,
  };
  const views = {
    cutout: m.pixel_adjust_view_cutout,
    original: m.pixel_adjust_view_original,
    mask: m.pixel_adjust_view_mask,
  };
  const empty = $derived(!pixels.some((alpha, i) => i % 4 === 3 && alpha > 0));

  $effect(() => {
    const request = { picture, mask, settings: { fit, padding, colours, smooth: false } },
      useSimple = simplify;
    busy = true;
    error = false;
    let active = true,
      worker: Worker | undefined;
    const timer = setTimeout(() => {
      worker = new Worker(new URL("../pixel-processing/worker.ts", import.meta.url), {
        type: "module",
      });
      worker.onmessage = (event: MessageEvent<Result>) => {
        if (!active) return;
        const result = event.data;
        const variant = result.ok
          ? result.conversion.variants.find((v) => v.method === (useSimple ? "vote" : "cutout"))
          : undefined;
        if (variant) pixels = variant.pixels;
        else error = true;
        busy = false;
        worker?.terminate();
      };
      worker.onerror = () => {
        if (active) {
          busy = false;
          error = true;
        }
        worker?.terminate();
      };
      worker.postMessage(request);
    }, 100);
    return () => {
      active = false;
      clearTimeout(timer);
      worker?.terminate();
    };
  });

  function remember() {
    history = [...history.slice(-19), mask.slice()];
  }
  function undo() {
    const previous = history.at(-1);
    if (previous) {
      mask = previous;
      history = history.slice(0, -1);
    }
  }
  function reset() {
    remember();
    mask = fullMask(picture);
  }
  function keys(event: KeyboardEvent) {
    if (!(event.ctrlKey || event.metaKey)) return;
    const key = event.key.toLowerCase();
    if (key !== "z" && key !== "y") return;
    event.preventDefault();
    event.stopPropagation();
    if (key === "z" && !event.shiftKey) undo();
  }
  function use(blank: boolean) {
    if (busy || error || empty) return;
    onapply({ px: pixels.slice(), trace: cutoutTrace(picture, mask, fit, padding), name, blank });
    sheet?.close();
  }
</script>

<Sheet bind:this={sheet} title={m.pixel_adjust_title()} size="wide" {onclose}>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions (scope undo in this dialog instead of the drawing beneath it) -->
  <div class="adjust" role="group" onkeydown={keys}>
    <p class="help">{m.pixel_adjust_help()}</p>
    <div class="workspace">
      <PixelCutoutCanvas
        {picture}
        {mask}
        {tool}
        {tolerance}
        {radius}
        {view}
        onbegin={remember}
        onchange={(next) => (mask = next)}
      />
      <div class="controls">
        <fieldset>
          <legend>{m.pixel_adjust_tool()}</legend>
          {#each Object.entries(tools) as [value, label] (value)}<label class="inline">
              <input type="radio" bind:group={tool} {value} />{label()}
            </label>{/each}
        </fieldset>
        <label>
          {m.pixel_adjust_tolerance({ value: tolerance })}<input
            type="range"
            min="0"
            max="50"
            bind:value={tolerance}
          />
        </label>
        <label>
          {m.pixel_adjust_radius({ value: radius })}<input
            type="range"
            min="1"
            max="32"
            bind:value={radius}
          />
        </label>
        <label>
          {m.pixel_adjust_view()}<select aria-label={m.pixel_adjust_view()} bind:value={view}>
            {#each Object.entries(views) as [value, label] (value)}<option {value}>
                {label()}
              </option>{/each}
          </select>
        </label>
        <div class="actions">
          <Button label={m.pixel_adjust_undo()} disabled={!history.length} onclick={undo} />
          <Button variant="quiet" label={m.pixel_adjust_reset()} onclick={reset} />
        </div>
      </div>
    </div>
    <label class="inline"><input type="checkbox" bind:checked={fit} />{m.pixel_adjust_fit()}</label>
    {#if fit}<label>
        {m.pixel_adjust_padding({ value: padding })}<input
          type="range"
          min="0"
          max="4"
          bind:value={padding}
        />
      </label>{/if}
    <label class="inline">
      <input type="checkbox" bind:checked={simplify} />{m.pixel_adjust_simplify()}
    </label>
    {#if simplify}<label>
        {m.pixel_adjust_colours()}<select
          aria-label={m.pixel_adjust_colours()}
          bind:value={colours}
        >
          {#each [4, 8, 16] as count (count)}<option value={count}>{count}</option>{/each}
        </select>
      </label>
      <p class="help">{m.pixel_adjust_simplify_help()}</p>{/if}
    <PixelPicturePreview {pixels} />
    {#if busy}<p role="status">{m.pixel_adjust_busy()}</p>{/if}
    {#if error}<Notice tone="error">
        {m.pixel_adjust_error()}
      </Notice>{:else if !busy && empty}<Notice>{m.pixel_adjust_empty()}</Notice>{/if}
    <div class="actions">
      <Button
        variant="primary"
        label={m.pixel_adjust_use()}
        disabled={busy || error || empty}
        onclick={() => use(false)}
      />
      <Button
        label={m.pixel_picture_trace()}
        disabled={busy || error || empty}
        onclick={() => use(true)}
      />
      <Button variant="quiet" label={m.pixel_adjust_cancel()} onclick={() => sheet?.close()} />
    </div>
  </div>
</Sheet>

<style>
  .adjust,
  .controls {
    display: grid;
    gap: 0.85rem;
    min-width: 0;
  }
  .workspace {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 1rem;
  }
  .controls {
    align-content: start;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  label {
    display: grid;
    gap: 0.35rem;
    min-width: 0;
  }
  .inline {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
  }
  fieldset {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.5rem;
    min-width: 0;
  }
  select {
    background: var(--bg-surface);
    color: var(--text-primary);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    min-height: var(--hit-target);
    width: 100%;
    padding: 0.5rem;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  @media (max-width: 600px) {
    .workspace {
      grid-template-columns: 1fr;
    }
  }
</style>
