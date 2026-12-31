<script lang="ts">
  // Adds or edits one alert channel. A saved address and token are never shown back:
  // leaving them blank keeps them, and a new address replaces the token. A phone's
  // Web Push channel has no address to edit: only its name, alerts and on/off.
  import { untrack } from "svelte";
  import type { Channel } from "../api/types.gen";
  import {
    CHANNEL_KINDS,
    EVENTS,
    NotificationError,
    STARTING_EVENTS,
    createChannel,
    deleteChannel,
    updateChannel,
    type ChannelKind,
  } from "../notifications";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    channel,
    onsaved,
    ondeleted,
    oncancel,
  }: {
    channel: Channel | null;
    onsaved: (channel: Channel) => void;
    ondeleted: (id: number) => void;
    oncancel: () => void;
  } = $props();
  const initial = untrack(() => channel);
  let kind = $state<string>(initial?.kind ?? "ntfy");
  let name = $state(initial?.name ?? "");
  let url = $state("");
  let token = $state("");
  let clearToken = $state(false);
  let enabled = $state(initial?.enabled ?? true);
  let events = $state<string[]>(initial ? [...initial.events] : [...STARTING_EVENTS]);
  let busy = $state(false),
    error = $state(""),
    confirmDelete = $state(false);
  const push = initial?.kind === "webpush";

  const kindLabels: Record<ChannelKind, () => string> = {
    ntfy: m.notify_kind_ntfy,
    webhook: m.notify_kind_webhook,
    apprise: m.notify_kind_apprise,
  };
  const kindHelp: Record<ChannelKind, () => string> = {
    ntfy: m.notify_kind_help_ntfy,
    webhook: m.notify_kind_help_webhook,
    apprise: m.notify_kind_help_apprise,
  };
  const eventLabels: Record<string, () => string> = {
    battery_level: m.notify_event_battery_level,
    battery_evening: m.notify_event_battery_evening,
    battery_morning: m.notify_event_battery_morning,
    system: m.notify_event_system,
    routine_stream: m.notify_event_routine_stream,
    review_ready: m.notify_event_review_ready,
  };
  const errors: Record<string, () => string> = {
    invalid_notification: m.notify_error_invalid,
    notification_channel_changed: m.notify_error_changed,
    too_many_notification_channels: m.notify_error_too_many,
  };

  function toggle(event: string, on: boolean) {
    events = on
      ? EVENTS.filter((item) => item === event || events.includes(item))
      : events.filter((item) => item !== event);
  }

  async function save(submit: SubmitEvent) {
    submit.preventDefault();
    if (busy) return;
    busy = true;
    error = "";
    const input = {
      kind,
      name,
      enabled,
      events,
      url: push ? "" : url.trim(),
      token: push ? "" : token,
      clear_token: !push && clearToken,
      keys: null,
      revision: initial?.revision ?? 0,
    };
    try {
      onsaved(initial ? await updateChannel(initial.id, input) : await createChannel(input));
    } catch (failure) {
      error = failure instanceof NotificationError ? failure.code : "save";
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!initial || busy) return;
    if (!confirmDelete) {
      confirmDelete = true;
      return;
    }
    busy = true;
    error = "";
    try {
      await deleteChannel(initial.id);
      ondeleted(initial.id);
    } catch {
      error = "save";
      confirmDelete = false;
    } finally {
      busy = false;
    }
  }
</script>

<form class="editor" onsubmit={save}>
  <h4>{initial ? m.notify_editor_edit() : m.notify_editor_new()}</h4>
  <fieldset disabled={busy}>
    <legend class="sr-only">{initial ? m.notify_editor_edit() : m.notify_editor_new()}</legend>
    {#if push}<p class="hint">{m.push_kind()} · {initial?.host}</p>
    {:else}
      <label>
        {m.notify_field_kind()}
        <select bind:value={kind} disabled={initial !== null}>
          {#each CHANNEL_KINDS as option (option)}<option value={option}>
              {kindLabels[option]()}
            </option>{/each}
        </select>
      </label>
    {/if}
    <label>
      {m.notify_field_name()}<input bind:value={name} required maxlength="60" autocomplete="off" />
    </label>
    {#if !push}
      <label>
        {m.notify_field_url()}
        <input
          type="url"
          bind:value={url}
          required={initial === null}
          maxlength="2048"
          autocomplete="off"
          spellcheck="false"
          inputmode="url"
        />
      </label>
      <p class="hint">{kindHelp[kind as ChannelKind]()}</p>
      {#if initial}<p class="hint">
          {m.notify_field_url_saved({ host: initial.host })}{initial.has_token
            ? ` ${m.notify_url_token_note()}`
            : ""}
        </p>{/if}
      <label>
        {m.notify_field_token()}
        <input
          type="password"
          bind:value={token}
          maxlength="512"
          autocomplete="new-password"
          disabled={clearToken}
        />
      </label>
      {#if initial?.has_token && !clearToken}<p class="hint">{m.notify_field_token_saved()}</p>{/if}
      {#if initial?.has_token}<label class="check">
          <input type="checkbox" bind:checked={clearToken} />
          {m.notify_field_clear_token()}
        </label>{/if}
    {/if}
    <fieldset class="events">
      <legend>{m.notify_field_events()}</legend>
      {#each EVENTS as event (event)}
        <label class="check">
          <input
            type="checkbox"
            checked={events.includes(event)}
            onchange={(change) => toggle(event, change.currentTarget.checked)}
          />
          {eventLabels[event]?.()}
        </label>
      {/each}
    </fieldset>
    <label class="check">
      <input type="checkbox" bind:checked={enabled} />
      {m.notify_field_enabled()}
    </label>
    <p class="hint">{push ? m.push_delete_note() : m.notify_secret_note()}</p>
  </fieldset>
  {#if error}<p role="alert">{(errors[error] ?? m.notify_error_save)()}</p>{/if}
  <div class="actions">
    <Button type="submit" variant="primary" label={m.notify_save()} pending={busy} />
    <Button label={m.notify_cancel()} variant="quiet" onclick={oncancel} disabled={busy} />
    {#if initial}<Button
        label={confirmDelete ? m.notify_delete_confirm() : m.notify_delete()}
        variant="danger"
        onclick={() => void remove()}
        disabled={busy}
      />{/if}
  </div>
</form>

<style>
  .editor {
    display: grid;
    gap: 0.75rem;
    padding: 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  h4 {
    font-weight: 650;
  }
  fieldset {
    display: grid;
    gap: 0.6rem;
    min-width: 0;
    border: 0;
    padding: 0;
    margin: 0;
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
    min-width: 0;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  .events legend {
    font-size: 0.875rem;
    font-weight: 600;
    padding: 0;
  }
  input:not([type="checkbox"]),
  select {
    min-height: var(--hit-target);
    width: 100%;
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.6rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
