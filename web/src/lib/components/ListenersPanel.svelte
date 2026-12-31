<script lang="ts">
  import { onMount } from "svelte";
  // The household's listener profiles: the people who use the players. Their favourite
  // cards are marked in the Library; this panel names them and links their players.
  import type { Listener, ListenerOverview, PlayerPreference } from "../api/types.gen";
  import { deleteListener, getListeners } from "../listeners";
  import { getPlayerPreferences } from "../player-preferences";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import ListenerForm from "./ListenerForm.svelte";

  let { available, expanded = false }: { available: boolean; expanded?: boolean } = $props();
  let open = $state(false);
  // A Settings page that holds only a few panels opens them; the toggle then loads them.
  onMount(() => {
    if (expanded) open = true;
  });
  let overview = $state<ListenerOverview | null>(null);
  let players = $state<PlayerPreference[]>([]);
  let busy = $state(false),
    failed = $state(false),
    saved = $state(false),
    conflicted = $state(false);
  // editing: null closed, 0 adding, otherwise the listener's id.
  let editing = $state<number | null>(null);
  let confirming = $state<number | null>(null);
  let confirmTimer: ReturnType<typeof setTimeout> | undefined;

  async function load() {
    busy = true;
    failed = false;
    try {
      const [next, preferences] = await Promise.all([getListeners(), getPlayerPreferences()]);
      overview = next;
      players = preferences.players;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  // Someone else changed this listener: the form closes, so the panel says why.
  function conflict() {
    editing = null;
    conflicted = true;
    void load();
  }

  function begin(id: number) {
    editing = id;
    saved = false;
    conflicted = false;
  }

  function favourites(listener: Listener): number {
    return overview?.cards.filter((card) => card.listeners.includes(listener.id)).length ?? 0;
  }

  function stored(listener: Listener) {
    if (!overview) return;
    const others = overview.listeners.filter((item) => item.id !== listener.id);
    overview = { ...overview, listeners: [...others, listener].sort((a, b) => a.id - b.id) };
    editing = null;
    saved = true;
  }

  // Delete asks for a second tap on the same button within five seconds; no dialog.
  async function remove(listener: Listener) {
    if (confirming !== listener.id) {
      confirming = listener.id;
      clearTimeout(confirmTimer);
      confirmTimer = setTimeout(() => {
        confirming = null;
      }, 5000);
      return;
    }
    clearTimeout(confirmTimer);
    confirming = null;
    busy = true;
    failed = false;
    try {
      await deleteListener(listener.id);
      await load();
    } catch {
      failed = true;
      busy = false;
    }
  }
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (available && event.currentTarget.open && !overview && !busy) void load();
  }}
  class="rounded-xl border border-border bg-surface px-4"
>
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">
    {m.listeners_heading()}
  </summary>
  {#if open && !available}<p class="mb-4 text-sm text-muted">{m.settings_connect_players()}</p>
  {:else if open}
    <div class="listeners">
      <p class="hint">{m.listeners_help()}</p>
      {#if !overview && busy}<p role="status">{m.listeners_loading()}</p>{/if}
      {#if failed}<p role="alert">{m.listeners_failed()}</p>
        <Button variant="quiet" label={m.listeners_retry()} onclick={() => void load()} />{/if}
      {#if overview}
        {#if overview.listeners.length === 0 && editing === null}<p class="hint">
            {m.listeners_empty()}
          </p>{/if}
        <ul>
          {#each overview.listeners as listener (listener.id)}
            <li>
              {#if editing === listener.id}
                <ListenerForm
                  {listener}
                  {players}
                  onsaved={stored}
                  oncancel={() => (editing = null)}
                  onconflict={conflict}
                />
              {:else}
                <span
                  class="dot"
                  class:plain={!listener.colour}
                  style:background={listener.colour ? shellPaint(listener.colour) : undefined}
                ></span>
                <span class="who">
                  <strong>{listener.name}</strong><small>
                    {m.listeners_summary({
                      favourites: String(favourites(listener)),
                      players: String(listener.players.length),
                    })}
                  </small>
                </span>
                <Button
                  variant="quiet"
                  label={m.listeners_edit({ name: listener.name })}
                  disabled={busy || editing !== null}
                  onclick={() => begin(listener.id)}
                />
                <Button
                  variant="quiet"
                  label={confirming === listener.id
                    ? m.listeners_delete_confirm({ name: listener.name })
                    : m.listeners_delete({ name: listener.name })}
                  disabled={busy || editing !== null}
                  onclick={() => void remove(listener)}
                />
              {/if}
            </li>
          {/each}
        </ul>
        {#if editing === 0}
          <ListenerForm
            listener={null}
            {players}
            onsaved={stored}
            oncancel={() => (editing = null)}
            onconflict={conflict}
          />
        {:else if editing === null}
          {#if overview.listeners.length < overview.max_profiles}<Button
              icon="plus"
              label={m.listeners_add()}
              disabled={busy}
              onclick={() => begin(0)}
            />
          {:else}<p class="hint">
              {m.listeners_limit({ count: String(overview.max_profiles) })}
            </p>{/if}
        {/if}
        {#if saved}<p role="status">{m.listeners_saved()}</p>{/if}
        {#if conflicted}<p role="alert">{m.listeners_error_listener_changed()}</p>{/if}
      {/if}
    </div>
  {/if}
</details>

<style>
  .listeners {
    display: grid;
    gap: 0.75rem;
    margin-bottom: 1rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  ul {
    display: grid;
    gap: 0.5rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  li > :global(.listener-form) {
    flex: 1 1 100%;
  }
  .who {
    flex: 1 1 10rem;
    display: grid;
    min-width: 0;
  }
  .who small {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .dot {
    width: 1.1rem;
    height: 1.1rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
    flex: none;
  }
  .dot.plain {
    background: var(--bg-surface-raised);
  }
</style>
