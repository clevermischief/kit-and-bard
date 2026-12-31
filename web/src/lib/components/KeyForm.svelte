<script lang="ts">
  // Adds or edits one API key: a starting point for a new key, its name, players,
  // cards and permissions, and under More its hours, browser origins and expiry. A key that
  // opens the jukebox page also has its people and look.
  import { untrack } from "svelte";
  import type {
    Key,
    KeyLink,
    KeyList,
    LibraryCard,
    Listener,
    PlayerPreference,
  } from "../api/types.gen";
  import {
    createKey,
    KeyError,
    keyInput,
    newKey,
    parseOrigins,
    PERMISSION_GROUPS,
    PRESETS,
    updateKey,
    type Permission,
    type Preset,
  } from "../api-keys";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import KeyCardPicker from "./KeyCardPicker.svelte";
  import JukeboxPeople from "./JukeboxPeople.svelte";
  import KeySchedule from "./KeySchedule.svelte";
  import { groupLabels, permissionLabels, presetHelp, presetLabels } from "./key-labels";
  import { fromLocalInput, toLocalInput } from "./key-time";

  let {
    key,
    list,
    players,
    library,
    people,
    onsaved,
    oncreated,
    oncancel,
    onconflict,
  }: {
    key: Key | null;
    list: KeyList;
    players: PlayerPreference[];
    library: LibraryCard[];
    people: Listener[];
    onsaved: (saved: Key) => void;
    oncreated: (link: KeyLink) => void;
    oncancel: () => void;
    onconflict: () => void;
  } = $props();
  const id = $props.id();
  // The form edits a copy taken when it opens; a new key starts as a jukebox.
  const start = untrack(() => {
    const current = $state.snapshot(key);
    return current ? keyInput(current) : newKey("jukebox", list.presets);
  });
  let draft = $state(start);
  let origins = $state(start.origins.join("\n"));
  let expires = $state(toLocalInput(start.expires_at));
  let more = $state(start.schedule.length > 0 || start.origins.length > 0 || start.expires_at > 0);
  let busy = $state(false),
    error = $state("");
  const page = $derived(draft.permissions.includes("page.jukebox"));
  const errors: Record<string, () => string> = {
    invalid_key: m.keys_error_invalid,
    too_many_keys: m.keys_error_too_many,
    card_not_available: m.keys_error_card,
    origins: m.keys_error_origins,
    expires: m.keys_error_expires,
  };

  function choose(preset: Preset) {
    draft = { ...newKey(preset, list.presets), name: draft.name };
  }
  function toggle(permission: Permission, on: boolean) {
    draft.permissions = on
      ? [...draft.permissions, permission]
      : draft.permissions.filter((item) => item !== permission);
  }
  function toggleIn(values: string[], value: string, on: boolean): string[] {
    return on ? [...values, value] : values.filter((item) => item !== value);
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    const parsed = parseOrigins(origins),
      expiry = fromLocalInput(expires);
    if (parsed === null) {
      error = "origins";
      return;
    }
    if (expiry === null) {
      error = "expires";
      return;
    }
    busy = true;
    error = "";
    const input = {
      ...$state.snapshot(draft),
      name: draft.name.trim(),
      origins: parsed,
      expires_at: expiry,
    };
    try {
      if (key) onsaved(await updateKey(key.id, input));
      else oncreated(await createKey(input));
    } catch (failure) {
      if (failure instanceof KeyError && failure.message === "key_changed") {
        onconflict();
        return;
      }
      error = failure instanceof KeyError && failure.message in errors ? failure.message : "failed";
    } finally {
      busy = false;
    }
  }
</script>

<form class="key-form" onsubmit={save}>
  {#if !key}
    <fieldset>
      <legend>{m.keys_preset()}</legend>
      {#each PRESETS as preset (preset)}
        <label class="check">
          <input
            type="radio"
            name={id + "-preset"}
            checked={draft.preset === preset}
            onchange={() => choose(preset)}
          />
          <span>{presetLabels[preset]()}<small>{presetHelp[preset]()}</small></span>
        </label>
      {/each}
    </fieldset>
  {/if}
  <label>
    {m.keys_name()}<input
      bind:value={draft.name}
      required
      maxlength={list.max_name_length}
      autocomplete="off"
      placeholder={m.keys_name_example()}
    />
  </label>
  <fieldset>
    <legend>{m.keys_players()}</legend>
    <label class="check">
      <input
        type="radio"
        name={id + "-players"}
        value={true}
        bind:group={draft.all_players}
      />{m.keys_players_all()}
    </label>
    <label class="check">
      <input
        type="radio"
        name={id + "-players"}
        value={false}
        bind:group={draft.all_players}
      />{m.keys_players_chosen()}
    </label>
    {#if !draft.all_players}
      <div class="nested">
        {#each players as player (player.id)}
          <label class="check">
            <input
              type="checkbox"
              checked={draft.players.includes(player.id)}
              onchange={(event) =>
                (draft.players = toggleIn(draft.players, player.id, event.currentTarget.checked))}
            />{player.alias || player.name}
          </label>
        {/each}
      </div>
    {/if}
  </fieldset>
  <fieldset>
    <legend>{m.keys_cards()}</legend>
    <label class="check">
      <input
        type="radio"
        name={id + "-cards"}
        value={true}
        bind:group={draft.all_cards}
      />{m.keys_cards_all()}
    </label>
    <label class="check">
      <input
        type="radio"
        name={id + "-cards"}
        value={false}
        bind:group={draft.all_cards}
      />{m.keys_cards_chosen_option()}
    </label>
    {#if !draft.all_cards}<div class="nested">
        <KeyCardPicker bind:cards={draft.cards} {library} max={list.max_cards} />
      </div>{/if}
  </fieldset>
  <fieldset>
    <legend>{m.keys_permissions()}</legend>
    {#each Object.entries(PERMISSION_GROUPS) as [group, permissions] (group)}
      <p class="group">{groupLabels[group as keyof typeof groupLabels]()}</p>
      {#each permissions as permission (permission)}
        <label class="check">
          <input
            type="checkbox"
            checked={draft.permissions.includes(permission)}
            onchange={(event) => toggle(permission, event.currentTarget.checked)}
          />{permissionLabels[permission]()}
        </label>
      {/each}
    {/each}
  </fieldset>
  {#if page}<JukeboxPeople
      bind:people={draft.people}
      bind:ids={draft.people_ids}
      bind:theme={draft.theme}
      profiles={people}
      max={list.max_people}
    />{/if}
  <label class="check"><input type="checkbox" bind:checked={more} />{m.keys_more()}</label>
  {#if more}
    <KeySchedule bind:schedule={draft.schedule} max={list.max_windows} />
    <label>
      {m.keys_origins()}<textarea
        bind:value={origins}
        rows="2"
        autocomplete="off"
        spellcheck="false"
        placeholder="http://dashboard.local:8123"></textarea>
    </label>
    <p class="hint">{m.keys_origins_help()}</p>
    <label>{m.keys_expires()}<input type="datetime-local" bind:value={expires} /></label>
    <p class="hint">{m.keys_expires_help()}</p>
  {/if}
  {#if error}<p role="alert">{(errors[error] ?? m.keys_error_failed)()}</p>{/if}
  <div class="actions">
    <Button
      type="submit"
      variant="primary"
      label={key ? m.keys_save() : m.keys_create()}
      pending={busy}
    />
    <Button variant="quiet" label={m.keys_cancel()} disabled={busy} onclick={oncancel} />
  </div>
</form>

<style>
  .key-form {
    display: grid;
    gap: 0.9rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }
  input:not([type]),
  input[type="datetime-local"],
  textarea {
    min-height: var(--hit-target);
    width: 100%;
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem 0.6rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  fieldset {
    display: grid;
    gap: 0.2rem;
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }
  legend {
    font-size: 0.875rem;
    font-weight: 600;
    margin-bottom: 0.35rem;
  }
  .group {
    font-size: 0.8rem;
    color: var(--text-secondary);
    margin-top: 0.4rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  .check span {
    display: grid;
  }
  .check small {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .nested {
    padding-inline-start: 1.5rem;
    display: grid;
    gap: 0.2rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-top: -0.6rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
