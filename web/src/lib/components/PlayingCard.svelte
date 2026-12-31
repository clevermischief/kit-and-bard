<script lang="ts">
  import type { LibraryCard, PlayerView } from "../api/types.gen";
  import { displayedCard } from "../players";
  import { m } from "../paraglide/messages.js";
  import CardInspector from "./CardInspector.svelte";
  import Icon from "./Icon.svelte";
  import Sheet from "./Sheet.svelte";

  let { player, small = false }: { player: PlayerView; small?: boolean } = $props();
  let failed = $state("");
  let selected = $state<LibraryCard | null>(null);
  let preview = $state<{ title: string; playerName: string; track: string } | null>(null);
  let last = $derived(displayedCard(player).kind === "last");
  let id = $derived(last ? player.last_card_id : player.display_card_id || player.active_card_id);
  let cover = $derived(last ? player.last_cover_url : player.cover_url);
  let title = $derived((last ? player.last_card : player.card_title) || m.player_card_unknown());
  let online = $derived(player.connection === "online");
  let current = $derived(
    last || (online && (id || cover || (player.card_title && player.playback === "playing"))),
  );

  function open() {
    if (!id) {
      preview = {
        title,
        playerName: player.name,
        track: last ? "" : player.track_title || player.chapter_title,
      };
      return;
    }
    selected = {
      id,
      title,
      cover_url: cover ?? "",
      kind: "other",
      author: "",
      series: "",
      description: "",
      duration: null,
      added_at: null,
      changed_at: null,
      played_at: null,
    };
  }
</script>

{#snippet art()}
  {#if cover && failed !== cover}
    <img src={cover} alt="" referrerpolicy="no-referrer" onerror={() => (failed = cover ?? "")} />
  {:else}
    <Icon name="music" size={small ? "1.25rem" : "1.5rem"} />
    {#if !small}<span>{title}</span>{/if}
  {/if}
{/snippet}

{#if current}
  <button
    type="button"
    class="cover"
    class:small
    aria-label={m.card_open({ title })}
    onclick={open}
  >
    {@render art()}
  </button>
{:else if small}
  <Icon name={online ? "music" : "moon"} size="1.3rem" />
{/if}
{#if selected}<CardInspector
    card={selected}
    fromPlayer
    preferredPlayer={player.id}
    onclose={() => (selected = null)}
  />{/if}
{#if preview}<Sheet title={preview.title} onclose={() => (preview = null)}>
    <p>{preview.playerName}</p>
    {#if preview.track}<p>{preview.track}</p>{/if}
  </Sheet>{/if}

<style>
  .cover {
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: center;
    gap: 0.35rem;
    width: 72px;
    height: 104px;
    flex: none;
    overflow: hidden;
    border: 1px solid var(--border-subtle);
    border-radius: 6px;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
  }
  .small {
    width: var(--hit-target);
    height: 4rem;
  }
  button {
    cursor: pointer;
  }
  button:hover,
  button:focus-visible {
    outline: 2px solid var(--accent-kit);
    outline-offset: 2px;
  }
  img {
    width: 100%;
    height: 100%;
    object-fit: contain;
    filter: brightness(var(--art-brightness, 1));
  }
  span {
    max-width: 100%;
    padding-inline: 0.2rem;
    font-size: var(--font-size-min);
    text-align: center;
    overflow-wrap: anywhere;
  }
</style>
