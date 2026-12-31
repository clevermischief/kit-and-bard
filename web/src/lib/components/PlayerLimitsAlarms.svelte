<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import { HardwareEditor, hardwareErrorLabel } from "../hardware-editor.svelte";
  import { AlarmCards } from "../alarm-cards.svelte";
  import { m } from "../paraglide/messages.js";
  import HardwareVolume from "./HardwareVolume.svelte";
  import HardwareAlarms from "./HardwareAlarms.svelte";
  import HardwareCopy from "./HardwareCopy.svelte";
  import HardwareUndo from "./HardwareUndo.svelte";

  // One player's day and night volume limits and its alarms, on its own page. The same
  // editor parts Settings used, for this player only. Settings are kept by the provider, so they
  // can be changed while the player is off. Nothing is read until this section is opened, and a
  // hidden player's settings stay here too. players are the copy destinations.
  let {
    id,
    players,
    startOpen = false,
  }: { id: string; players: PlayerView[]; startOpen?: boolean } = $props();
  let open = $state(false);
  const editor = new HardwareEditor(() => id);
  const sounds = new AlarmCards();
  onMount(() => {
    if (startOpen) open = true;
  });
  onDestroy(() => editor.destroy());
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (event.currentTarget.open && !editor.view && !editor.busy) void editor.load();
  }}
  class="limits"
>
  <summary>{m.hw_heading()}</summary>
  {#if open}
    <div class="grid gap-4 pt-3">
      <p class="text-sm text-muted">{m.hw_help()}</p>
      {#if editor.error}<p role="alert">{hardwareErrorLabel(editor.error)}</p>{/if}
      {#if editor.busy}<p role="status">{m.hw_working()}</p>{/if}
      {#if editor.saved}<p role="status">{m.hw_saved()}</p>{/if}
      {#if editor.view}
        {@const view = editor.view}
        <p class="text-sm text-muted">
          {m.hw_read_at({ time: new Date(view.read_at).toLocaleString() })}
        </p>
        {#if editor.draft}<p class="text-sm">{m.hw_draft_help()}</p>{/if}
        {#key view.revision}
          <HardwareVolume
            {view}
            disabled={editor.disabled("volume")}
            ondraft={() => editor.begin("volume")}
            onsave={(c) => editor.change(c)}
          />
          <HardwareAlarms
            {view}
            {sounds}
            disabled={editor.disabled("alarm")}
            ondraft={() => editor.begin("alarm")}
            oncancel={() => editor.cancel()}
            onsave={(c) => editor.change(c)}
          />
          {#if players.some((p) => p.id !== id)}<HardwareCopy
              {view}
              {players}
              titles={sounds.titles}
              disabled={editor.disabled("copy")}
              ondraft={() => editor.begin("copy")}
              onbusy={(value) => editor.hold(value)}
              oncancel={() => editor.cancel()}
            />{/if}
          <HardwareUndo
            {view}
            titles={sounds.titles}
            disabled={editor.disabled("undo")}
            ondraft={() => editor.begin("undo")}
            onbusy={(value) => editor.hold(value)}
            oncancel={() => editor.cancel()}
            onrestored={(next) => editor.restored(next)}
          />
        {/key}
      {/if}
      <button
        type="button"
        class="min-h-11 justify-self-start rounded border border-border px-3"
        disabled={editor.busy}
        onclick={() => void editor.load()}
      >
        {editor.draft ? m.hw_discard_reload() : m.hw_reload()}
      </button>
    </div>
  {/if}
</details>

<style>
  summary {
    min-height: var(--hit-target);
    padding-block: 0.6rem;
    cursor: pointer;
    font-weight: 650;
  }
</style>
