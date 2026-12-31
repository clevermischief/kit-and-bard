<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import { lightColor, INITIAL_LIGHT_COLOR, OFF_LIGHT_COLOR } from "../player-sleep-light";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";

  // The full-size night light. Every sleep timer, a clock time included, is on the everyday controls.
  let { player, commander }: { player: PlayerView; commander: PlayerCommander } = $props();
  let color = $state(INITIAL_LIGHT_COLOR);
  const id = $props.id();

  function sendLight(value: string) {
    const requested = lightColor(value);
    if (requested) void commander.send("night_light", { color: requested });
  }
</script>

{#if player.model === "v3"}
  <fieldset class="grid min-w-0 gap-2">
    <legend class="float-left mb-1 w-full font-semibold">{m.light_heading()}</legend>
    <div class="flex flex-wrap items-center gap-2">
      <label for={id + "-color"} class="text-sm">{m.light_color_label()}</label>
      <input
        id={id + "-color"}
        type="color"
        bind:value={color}
        class="min-h-11 w-16 rounded-xl border border-border bg-surface p-1"
      />
      <ControlButton
        label={m.light_set()}
        disabled={!commander.enabled("night_light")}
        pending={commander.isPending("night_light")}
        onactivate={() => sendLight(color)}
      />
      <ControlButton
        label={m.light_off()}
        disabled={!commander.enabled("night_light")}
        onactivate={() => sendLight(OFF_LIGHT_COLOR)}
      />
    </div>
    <p class="text-sm text-muted">{m.light_readback_hint()}</p>
  </fieldset>
{/if}
