<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { decodeShellColour } from "../player-colours";
  import { FULLSIZE_CARD_TOP, MINI_ART, miniScreenPixels } from "../player-illustration-geometry";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import PlayerHardware from "./PlayerHardware.svelte";
  let { player }: { player: PlayerView } = $props();
  let online = $derived(player.connection === "online");
  // The actor remembers physical insertion separately from what is playing.
  let held = $derived(online && player.card_inserted);
  let failed = $state("");
  // The player's screen shows the playing chapter's 16x16 icon; the dashboard does the same.
  let icon = $derived(online ? player.icon_url : "");
  let streamed = $derived(
    online &&
      !held &&
      player.card_presence !== "physical" &&
      (player.card_presence === "remote" || player.playback === "playing"),
  );
  let mini = $derived(player.model === "mini" || player.model === "minie");
  let jacket = $derived(decodeShellColour(player.shell_colour) !== "white");
  let miniScreen = $derived(miniScreenPixels(jacket));
  const led = $props.id();
</script>

<div
  class="illustration"
  class:offline={!online}
  class:mini
  class:fullsize={player.model === "v3"}
  style={`--card-top:${FULLSIZE_CARD_TOP}px;--led:url(#${led});--mini-card-top:${MINI_ART.cardTop}px;--mini-screen-left:${miniScreen.x}px;--mini-screen-top:${miniScreen.y}px;--mini-screen-size:${miniScreen.size}px;--mini-screen-radius:${miniScreen.radius}px`}
>
  <!-- The full-size display is LEDs behind a white panel: a black pixel is an unlit LED,
       so it shows the panel. Alpha follows brightness, and lit pixels glow a little. -->
  <svg class="filters" aria-hidden="true" focusable="false">
    <filter id={led} color-interpolation-filters="sRGB">
      <feColorMatrix
        in="SourceGraphic"
        type="matrix"
        values="1 0 0 0 0 0 1 0 0 0 0 0 1 0 0 3 3 3 0 -0.12"
        result="lit"
      />
      <feComposite in="lit" in2="SourceGraphic" operator="in" result="pixels" />
      <feGaussianBlur in="pixels" stdDeviation="1.4" result="glow" />
      <feMerge><feMergeNode in="glow" /><feMergeNode in="pixels" /></feMerge>
    </filter>
  </svg>
  {#if held}
    <div
      class="inserted-card"
      role="img"
      aria-label={m.card_inserted_art({
        title: player.slot_card_title || m.player_card_physical(),
      })}
    >
      {#if player.slot_cover_url && failed !== player.slot_cover_url}
        <img
          src={player.slot_cover_url}
          alt=""
          referrerpolicy="no-referrer"
          onerror={() => (failed = player.slot_cover_url)}
        />
      {:else}
        <svg viewBox="0 0 70 70" aria-hidden="true">
          <path d="M10 52 30 23l13 18 8-10 13 21Z" /><circle cx="51" cy="15" r="6" />
        </svg>
      {/if}
    </div>
  {:else if streamed}
    <div
      class="streamed"
      role="img"
      aria-label={player.card_presence === "remote"
        ? m.player_card_streamed()
        : m.player_without_card()}
    >
      <Icon name="stream" size="1.9rem" />
    </div>
  {/if}
  <div class="device" aria-hidden="true">
    <PlayerHardware {mini} {jacket} />
    <div class="screen" class:playing={online && player.playback === "playing"}>
      {#if icon}<PixelIcon src={icon} size={mini ? 48 : 80} />
      {:else if online && player.playback === "playing"}<svg viewBox="0 0 32 32">
          <path d="m9 7 18 9-18 9Z" />
        </svg>
      {:else}<svg viewBox="0 0 32 32">
          <circle cx="8" cy="16" r="1" /><circle cx="16" cy="16" r="1" /><circle
            cx="24"
            cy="16"
            r="1"
          />
        </svg>{/if}
    </div>
  </div>
  {#if streamed}<span class="source">{m.player_without_card()}</span>{/if}
</div>

<style>
  .illustration {
    position: relative;
    width: 176px;
    height: 208px;
    margin: 0.25rem auto 0;
    isolation: isolate;
  }
  .device {
    position: absolute;
    inset: 0;
    filter: brightness(var(--art-brightness, 1));
  }
  .filters {
    position: absolute;
    width: 0;
    height: 0;
  }
  .fullsize .screen :global(.pixel-icon img) {
    filter: var(--led);
  }
  .inserted-card {
    position: absolute;
    z-index: -1;
    top: var(--card-top);
    left: 53px;
    width: 70px;
    height: 106px;
    border: 3px solid var(--bg-surface);
    border-radius: 8px;
    background: var(--bg-surface-raised);
    overflow: hidden;
    box-shadow: var(--shadow-raised);
  }
  .streamed {
    position: absolute;
    z-index: -1;
    top: calc(var(--card-top) + 6px);
    left: 53px;
    width: 70px;
    height: 100px;
    display: grid;
    place-items: start center;
    padding-top: 14px;
    border: 2px dashed var(--accent-kit);
    border-radius: 8px;
    background: color-mix(in srgb, var(--accent-kit) 10%, var(--bg-surface));
    color: var(--accent-kit);
  }
  .mini .streamed {
    top: calc(var(--mini-card-top) + 6px);
  }
  .inserted-card img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: top;
  }
  .mini .inserted-card {
    top: var(--mini-card-top);
  }
  .inserted-card svg {
    fill: var(--accent-bard);
    width: 100%;
  }
  .screen {
    position: absolute;
    left: 30px;
    top: 68px;
    width: 116px;
    height: 116px;
    display: grid;
    place-items: center;
  }
  .mini .screen {
    left: var(--mini-screen-left);
    top: var(--mini-screen-top);
    width: var(--mini-screen-size);
    height: var(--mini-screen-size);
    border-radius: var(--mini-screen-radius);
    overflow: hidden;
  }
  .screen svg {
    width: 64px;
    height: 64px;
    fill: none;
    stroke: var(--screen-ink);
    stroke-width: 2;
  }
  .mini .screen svg {
    width: 39px;
    height: 39px;
  }
  .screen.playing svg {
    fill: var(--screen-ink);
  }
  .offline .device {
    filter: saturate(0.35) brightness(var(--art-brightness, 1));
    opacity: 0.65;
  }
  .source {
    position: absolute;
    bottom: -17px;
    inset-inline: -25px;
    text-align: center;
    font-size: var(--font-size-min);
    color: var(--text-secondary);
  }
</style>
