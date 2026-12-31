<script lang="ts">
  import { onMount } from "svelte";
  // API keys: what a speaker bridge, Home Assistant, a script or a jukebox screen uses to
  // reach the players without the Yoto sign-in, limited to what is chosen here. Each key
  // stays viewable here, with when and from where it was last used.
  import type {
    Key,
    KeyLink,
    KeyList,
    LibraryCard,
    Listener,
    PlayerPreference,
  } from "../api/types.gen";
  import {
    deleteKey,
    getKeys,
    isJukebox,
    jukeboxPage,
    keyInput,
    rotateKey,
    updateKey,
    type Preset,
  } from "../api-keys";
  import { getLibrary } from "../library";
  import { getListeners } from "../listeners";
  import { getPlayerPreferences } from "../player-preferences";
  import { getLocale } from "../paraglide/runtime.js";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CommandLog from "./CommandLog.svelte";
  import KeySecret from "./KeySecret.svelte";
  import KeyForm from "./KeyForm.svelte";
  import { presetLabels } from "./key-labels";

  let { available }: { available: boolean } = $props();
  let list = $state<KeyList | null>(null);
  let players = $state<PlayerPreference[]>([]);
  let library = $state<LibraryCard[]>([]);
  let people = $state<Listener[]>([]);
  let busy = $state(false),
    failed = $state(false),
    conflicted = $state(false);
  // editing: null closed, 0 adding, otherwise the key's id.
  let editing = $state<number | null>(null);
  // The key whose secret is open, as after it is made or given a new one.
  let showing = $state<number | null>(null);
  let logged = $state<number | null>(null);
  let confirming = $state("");
  let confirmTimer: ReturnType<typeof setTimeout> | undefined;
  const when = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  });

  onMount(() => {
    if (available) void load();
  });

  async function load() {
    busy = true;
    failed = false;
    try {
      const [next, preferences, cards, profiles] = await Promise.all([
        getKeys(),
        getPlayerPreferences(),
        getLibrary(),
        getListeners().catch(() => null),
      ]);
      list = next;
      players = preferences.players;
      library = cards.cards;
      people = profiles?.listeners ?? [];
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  function conflict() {
    editing = null;
    conflicted = true;
    void load();
  }
  function begin(id: number) {
    editing = id;
    showing = null;
    logged = null;
    conflicted = false;
  }

  function stored(saved: Key) {
    if (!list) return;
    list = { ...list, keys: list.keys.map((item) => (item.id === saved.id ? saved : item)) };
    editing = null;
  }

  function created(made: KeyLink) {
    if (list) list = { ...list, keys: [...list.keys, made.key] };
    editing = null;
    showing = made.key.id;
  }

  function summary(j: Key): string {
    const who = j.all_players ? m.keys_players_all() : j.players.map(playerName).join(", ");
    const what = j.all_cards
      ? m.keys_cards_all()
      : m.keys_summary_cards({ count: String(j.cards.length) });
    const used = !j.last_used_at
      ? m.keys_never_used()
      : j.last_used_ip
        ? m.keys_last_used_from({ when: when.format(j.last_used_at), ip: j.last_used_ip })
        : m.keys_last_used({ when: when.format(j.last_used_at) });
    return `${presetLabels[j.preset as Preset]()} · ${who} · ${what} · ${used}`;
  }

  // Delete and New key ask for a second tap on the same button within five seconds.
  function confirmed(key: string): boolean {
    if (confirming === key) {
      clearTimeout(confirmTimer);
      confirming = "";
      return true;
    }
    confirming = key;
    clearTimeout(confirmTimer);
    confirmTimer = setTimeout(() => {
      confirming = "";
    }, 5000);
    return false;
  }

  async function act(work: () => Promise<void>) {
    busy = true;
    failed = false;
    try {
      await work();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  const remove = (j: Key) => {
    if (confirmed(`delete-${j.id}`))
      void act(async () => {
        await deleteKey(j.id);
        showing = null;
        editing = null;
        await load();
      });
  };
  const rotate = (j: Key) => {
    if (confirmed(`rotate-${j.id}`))
      void act(async () => {
        const made = await rotateKey(j.id);
        stored(made.key);
        showing = j.id;
      });
  };
  const pause = (j: Key) =>
    void act(async () => {
      stored(await updateKey(j.id, { ...keyInput(j), paused: !j.paused }));
    });
  const toggleKey = (j: Key) => {
    showing = showing === j.id ? null : j.id;
  };
  const toggleLog = (j: Key) => {
    logged = logged === j.id ? null : j.id;
  };
  const playerName = (id: string) => {
    const p = players.find((item) => item.id === id);
    return p ? p.alias || p.name : id;
  };
  const cardTitle = (id: string) => library.find((card) => card.id === id)?.title ?? id;
  const expired = (j: Key) => j.expires_at > 0 && j.expires_at <= Date.now();
</script>

<section class="keys" aria-labelledby="settings-heading">
  <p class="hint">{m.keys_help()}</p>
  <a class="open" href="/docs/api.html" target="_blank" rel="noreferrer noopener">
    {m.keys_api_reference()}
  </a>
  {#if !available}<p class="hint">{m.settings_connect_players()}</p>
  {:else}
    {#if !list && busy}<p role="status">{m.keys_loading()}</p>{/if}
    {#if failed}<p role="alert">{m.keys_failed()}</p>
      <Button variant="quiet" label={m.keys_retry()} onclick={() => void load()} />{/if}
    {#if list}
      {#if list.keys.length === 0 && editing === null}<p class="hint">{m.keys_empty()}</p>{/if}
      <ul>
        {#each list.keys as j (j.id)}
          <li>
            {#if editing === j.id}
              <KeyForm
                key={j}
                {list}
                {players}
                {library}
                {people}
                onsaved={stored}
                oncreated={created}
                oncancel={() => (editing = null)}
                onconflict={conflict}
              />
              <div class="buttons">
                <Button
                  variant="quiet"
                  label={confirming === `rotate-${j.id}`
                    ? m.keys_rotate_confirm()
                    : m.keys_rotate()}
                  disabled={busy}
                  onclick={() => rotate(j)}
                />
                <Button
                  variant="danger"
                  label={confirming === `delete-${j.id}`
                    ? m.keys_delete_confirm({ name: j.name })
                    : m.keys_delete({ name: j.name })}
                  disabled={busy}
                  onclick={() => remove(j)}
                />
              </div>
            {:else}
              <span class="what">
                <strong>{j.name}</strong>
                {#if j.paused}<span class="badge">{m.keys_paused_badge()}</span>{/if}
                {#if expired(j)}<span class="badge">{m.keys_expired_badge()}</span>{/if}
                <small>{summary(j)}</small>
              </span>
              <div class="buttons">
                <Button
                  variant="quiet"
                  label={m.keys_edit({ name: j.name })}
                  disabled={busy || editing !== null}
                  onclick={() => begin(j.id)}
                />
                <Button
                  variant="quiet"
                  label={j.paused ? m.keys_resume() : m.keys_pause()}
                  disabled={busy || editing !== null}
                  onclick={() => pause(j)}
                />
                <Button
                  variant="quiet"
                  label={m.keys_commands()}
                  pressed={logged === j.id}
                  disabled={busy || editing !== null}
                  onclick={() => toggleLog(j)}
                />
                <Button
                  variant="quiet"
                  label={isJukebox(j) ? m.jukebox_key_show() : m.keys_key_show()}
                  pressed={showing === j.id}
                  disabled={busy || editing !== null}
                  onclick={() => toggleKey(j)}
                />
                {#if j.secret && isJukebox(j)}<a
                    class="open"
                    href={jukeboxPage(j.secret)}
                    target="_blank"
                    rel="noreferrer noopener"
                  >
                    {m.jukebox_open_page()}
                  </a>{/if}
              </div>
              {#if showing === j.id}
                {#if j.secret}<KeySecret apiKey={j} onclose={() => (showing = null)} />
                {:else}<p class="hint">{m.keys_key_missing()}</p>{/if}
              {/if}
              {#if logged === j.id}<CommandLog
                  filter={{ kind: isJukebox(j) ? "jukebox" : "key", source: j.id }}
                  {cardTitle}
                  compact
                />{/if}
            {/if}
          </li>
        {/each}
      </ul>
      {#if editing === 0}
        <KeyForm
          key={null}
          {list}
          {players}
          {library}
          {people}
          onsaved={stored}
          oncreated={created}
          oncancel={() => (editing = null)}
          onconflict={conflict}
        />
      {:else if editing === null}
        {#if list.keys.length < list.max_keys}<Button
            icon="plus"
            label={m.keys_add()}
            disabled={busy}
            onclick={() => begin(0)}
          />
        {:else}<p class="hint">{m.keys_limit({ count: String(list.max_keys) })}</p>{/if}
      {/if}
      {#if conflicted}<p role="alert">{m.keys_error_changed()}</p>{/if}
      <p class="hint">{m.keys_lan_note()}</p>
    {/if}
  {/if}
</section>

<style>
  .keys {
    display: grid;
    gap: 0.75rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  ul {
    display: grid;
    gap: 0.75rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  ul > li {
    display: grid;
    gap: 0.4rem;
  }
  .what {
    display: grid;
    min-width: 0;
  }
  .what small {
    color: var(--text-secondary);
    font-size: 0.8rem;
    overflow-wrap: anywhere;
  }
  .badge {
    justify-self: start;
    font-size: 0.75rem;
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem;
  }
  .open {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    padding: 0 0.75rem;
    color: var(--accent-kit);
    font-weight: 600;
  }
</style>
