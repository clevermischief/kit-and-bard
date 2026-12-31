<script lang="ts">
  // A player's own part of the command log, read only when opened.
  import { m } from "../paraglide/messages.js";
  import CommandLog from "./CommandLog.svelte";

  let { id }: { id: string } = $props();
  let open = $state(false);
</script>

<details class="commands" bind:open>
  <summary>{m.player_commands_heading()}</summary>
  {#if open}{#key id}<CommandLog filter={{ player: id }} compact />{/key}{/if}
</details>

<style>
  .commands summary {
    cursor: pointer;
    font-weight: 650;
    min-height: var(--hit-target);
    display: flex;
    align-items: center;
  }
</style>
