<script lang="ts">
  // A moving icon in Pixel Lab: shown in the board's place and at the players' sizes on
  // the black screen. It is not edited pixel by pixel. With reduced motion it stays on its
  // first frame until Play.
  import { m } from "../paraglide/messages.js";
  import type { PixelEditor } from "../pixel-editor";
  import { gifURL, seconds, type MovingIcon } from "../pixel-gif";
  import Button from "./Button.svelte";

  let {
    editor,
    icon,
    onshown,
  }: { editor: PixelEditor; icon: MovingIcon; onshown: (image: string) => void } = $props();
  let playing = $state(!window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  const url = $derived(gifURL(icon.gif));
  // The first frame, which the editor holds while the icon is shown.
  const still = $derived.by(() => {
    void icon;
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = editor.doc.side;
    canvas
      .getContext("2d")
      ?.putImageData(
        new ImageData(new Uint8ClampedArray(editor.pixels()), editor.doc.side, editor.doc.side),
        0,
        0,
      );
    return canvas.toDataURL("image/png");
  });
  $effect(() => {
    const shown = url;
    return () => URL.revokeObjectURL(shown);
  });

  const src = $derived(playing ? url : still);
  $effect(() => {
    onshown(src);
  });
  const label = $derived(
    m.pixel_moving_label({ frames: icon.frames, seconds: seconds(icon.durationMs) }),
  );
</script>

<div class="moving">
  <span class="board" role="img" aria-label={label}><img {src} alt="" /></span>
  <p class="note">{m.pixel_moving_note()}</p>
  <Button
    variant="quiet"
    label={m.pixel_moving_play()}
    pressed={playing}
    onclick={() => (playing = !playing)}
  />
</div>

<style>
  .moving {
    display: grid;
    gap: 0.6rem;
    justify-items: center;
  }
  .board {
    display: grid;
    place-items: center;
    width: min(100%, 28rem);
    aspect-ratio: 1;
    border-radius: var(--radius-sm);
    background: var(--icon-screen);
  }
  img {
    width: 100%;
    height: 100%;
    image-rendering: pixelated;
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.85rem;
    text-align: center;
    max-width: 28rem;
  }
</style>
