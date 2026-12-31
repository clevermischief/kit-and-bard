<script lang="ts">
  // Adds or edits one listener profile: a name, an optional colour and the players they
  // use. No age, birth date or photo is asked for.
  import { untrack } from "svelte";
  import type { Listener, PlayerPreference } from "../api/types.gen";
  import { createListener, ListenerError, MAX_NAME, updateListener } from "../listeners";
  import { SHELL_COLOURS, shellLabel, shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    listener,
    players,
    onsaved,
    oncancel,
    onconflict,
  }: {
    listener: Listener | null;
    players: PlayerPreference[];
    onsaved: (saved: Listener) => void;
    oncancel: () => void;
    onconflict: () => void;
  } = $props();
  const id = $props.id();
  // The form edits a copy taken when it opens; the parent remounts it for another listener.
  const start = untrack(() => $state.snapshot(listener));
  let name = $state(start?.name ?? "");
  let colour = $state(start?.colour ?? "");
  let linked = $state<string[]>([...(start?.players ?? [])]);
  let busy = $state(false),
    error = $state("");
  const errors: Record<string, () => string> = {
    invalid_listener: m.listeners_error_invalid_listener,
    too_many_listeners: m.listeners_error_too_many_listeners,
  };

  function toggle(player: string, on: boolean) {
    linked = on ? [...linked, player] : linked.filter((item) => item !== player);
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    error = "";
    const input = { name: name.trim(), colour, players: linked, revision: start?.revision ?? 0 };
    try {
      onsaved(start ? await updateListener(start.id, input) : await createListener(input));
    } catch (failure) {
      if (failure instanceof ListenerError && failure.message === "listener_changed") {
        onconflict();
        return;
      }
      error =
        failure instanceof ListenerError && failure.message in errors ? failure.message : "failed";
    } finally {
      busy = false;
    }
  }
</script>

<form class="listener-form" onsubmit={save}>
  <label>
    {m.listeners_name()}<input bind:value={name} required maxlength={MAX_NAME} autocomplete="off" />
  </label>
  <fieldset>
    <legend>{m.listeners_colour()}</legend>
    <div class="swatches">
      <label class="swatch">
        <input type="radio" name={id + "-colour"} value="" bind:group={colour} /><span class="none">
          {m.listeners_no_colour()}
        </span>
      </label>
      {#each SHELL_COLOURS as option (option)}
        <label class="swatch" title={shellLabel(option)}>
          <input
            type="radio"
            name={id + "-colour"}
            value={option}
            bind:group={colour}
            aria-label={shellLabel(option)}
          />
          <span class="dot" style:background={shellPaint(option)}></span>
        </label>
      {/each}
    </div>
  </fieldset>
  <fieldset>
    <legend>{m.listeners_players()}</legend>
    {#if players.length === 0}<p class="hint">{m.listeners_no_players_known()}</p>{/if}
    {#each players as player (player.id)}
      <label class="check">
        <input
          type="checkbox"
          checked={linked.includes(player.id)}
          onchange={(event) => toggle(player.id, event.currentTarget.checked)}
        />{player.alias || player.name}
      </label>
    {/each}
  </fieldset>
  {#if error}<p role="alert">{(errors[error] ?? m.listeners_error_failed)()}</p>{/if}
  <div class="actions">
    <Button type="submit" variant="primary" label={m.listeners_save()} pending={busy} />
    <Button variant="quiet" label={m.listeners_cancel()} disabled={busy} onclick={oncancel} />
  </div>
</form>

<style>
  .listener-form {
    display: grid;
    gap: 0.75rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }
  input:not([type]) {
    min-height: var(--hit-target);
    width: 100%;
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.6rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  fieldset {
    display: grid;
    gap: 0.35rem;
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }
  legend {
    font-size: 0.875rem;
    margin-bottom: 0.35rem;
  }
  .swatches {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .swatch {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: var(--hit-target);
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    cursor: pointer;
  }
  .swatch input {
    position: absolute;
    opacity: 0;
    inset: 0;
    margin: 0;
    cursor: pointer;
  }
  .swatch:has(input:checked) {
    outline: 2px solid var(--accent-kit);
    outline-offset: 2px;
  }
  .swatch:has(input:focus-visible) {
    outline: 3px solid var(--focus-ring, var(--accent-kit));
    outline-offset: 2px;
  }
  .dot {
    width: 1.4rem;
    height: 1.4rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
  }
  .none {
    padding-inline: 0.75rem;
    font-size: 0.85rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
