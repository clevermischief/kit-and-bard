<script lang="ts">
  // Whose favourite a card is, and the household's one star rating for it. Set by
  // adults; nothing is inferred from History. Each tap saves at once.
  import { onMount } from "svelte";
  import type { ListenerCard, ListenerOverview } from "../api/types.gen";
  import {
    cardIndex,
    emptyCard,
    getListeners,
    ListenerError,
    MAX_STARS,
    saveListenerCard,
  } from "../listeners";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    cardID,
    onsaved = () => {},
    onpending = () => {},
  }: {
    cardID: string;
    onsaved?: (card: ListenerCard) => void;
    onpending?: (pending: boolean) => void;
  } = $props();
  const id = $props.id();
  let overview = $state<ListenerOverview | null>(null);
  let saved = $state<ListenerCard | null>(null);
  let chosen = $state<number[]>([]);
  let stars = $state(0);
  let busy = $state(false),
    error = $state(""),
    confirmed = $state(false);
  let dirty = $derived(
    saved !== null &&
      (stars !== saved.stars ||
        chosen.length !== saved.listeners.length ||
        chosen.some((item) => !saved?.listeners.includes(item))),
  );
  const levels = Array.from({ length: MAX_STARS + 1 }, (_, index) => index);
  $effect(() => onpending(busy || dirty));

  async function load() {
    busy = true;
    error = "";
    try {
      overview = await getListeners();
      saved = cardIndex(overview).get(cardID) ?? emptyCard(cardID);
      chosen = [...saved.listeners];
      stars = saved.stars;
    } catch {
      error = "load";
    } finally {
      busy = false;
    }
  }

  function toggle(listener: number) {
    confirmed = false;
    chosen = chosen.includes(listener)
      ? chosen.filter((item) => item !== listener)
      : [...chosen, listener];
    void save();
  }

  async function save() {
    if (!saved || busy || !dirty) return;
    busy = true;
    error = "";
    confirmed = false;
    try {
      saved = await saveListenerCard(cardID, {
        listeners: chosen,
        stars,
        revision: saved.revision,
      });
      chosen = [...saved.listeners];
      stars = saved.stars;
      confirmed = true;
      onsaved(saved);
    } catch (failure) {
      const code = failure instanceof ListenerError ? failure.message : "";
      error =
        code === "listener_changed" ? "conflict" : code === "too_many_favourites" ? "full" : "save";
      if (error === "conflict") {
        busy = false;
        await load();
        error = "conflict";
      } else if (saved) {
        chosen = [...saved.listeners];
        stars = saved.stars;
      }
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    void load();
  });
</script>

<section class="favourites" aria-labelledby={id + "-title"}>
  <h3 id={id + "-title"}>{m.card_favourites_heading()}</h3>
  <p class="help">{m.card_favourites_help()}</p>
  {#if busy && !saved}<p role="status">{m.card_favourites_loading()}</p>{/if}
  {#if error === "load"}<p role="alert">{m.card_favourites_load_failed()}</p>
    <Button variant="quiet" label={m.library_retry()} onclick={() => void load()} />{/if}
  {#if saved && overview}
    <div class="form">
      <fieldset disabled={busy}>
        <legend>{m.card_favourite_of()}</legend>
        {#if overview.listeners.length === 0}<p class="help">
            {m.card_favourites_no_listeners()}
          </p>{/if}
        <div class="chips">
          {#each overview.listeners as listener (listener.id)}
            <button
              type="button"
              class="chip"
              aria-pressed={chosen.includes(listener.id)}
              onclick={() => toggle(listener.id)}
            >
              <span
                class="dot"
                class:plain={!listener.colour}
                style:background={listener.colour ? shellPaint(listener.colour) : undefined}
              ></span>{listener.name}
            </button>
          {/each}
        </div>
      </fieldset>
      <fieldset disabled={busy}>
        <legend>{m.card_rating()}</legend>
        <div class="stars">
          {#each levels as level (level)}
            <label
              class="star"
              class:lit={level > 0 && level <= stars}
              title={level === 0
                ? m.card_rating_none()
                : m.card_rating_stars({ count: String(level) })}
            >
              <input
                type="radio"
                name={id + "-stars"}
                value={level}
                bind:group={stars}
                onchange={() => {
                  confirmed = false;
                  void save();
                }}
                aria-label={level === 0
                  ? m.card_rating_none()
                  : m.card_rating_stars({ count: String(level) })}
              />
              <span aria-hidden="true">{level === 0 ? "∅" : level <= stars ? "★" : "☆"}</span>
            </label>
          {/each}
        </div>
      </fieldset>
    </div>
    {#if error === "conflict"}<p role="alert">{m.card_favourites_conflict()}</p>
    {:else if error === "full"}<p role="alert">{m.card_favourites_full()}</p>
    {:else if error === "save"}<p role="alert">{m.card_favourites_failed()}</p>{/if}
    <p class="help" role="status">
      {busy ? m.card_favourites_saving() : confirmed ? m.card_favourites_saved() : ""}
    </p>
  {/if}
</section>

<style>
  .favourites {
    margin-block: 1.2rem;
    padding: 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  h3 {
    font-size: 1.1rem;
    font-weight: 650;
    margin-bottom: 0.4rem;
  }
  .help {
    font-size: 0.8rem;
    color: var(--text-secondary);
    margin-block: 0.4rem;
  }
  .form {
    display: grid;
    gap: 0.75rem;
  }
  fieldset {
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }
  legend {
    font-size: 0.9rem;
    margin-bottom: 0.4rem;
  }
  .chips,
  .stars {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    padding: 0.3rem 0.8rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .chip[aria-pressed="true"] {
    border-color: var(--accent-kit);
    background: var(--bg-surface-raised);
    font-weight: 650;
  }
  .dot {
    width: 0.9rem;
    height: 0.9rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
  }
  .dot.plain {
    background: var(--bg-surface-raised);
  }
  .star {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: var(--hit-target);
    min-height: var(--hit-target);
    font-size: 1.4rem;
    color: var(--text-secondary);
    cursor: pointer;
    border-radius: var(--radius-sm);
  }
  .star.lit {
    color: var(--accent-kit);
  }
  .star input {
    position: absolute;
    inset: 0;
    opacity: 0;
    margin: 0;
    cursor: pointer;
  }
  .star:has(input:focus-visible) {
    outline: 3px solid var(--focus-ring);
    outline-offset: 1px;
  }
  .star:has(input:checked) {
    background: var(--bg-surface-raised);
  }
</style>
