<script lang="ts">
  // Making an icon from a picture: choose a file, drop one, paste one or its web address,
  // or type the address for this server to fetch. Then cut it with the square window or a fit,
  // and either shrink it into the drawing or trace it on a blank board. A moving GIF can stay
  // moving, with the frames the parent chooses, or give its first frame.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { BuilderError } from "../builder";
  import { keepFile } from "../studio-media";
  import { ICON_SIDE } from "../pixel-doc";
  import { firstFrame, type MovingIcon } from "../pixel-gif";
  import {
    PICTURE_ACCEPT,
    fetchPicture,
    pictureFrom,
    pictureName,
    readPicture,
    type SourcePicture,
  } from "../pixel-picture";
  import { pictureError } from "../picture-errors";
  import {
    FITS,
    clampSquare,
    shrink,
    type Fit,
    type Picture,
    type Square,
  } from "../pixel-resample";
  import { workingPicture } from "../pixel-processing/prepare";
  import { traceOf, type PictureChoice } from "../pixel-trace";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import PixelGifConvert from "./PixelGifConvert.svelte";
  import PixelPictureWindow from "./PixelPictureWindow.svelte";
  import PixelPictureAdjust from "./PixelPictureAdjust.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    initial,
    onuse,
    onclose,
  }: {
    initial?: File | string | undefined;
    onuse: (choice: PictureChoice) => void;
    onclose: () => void;
  } = $props();
  let sheet = $state<Sheet>(),
    preview = $state<HTMLCanvasElement>(),
    input = $state<HTMLInputElement>();
  let src = $state.raw<SourcePicture>(),
    fit = $state<Fit>("box"),
    square = $state<Square>({ x: 0, y: 0, size: 1 });
  let address = $state(""),
    busy = $state(false),
    error = $state(""),
    over = $state(false);
  let keepMoving = $state(true),
    moving = $state.raw<MovingIcon>();
  let adjusting = $state.raw<Picture>();
  const animate = $derived(!!src && src.frames > 1 && keepMoving);
  const px = $derived(src ? shrink(src.picture, fit, square) : undefined);
  const FIT_LABELS: Record<Fit, () => string> = {
    box: m.pixel_fit_box,
    contain: m.pixel_fit_contain,
    crop: m.pixel_fit_crop,
    stretch: m.pixel_fit_stretch,
  };

  $effect(() => {
    if (px)
      preview
        ?.getContext("2d")
        ?.putImageData(new ImageData(new Uint8ClampedArray(px), ICON_SIDE, ICON_SIDE), 0, 0);
  });

  async function take(given: File | Blob | string, name = "", keep = true) {
    busy = true;
    error = "";
    adjusting = undefined;
    try {
      const blob = typeof given === "string" ? await fetchPicture(given) : given;
      const title =
        typeof given === "string"
          ? pictureName(new URL(given).pathname)
          : given instanceof File
            ? pictureName(given.name)
            : name;
      src = await readPicture(blob, title);
      if (typeof given !== "string" && keep) void keepFile(blob, "picture", title || "picture"); // for later
      square = clampSquare(src.picture);
      fit = "box";
      keepMoving = true;
      moving = undefined;
    } catch (e) {
      error = e instanceof BuilderError ? e.code : "request_failed";
    } finally {
      busy = false;
    }
  }

  function picked(event: Event) {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    if (file) void take(file);
    if (input) input.value = "";
  }

  function dropped(event: DragEvent) {
    event.preventDefault();
    over = false;
    const given = pictureFrom(event.dataTransfer);
    if (given) void take(given);
  }

  // pasted takes a picture or a lone web address pasted anywhere but into a text field.
  function pasted(event: ClipboardEvent) {
    if (adjusting) return;
    const given = pictureFrom(event.clipboardData);
    const typing = event.target instanceof HTMLInputElement && event.target.type !== "range";
    if (!given || (typing && typeof given === "string")) return;
    event.preventDefault();
    void take(given);
  }

  async function use(blank: boolean) {
    if (!src || !px) return;
    const trace = traceOf(src, fit, square);
    if (animate) {
      if (!moving) return;
      try {
        const icon = moving,
          first = await firstFrame(icon.gif);
        onuse({ px: first, trace, name: src.name, blank: false, moving: { icon, first } });
      } catch {
        error = "picture_unreadable";
        return;
      }
    } else {
      onuse({ px, trace, name: src.name, blank });
    }
    sheet?.close();
  }

  function adjust() {
    if (!src || animate) return;
    try {
      adjusting = workingPicture(src, fit, square);
    } catch {
      error = "picture_unreadable";
    }
  }

  onMount(() => {
    if (initial) void take(initial);
  });
</script>

<svelte:window onpaste={pasted} />

<Sheet bind:this={sheet} title={m.pixel_picture_title()} size="wide" {onclose}>
  <div class="picture">
    {#if error}<Notice tone="error">{pictureError(error)}</Notice>{/if}
    {#if !src}
      <div
        class="drop"
        class:over
        role="group"
        aria-label={m.pixel_picture_drop_label()}
        ondragover={(e) => {
          e.preventDefault();
          over = true;
        }}
        ondragleave={() => (over = false)}
        ondrop={dropped}
      >
        <p>{m.pixel_picture_drop()}</p>
        <Button
          variant="primary"
          icon="plus"
          label={m.pixel_picture_choose()}
          pending={busy}
          onclick={() => input?.click()}
        />
        <input
          bind:this={input}
          class="file"
          type="file"
          accept={PICTURE_ACCEPT}
          tabindex="-1"
          aria-hidden="true"
          onchange={picked}
        />
      </div>
      <form
        class="address"
        onsubmit={(e) => {
          e.preventDefault();
          if (address.trim()) void take(address.trim());
        }}
      >
        <label for="pixel-picture-address">{m.pixel_picture_address()}</label>
        <div class="row">
          <input
            id="pixel-picture-address"
            type="url"
            inputmode="url"
            autocomplete="off"
            placeholder="https://"
            bind:value={address}
          />
          <Button
            type="submit"
            label={m.pixel_picture_fetch()}
            pending={busy}
            disabled={!address.trim()}
          />
        </div>
        <p class="hint">{m.pixel_picture_address_hint()}</p>
      </form>
    {:else}
      {#if src.frames > 1}
        <div class="fits" role="group" aria-label={m.pixel_picture_moving()}>
          <Button
            label={m.pixel_gif_keep_moving()}
            pressed={keepMoving}
            onclick={() => (keepMoving = true)}
          />
          <Button
            label={m.pixel_gif_first_only()}
            pressed={!keepMoving}
            onclick={() => (keepMoving = false)}
          />
        </div>
      {/if}
      <div class="fits" role="group" aria-label={m.pixel_fit_label()}>
        {#each FITS as f (f)}<Button
            label={FIT_LABELS[f]()}
            pressed={fit === f}
            onclick={() => (fit = f)}
          />{/each}
      </div>
      {#if fit === "box"}<PixelPictureWindow {src} bind:square />{/if}
      {#if animate}
        <PixelGifConvert {src} {fit} {square} bind:result={moving} />
      {:else}
        <div class="result">
          <span class="screen" role="img" aria-label={m.pixel_picture_result()}>
            <canvas bind:this={preview} width={ICON_SIDE} height={ICON_SIDE}></canvas>
          </span>
          <p class="hint">{m.pixel_picture_result_hint()}</p>
        </div>
      {/if}
      <div class="actions">
        {#if !animate}<Button label={m.pixel_adjust_open()} onclick={adjust} />{/if}
        <Button
          variant="primary"
          label={m.pixel_picture_use()}
          disabled={animate && !moving}
          onclick={() => void use(false)}
        />
        {#if !animate}<Button label={m.pixel_picture_trace()} onclick={() => void use(true)} />{/if}
        <Button
          variant="quiet"
          label={m.pixel_picture_another()}
          onclick={() => {
            src = undefined;
            error = "";
          }}
        />
      </div>
    {/if}
  </div>
</Sheet>

{#if adjusting && src && !animate}
  <PixelPictureAdjust
    picture={adjusting}
    name={src.name}
    onapply={(choice) => {
      onuse(choice);
      sheet?.close();
    }}
    onclose={() => (adjusting = undefined)}
  />
{/if}

<style>
  .picture {
    display: grid;
    gap: 1rem;
  }
  .drop {
    display: grid;
    gap: 0.75rem;
    justify-items: center;
    padding: 1.5rem 1rem;
    border: 2px dashed var(--border-subtle);
    border-radius: var(--radius-md);
    text-align: center;
  }
  .drop.over {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 8%, var(--bg-surface));
  }
  .file {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
    pointer-events: none;
  }
  .address {
    display: grid;
    gap: 0.35rem;
  }
  .address label {
    font-weight: 600;
    font-size: 0.9rem;
  }
  .row {
    display: flex;
    gap: 0.5rem;
  }
  .row input {
    flex: 1;
    min-width: 0;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .fits,
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .result {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }
  .screen {
    display: grid;
    place-items: center;
    padding: 0.5rem;
    border-radius: var(--radius-md);
    background: var(--icon-screen);
  }
  .screen canvas {
    display: block;
    width: 128px;
    height: 128px;
    image-rendering: pixelated;
  }
</style>
