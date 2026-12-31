<script lang="ts">
  // Who's listening: the people the parent lets this jukebox show. Choosing one makes
  // Most popular follow their last 30 days and Pick for me their favourites; tapping them
  // again lets them go. Nobody is chosen when the page opens.
  import type { HeraldPerson } from "../api/types.gen";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";

  let {
    people,
    chosen,
    onchoose,
  }: { people: HeraldPerson[]; chosen: number | null; onchoose: (id: number) => void } = $props();

  function paint(colour: string): string {
    if (!colour) return "var(--accent-kit)";
    try {
      return shellPaint(colour);
    } catch {
      return "var(--accent-kit)";
    }
  }
</script>

{#if people.length > 0}
  <div class="who" role="group" aria-label={m.jukebox_page_who()}>
    <span class="label">{m.jukebox_page_who()}</span>
    {#each people as person (person.id)}
      <button
        type="button"
        aria-pressed={person.id === chosen}
        style={`--person:${paint(person.colour)}`}
        onclick={() => onchoose(person.id)}
      >
        <span class="dot" aria-hidden="true">{[...person.name][0] ?? ""}</span>{person.name}
      </button>
    {/each}
  </div>
{/if}

<style>
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
  }
  .label {
    font-weight: 600;
    font-size: 0.95rem;
    margin-inline-end: 0.25rem;
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    min-height: var(--hit-target);
    padding: 0.25rem 0.9rem 0.25rem 0.3rem;
    border: 2px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.95rem;
    font-weight: 600;
    cursor: pointer;
    touch-action: manipulation;
  }
  .dot {
    display: grid;
    place-items: center;
    width: 2rem;
    height: 2rem;
    border-radius: 50%;
    background: var(--person);
    color: var(--text-on-accent);
    font-weight: 700;
  }
  button[aria-pressed="true"] {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 14%, var(--bg-surface));
  }
  button:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  @media (max-width: 40rem) {
    .who {
      flex-wrap: nowrap;
      gap: 0.3rem;
    }
    .label {
      display: none;
    }
    button {
      flex: 1 1 0;
      min-width: 0;
      padding-inline-end: 0.5rem;
      font-size: 0.85rem;
      overflow: hidden;
      white-space: nowrap;
      text-overflow: ellipsis;
    }
    .dot {
      flex: none;
      width: 1.7rem;
      height: 1.7rem;
    }
  }
</style>
