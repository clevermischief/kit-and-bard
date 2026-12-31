<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import { seekSeconds } from "../player-navigation";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";

  // Typed jump for long audiobooks; the card itself offers -15s / +15s.
  let { player, commander }: { player: PlayerView; commander: PlayerCommander } = $props();
  let position = $state("");
  let seconds = $derived(seekSeconds(position));
  let valid = $derived(seconds !== null && player.duration !== null && seconds < player.duration);
  const id = $props.id();
</script>

<form
  class="seek"
  onsubmit={(event) => {
    event.preventDefault();
    if (valid && seconds !== null) void commander.send("seek", { seconds });
  }}
>
  <label for={id}>{m.seek_position()}</label>
  <div class="row">
    <input
      {id}
      bind:value={position}
      placeholder={m.seek_placeholder()}
      inputmode="numeric"
      maxlength="9"
      aria-describedby={id + "-help"}
      disabled={!commander.enabled("seek")}
    />
    <ControlButton
      label={m.seek_play()}
      disabled={!commander.enabled("seek") || !valid}
      pending={commander.isPending("seek")}
      onactivate={() => {
        if (seconds !== null) void commander.send("seek", { seconds });
      }}
    />
  </div>
  <p id={id + "-help"} class="help">{m.seek_format()}</p>
</form>

<style>
  .seek {
    display: grid;
    gap: 0.4rem;
  }
  label {
    font-size: 0.9rem;
    font-weight: 600;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }
  input {
    width: 7rem;
    min-width: 0;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.5rem 0.7rem;
  }
  .help {
    font-size: 0.8rem;
    color: var(--text-secondary);
  }
</style>
