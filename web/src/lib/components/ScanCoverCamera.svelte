<script lang="ts">
  import type { LibraryCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import Sheet from "./Sheet.svelte";
  import CardPhotoEditor from "./CardPhotoEditor.svelte";

  let { held, onphoto }: { held: ReadonlySet<string>; onphoto: (card: LibraryCard) => void } =
    $props();
  let camera: HTMLInputElement;
  let target = $state.raw<LibraryCard | null>(null);
  let file = $state.raw<File | null>(null);

  export function take(card: LibraryCard) {
    if (card.kind !== "myo" || held.has(card.id)) return;
    target = card;
    camera.click();
  }

  function close() {
    file = null;
    target = null;
    camera.value = "";
  }
</script>

<input
  hidden
  type="file"
  accept="image/*"
  capture="environment"
  bind:this={camera}
  aria-label={m.photo_add()}
  oncancel={close}
  onchange={() => {
    file = camera.files?.[0] ?? null;
  }}
/>
{#if target && file && !held.has(target.id)}
  <Sheet title={m.scan_photograph_cover({ title: target.title })} onclose={close}>
    <CardPhotoEditor
      card={target}
      initialFile={file}
      oncancel={close}
      onchange={(card) => {
        onphoto(card);
        close();
      }}
    />
  </Sheet>
{/if}
