<script lang="ts">
  // A moving GIF made into a moving icon: the parent chooses the frames, the server
  // converts with the same window or fit, and the result moves on the player's black screen.
  // A conversion starts once the choice has settled; a newer one cancels the older.
  import { m } from "../paraglide/messages.js";
  import { BuilderError } from "../builder";
  import {
    blobBase64,
    chosen,
    convertGif,
    convertRequest,
    frameStart,
    gifURL,
    seconds,
    tidyChoice,
    type FrameChoice,
    type MovingIcon,
  } from "../pixel-gif";
  import type { SourcePicture } from "../pixel-picture";
  import type { Fit, Square } from "../pixel-resample";
  import Notice from "./Notice.svelte";

  let {
    src,
    fit,
    square,
    result = $bindable(),
  }: { src: SourcePicture; fit: Fit; square: Square; result: MovingIcon | undefined } = $props();
  // svelte-ignore state_referenced_locally (each picture opens a new sheet section with its own choice)
  let choice = $state<FrameChoice>({ from: 1, to: src.frames, every: 1 });
  let busy = $state(false),
    error = $state(""),
    url = $state("");
  // svelte-ignore state_referenced_locally (each picture sheet encodes its fixed uploaded blob once)
  const data = blobBase64(src.blob);
  const id = $props.id();
  const plan = $derived(chosen(src.delays, choice));

  $effect(() => {
    const request = { fit, square: { ...square }, choice: { ...choice } };
    const abort = new AbortController();
    const timer = setTimeout(() => void convert(request, abort.signal), 400);
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  });

  $effect(() => {
    const shown = result ? gifURL(result.gif) : "";
    url = shown;
    return () => {
      if (shown) URL.revokeObjectURL(shown);
    };
  });

  async function convert(
    r: { fit: Fit; square: Square; choice: FrameChoice },
    signal: AbortSignal,
  ) {
    busy = true;
    error = "";
    try {
      result = await convertGif(convertRequest(await data, src, r.fit, r.square, r.choice), signal);
    } catch (e) {
      if (signal.aborted) return;
      result = undefined;
      error = e instanceof BuilderError ? e.code : "request_failed";
    } finally {
      if (!signal.aborted) busy = false;
    }
  }

  function set(key: keyof FrameChoice, event: Event) {
    choice = tidyChoice(src.frames, {
      ...choice,
      [key]: Number((event.currentTarget as HTMLInputElement).value),
    });
  }

  const errorText = (code: string) =>
    code === "icon_too_large"
      ? m.pixel_gif_too_large()
      : code === "picture_too_large"
        ? m.pixel_gif_too_much()
        : code === "convert_busy"
          ? m.pixel_gif_busy()
          : m.pixel_picture_unreadable();
</script>

<fieldset class="frames">
  <legend>
    {m.pixel_gif_frames({
      frames: src.frames,
      seconds: seconds(chosen(src.delays, { from: 1, to: src.frames, every: 1 }).durationMs),
    })}
  </legend>
  <label for={id + "-from"}>
    {m.pixel_gif_from()}
    <input
      id={id + "-from"}
      type="number"
      inputmode="numeric"
      min="1"
      max={src.frames}
      value={choice.from}
      onchange={(e) => set("from", e)}
    />
    <span class="when">
      {m.pixel_gif_at({ seconds: seconds(frameStart(src.delays, choice.from)) })}
    </span>
  </label>
  <label for={id + "-to"}>
    {m.pixel_gif_to()}
    <input
      id={id + "-to"}
      type="number"
      inputmode="numeric"
      min={choice.from}
      max={src.frames}
      value={choice.to}
      onchange={(e) => set("to", e)}
    />
    <span class="when">
      {m.pixel_gif_at({ seconds: seconds(frameStart(src.delays, choice.to)) })}
    </span>
  </label>
  <label for={id + "-every"}>
    {m.pixel_gif_every()}
    <input
      id={id + "-every"}
      type="number"
      inputmode="numeric"
      min="1"
      max={src.frames}
      value={choice.every}
      onchange={(e) => set("every", e)}
    />
  </label>
  <p class="hint">
    {m.pixel_gif_keeps({ frames: plan.frames, seconds: seconds(plan.durationMs) })}
  </p>
</fieldset>
<div class="result" aria-busy={busy}>
  <span
    class="screen"
    role="img"
    aria-label={result
      ? m.pixel_gif_result({ frames: result.frames, seconds: seconds(result.durationMs) })
      : m.pixel_gif_making()}
  >
    {#if url}<img src={url} alt="" width="128" height="128" />{:else}<span class="empty"
      ></span>{/if}
  </span>
  <p class="hint" role="status">
    {busy
      ? m.pixel_gif_making()
      : result
        ? m.pixel_gif_size({
            frames: result.frames,
            seconds: seconds(result.durationMs),
            kib: Math.ceil(result.gif.length / 1024),
          })
        : ""}
  </p>
</div>
{#if error}<Notice tone="error">{errorText(error)}</Notice>{/if}

<style>
  .frames {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }
  legend {
    font-weight: 600;
    margin-bottom: 0.4rem;
  }
  label {
    display: grid;
    gap: 0.2rem;
    flex: 1 1 6rem;
    align-content: start;
    font-size: 0.9rem;
  }
  input {
    min-height: var(--hit-target);
    width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .when,
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .frames .hint {
    flex-basis: 100%;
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
  img,
  .empty {
    display: block;
    width: 128px;
    height: 128px;
    image-rendering: pixelated;
  }
</style>
