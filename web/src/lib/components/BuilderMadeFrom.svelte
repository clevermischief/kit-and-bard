<script lang="ts">
  // What a chapter's audio was made from, when Studio made it from a file kept in Studio
  // files: the file, the stretch of it, and the speed. The parent can hear that
  // stretch as they recorded it, and a sample at the speed it was made to play at.
  import type { Copy } from "../api/types.gen";
  import { duration } from "../builder";
  import { speedText } from "../fit";
  import { originalAddress, sampleAddress } from "../kept-audio";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { copy }: { copy: Copy } = $props();
  let hearing = $state<"" | "original" | "made">(""),
    gone = $state(false);

  const media = $derived(copy.media ?? 0),
    from = $derived(copy.from ?? 0),
    to = $derived(copy.to ?? 0),
    tempo = $derived(copy.tempo ?? 100);
  const src = $derived(
    hearing === "original"
      ? originalAddress(media, from, to)
      : hearing === "made"
        ? sampleAddress(media, from, tempo)
        : "",
  );
</script>

<div class="made">
  <p>
    {m.builder_made_from({ name: copy.name ?? "", from: duration(from), to: duration(to) })}
    {tempo > 100 ? m.builder_made_speed({ speed: speedText(tempo) }) : m.builder_made_recorded()}
    {m.builder_made_note()}
  </p>
  {#if media === 0}
    <p class="hint">{m.builder_made_deleted()}</p>
  {:else}
    <div class="hear">
      <Button
        variant="quiet"
        icon="play"
        label={m.builder_made_hear_original()}
        pressed={hearing === "original"}
        onclick={() => {
          gone = false;
          hearing = hearing === "original" ? "" : "original";
        }}
      />
      {#if tempo > 100}
        <Button
          variant="quiet"
          icon="play"
          label={m.builder_made_hear_made()}
          pressed={hearing === "made"}
          onclick={() => {
            gone = false;
            hearing = hearing === "made" ? "" : "made";
          }}
        />
      {/if}
    </div>
  {/if}
  {#if src}
    {#key src}
      <audio
        controls
        autoplay
        {src}
        aria-label={hearing === "original"
          ? m.builder_made_hear_original()
          : m.builder_made_hear_made()}
        onerror={() => {
          hearing = "";
          gone = true;
        }}
      ></audio>
    {/key}
  {/if}
  {#if gone}<p class="hint" role="status">{m.builder_made_gone()}</p>{/if}
</div>

<style>
  .made {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.4rem;
    padding: 0.6rem 0.7rem;
    border: 1px dashed var(--border-subtle);
    border-radius: var(--radius-control);
    overflow-wrap: anywhere;
  }
  p {
    font-size: 0.9rem;
  }
  .hint {
    color: var(--text-secondary);
  }
  .hear {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  audio {
    width: 100%;
  }
</style>
