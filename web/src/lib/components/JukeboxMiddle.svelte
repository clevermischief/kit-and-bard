<script lang="ts">
  import type { HeraldCommand, HeraldPlayer, JukeboxState } from "../api/types.gen";
  import type { JukeboxClient } from "../jukebox-client";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import JukeboxMessage from "./JukeboxMessage.svelte";
  import JukeboxRemote from "./JukeboxRemote.svelte";

  let {
    jukebox,
    player,
    controls,
    now,
    busy,
    client,
    compact,
    columns,
    showCards,
    onbrowse,
    onpress,
  }: {
    jukebox: JukeboxState;
    player: HeraldPlayer | null;
    controls: Set<string>;
    now: number;
    busy: string;
    client: JukeboxClient;
    compact: boolean;
    columns: boolean;
    showCards: boolean;
    onbrowse: () => void;
    onpress: (key: string, request: HeraldCommand) => void;
  } = $props();
</script>

{#if compact && player && controls.has("play")}
  <button type="button" class="more-cards" aria-haspopup="dialog" onclick={onbrowse}>
    <Icon name="library" size="1.4rem" />{m.jukebox_open_library()}
  </button>
{/if}
<div class="middle" class:columns>
  {#if !jukebox.open}
    <JukeboxMessage
      icon="moon"
      text={jukebox.closed === "paused" ? m.jukebox_page_paused() : m.jukebox_page_closed()}
      banner
    />
  {/if}
  {#if jukebox.players.length === 0}
    <JukeboxMessage icon="speaker" text={m.jukebox_page_no_players()} />
  {:else if player}
    <JukeboxRemote
      {player}
      {controls}
      {now}
      open={jukebox.open}
      {busy}
      {client}
      tall={!compact && !showCards}
      stacked={columns}
      {onpress}
    />
  {:else}
    <JukeboxMessage icon="speaker" text={m.jukebox_page_choose_player()} banner />
  {/if}
</div>

<style>
  .more-cards {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.6rem;
    min-height: 3.5rem;
    padding: 0.5rem 1.25rem;
    border: 2px solid var(--accent-kit);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 1.1rem;
    font-weight: 700;
    cursor: pointer;
    touch-action: manipulation;
  }
  .more-cards:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  .middle {
    display: contents;
  }
  .middle.columns {
    grid-area: middle;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    min-height: 0;
  }
  .middle.columns > :global(.remote) {
    flex: 1 1 0;
    min-height: 0;
  }
</style>
