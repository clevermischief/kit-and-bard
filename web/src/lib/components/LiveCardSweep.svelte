<script lang="ts">
  import { onDestroy } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { LibraryCard } from "../api/types.gen";
  import { liveLoop } from "../card-scan/live-loop";
  import type { LiveMark } from "../card-scan/live-tracks";
  import { outlinePath } from "../card-scan/outline-path";
  import type { scanIndex } from "../card-scan/scan-index";
  import type { LiveFace } from "../card-scan/sweep";
  let {
    cards,
    index,
    count,
    save,
    onactive,
  }: {
    cards: LibraryCard[];
    // The scanner's one matching index, shared with still photos.
    index: ReturnType<typeof scanIndex>;
    count: number;
    save: (face: LiveFace, id: string, previousKey?: number) => number | undefined;
    onactive: (active: boolean) => void;
  } = $props();
  let video: HTMLVideoElement;
  // The camera picture's size in pixels, so outlines are drawn in its own proportions.
  let frame = $state({ width: 3, height: 4 });
  let active = $state(false),
    failed = $state(false);
  // Each card in view, outlined along its own four corners and followed as the camera moves.
  let marks = $state.raw<LiveMark[]>([]);
  // Titles confirmed in this sweep, newest first. They stay on screen while the camera moves on.
  let recent = $state<string[]>([]);
  let session: AbortController | undefined;
  let stream: MediaStream | undefined;
  const title = (id: string) => cards.find((c) => c.id === id)?.title ?? "";
  function stop() {
    session?.abort();
    session = undefined;
    stream?.getTracks().forEach((t) => t.stop());
    stream = undefined;
    if (video) video.srcObject = null;
    marks = [];
    active = false;
    onactive(false);
  }
  function interrupted() {
    if (active) {
      stop();
      failed = true;
    }
  }
  function hidden() {
    if (document.hidden && active) stop();
  }
  onDestroy(stop);
  function show(next: LiveMark[]) {
    marks = next;
    const named = next
      .filter((mark) => mark.state === "sure")
      .map((mark) => title(mark.id))
      .filter(Boolean);
    if (named.some((name) => !recent.includes(name)))
      recent = [...new Set([...named, ...recent])].slice(0, 4);
  }

  export async function start() {
    if (active) return;
    const current = new AbortController();
    session = current;
    failed = false;
    recent = [];
    active = true;
    onactive(true);
    try {
      const camera = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: {
          facingMode: { ideal: "environment" },
          width: { ideal: 1280 },
          height: { ideal: 960 },
          frameRate: { ideal: 30 },
        },
      });
      if (current.signal.aborted) {
        camera.getTracks().forEach((t) => t.stop());
        return;
      }
      stream = camera;
      for (const track of camera.getVideoTracks())
        track.addEventListener("ended", interrupted, { signal: current.signal });
      video.srcObject = camera;
      await video.play();
      if (current.signal.aborted) return;
      frame = { width: video.videoWidth || 3, height: video.videoHeight || 4 };
      liveLoop(video, current.signal, {
        ready: index.isReady,
        findLive: index.findLive,
        cover: index.cover,
        save,
        display: show,
        failed: interrupted,
      });
    } catch {
      if (!current.signal.aborted) interrupted();
    }
  }
</script>

<svelte:window onpagehide={stop} />
<svelte:document onvisibilitychange={hidden} />
{#if active}
  <button onclick={stop}>{m.scan_review({ n: count })}</button>
  <span class="sr-only" role="status">{m.scan_review({ n: count })}</span>
{/if}
{#if failed}<p role="alert">{m.scan_camera_failed()}</p>{/if}
<div class="viewer" hidden={!active}>
  <video bind:this={video} muted playsinline aria-label={m.scan_live_view()}></video>
  <svg viewBox="0 0 {frame.width} {frame.height}" preserveAspectRatio="none" aria-hidden="true">
    {#each marks as mark (mark.key)}<path
        class={mark.state}
        d={outlinePath(mark.corners, frame)}
      />{/each}
  </svg>
  {#each marks as mark (mark.key)}
    <div
      class="outline"
      class:known={mark.state === "sure"}
      style:left={((mark.corners[2]?.x ?? 0) + (mark.corners[3]?.x ?? 0)) / 2 + "%"}
      style:top={((mark.corners[2]?.y ?? 0) + (mark.corners[3]?.y ?? 0)) / 2 + "%"}
    >
      {#if mark.state === "sure"}✓ {title(mark.id)}{/if}
    </div>
  {/each}
</div>
{#if active && recent.length}
  <ul class="recent" aria-live="polite">
    {#each recent as name (name)}<li>✓ {name}</li>{/each}
  </ul>
{/if}

<style>
  button {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    padding: 0.45rem 0.75rem;
    border-radius: var(--radius-sm);
  }
  .viewer {
    position: relative;
    width: fit-content;
    max-width: 100%;
    margin: 0.5rem auto;
    overflow: hidden;
  }
  video {
    display: block;
    max-width: 100%;
    max-height: 62dvh;
  }
  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
  path {
    fill: none;
    stroke: var(--status-warn);
    stroke-width: 3;
    vector-effect: non-scaling-stroke;
  }
  path.sure {
    stroke: var(--status-ok);
    stroke-width: 4;
    fill: var(--status-ok);
    fill-opacity: 0.16;
  }
  .outline {
    position: absolute;
    transform: translate(-50%, -110%);
    max-width: 46%;
    pointer-events: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    padding: 0.1rem 0.35rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.8rem;
  }
  .outline:empty {
    display: none;
  }
  .recent {
    list-style: none;
    margin: 0.25rem 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.75rem;
    color: var(--text-primary);
    font-size: 0.9rem;
  }
</style>
