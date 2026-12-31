<script lang="ts">
  // Saving and sharing. The files are made before the tap, because a phone's share
  // sheet only opens straight from one.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { Shape } from "../review/pen";
  import type { ReviewCard, Scene } from "../review/scene";
  import { serverVideo, serverWidths } from "../review/server-video";
  import type { VideoWidth } from "../review/video";
  import {
    deviceWidths,
    canShare,
    pictureFile,
    saveFiles,
    shareFiles,
    videoFile,
  } from "../review/share";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import ReviewPicture from "./ReviewPicture.svelte";
  import ReviewVideoOptions from "./ReviewVideoOptions.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    scene,
    scopeName,
    card,
    pictures,
    onclose,
  }: {
    scopeName: string;
    scene: Scene;
    card: ReviewCard;
    pictures: ReviewCard[];
    onclose: () => void;
  } = $props();
  const shapes: [Shape, () => string, () => string][] = [
    ["story", m.review_shape_story, m.review_shape_story_help],
    ["post", m.review_shape_post, m.review_shape_post_help],
    ["square", m.review_shape_square, m.review_shape_square_help],
  ];
  type Engine = "device" | "server";
  let device = $state<VideoWidth[]>([]),
    server = $state<VideoWidth[]>([]);
  let engine = $state<Engine>("device"),
    preferred = $state<VideoWidth | null>(null);
  let probe: AbortController | null = null;
  let checking = $state(false);
  let available = $derived(engine === "device" ? device : server);
  let width = $derived(preferred && available.includes(preferred) ? preferred : available[0]);
  let films = $derived(device.length > 0 || server.length > 0);
  let times = $state<Record<string, string>>({});
  let coverFile = $state.raw<File | null>(null);
  let shape = $state<Shape>("story");
  let what = $state<"one" | "all" | "video">("one");
  let files = $state.raw<File[]>([]);
  let making = $state(false),
    failure = $state(""),
    progress = $state(0);
  let controller: AbortController | null = null;
  let video = $derived(what === "video");
  let shareable = $derived(canShare(files));

  function checkSizes() {
    probe?.abort();
    const current = new AbortController();
    probe = current;
    checking = true;
    device = [];
    server = [];
    const selected = shape;
    const local = deviceWidths(selected).then((found) => {
      if (!current.signal.aborted) device = found;
    });
    const home = serverWidths(selected, current.signal).then((found) => {
      if (!current.signal.aborted) server = found;
    });
    void Promise.allSettled([local, home]).then(() => {
      if (!current.signal.aborted) checking = false;
    });
  }

  async function makeCover() {
    const selected = shape,
      current = probe;
    const file = await pictureFile("video-cover", scene, selected).catch(() => null);
    if (selected === shape && probe === current) coverFile = file;
  }

  async function pictureFiles(current: AbortController): Promise<File[]> {
    const made: File[] = [];
    for (const each of what === "all" ? pictures : [card]) {
      current.signal.throwIfAborted();
      made.push(await pictureFile(each, scene, shape));
    }
    return made;
  }
  async function make() {
    controller?.abort();
    const current = new AbortController();
    controller = current;
    files = [];
    making = true;
    failure = "";
    progress = 0;
    try {
      let made: File[];
      if (video) {
        if (!width) throw new Error("video_unavailable");
        const start = performance.now(),
          key = `${engine}-${shape}-${width}`;
        made = [
          engine === "server"
            ? await serverVideo(scene, shape, width, current.signal)
            : await videoFile(scene, shape, width, current.signal, (part) => {
                progress = part;
              }),
        ];
        if (controller === current)
          times[key] = ((performance.now() - start) / 1000).toLocaleString(undefined, {
            maximumFractionDigits: 1,
          });
      } else made = await pictureFiles(current);
      if (controller === current) files = made;
    } catch (error) {
      if (controller === current)
        failure =
          error instanceof Error && error.message === "video_busy"
            ? m.review_server_busy()
            : video
              ? m.review_video_failed()
              : m.review_share_failed();
    } finally {
      if (controller === current) making = false;
    }
  }
  function choose(next: {
    shape?: Shape;
    what?: typeof what;
    engine?: Engine;
    width?: VideoWidth;
  }) {
    shape = next.shape ?? shape;
    what = next.what ?? what;
    engine = next.engine ?? engine;
    if (next.width) preferred = next.width;
    if (next.shape && card === "countdown") {
      coverFile = null;
      checkSizes();
    }
    if (what === "video" && next.what && !device.length && server.length) engine = "server";
    if (what === "video" && !coverFile) void makeCover();
    if (what !== "video") {
      void make();
      return;
    }
    // A video is prepared on request. Discard any file made with the previous settings.
    controller?.abort();
    controller = null;
    files = [];
    making = false;
    failure = "";
  }
  async function share() {
    failure = "";
    try {
      await shareFiles(files);
    } catch {
      failure = m.review_share_failed();
    }
  }
  onMount(() => {
    if (card === "countdown") checkSizes();
    void make();
    return () => {
      probe?.abort();
      probe = null;
      controller?.abort();
      controller = null;
    };
  });
</script>

<Sheet title={m.review_share_title()} {onclose}>
  <p class="help scope">{m.review_scope_preview({ scope: scopeName })}</p>
  <div class="preview {shape}"><ReviewPicture {card} {scene} {shape} cover={video} /></div>
  <fieldset class="shapes">
    <legend>{m.review_shape()}</legend>
    {#each shapes as [value, name, help] (value)}
      <label class:chosen={shape === value}>
        <input
          type="radio"
          name="review-shape"
          checked={shape === value}
          onchange={() => choose({ shape: value })}
        /><b>{name()}</b><small>{help()}</small>
      </label>
    {/each}
  </fieldset>
  <fieldset>
    <legend>{m.review_what()}</legend>
    <label class="option">
      <input
        type="radio"
        name="review-what"
        checked={what === "one"}
        onchange={() => choose({ what: "one" })}
      />
      {card === "countdown" ? m.review_this_still() : m.review_this_picture()}
    </label>
    {#if card === "countdown"}
      <label class="option">
        <input
          type="radio"
          name="review-what"
          disabled={!films}
          checked={video}
          onchange={() => choose({ what: "video" })}
        /><span>
          {m.review_video()}<small>
            {checking || films ? m.review_video_help() : m.review_video_unavailable()}
          </small>
        </span>
      </label>
    {/if}
    {#if pictures.length > 1}<label class="option">
        <input
          type="radio"
          name="review-what"
          checked={what === "all"}
          onchange={() => choose({ what: "all" })}
        />
        {m.review_all_pictures({ count: pictures.length })}
      </label>{/if}
  </fieldset>
  {#if video}
    <ReviewVideoOptions
      {shape}
      {engine}
      {device}
      {server}
      {width}
      {available}
      {times}
      {coverFile}
      hasFiles={files.length > 0}
      {making}
      {progress}
      onengine={(next) => choose({ engine: next })}
      onwidth={(next) => choose({ width: next })}
      onmake={() => void make()}
      onsavecover={() => {
        if (coverFile) saveFiles([coverFile]);
      }}
    />
  {/if}
  {#if failure}<Notice tone="error">{failure}</Notice>{/if}
  <p class="help">
    {video && engine === "server" ? m.review_private_server() : m.review_private()}
  </p>
  {#if files.length && !shareable}<p class="help">{m.review_save_only()}</p>{/if}
  {#snippet footer()}
    <Button
      label={video
        ? m.review_save_video()
        : what === "all"
          ? m.review_save_pictures()
          : m.review_save()}
      pending={making && !video}
      disabled={!files.length}
      onclick={() => saveFiles(files)}
    />
    {#if !files.length || shareable}<Button
        variant="primary"
        label={m.review_share_open()}
        disabled={!files.length}
        onclick={() => void share()}
      />{/if}
  {/snippet}
</Sheet>

<style>
  .scope {
    text-align: center;
    margin-bottom: 0.6rem;
  }
  .preview {
    width: min(12rem, 60%);
    margin: 0 auto 0.75rem;
  }
  .preview.story {
    width: min(9.5rem, 50%);
  }
  fieldset {
    margin-top: 0.75rem;
  }
  legend {
    font-weight: 600;
    margin-bottom: 0.35rem;
  }
  .shapes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6rem, 1fr));
    gap: 0.5rem;
  }
  .shapes label {
    position: relative;
    display: block;
    padding: 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .shapes .chosen {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .shapes input {
    position: absolute;
    opacity: 0;
  }
  .shapes label:focus-within {
    outline: 2px solid var(--focus-ring);
  }
  small {
    display: block;
    color: var(--text-secondary);
    font-size: 0.85rem;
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
</style>
