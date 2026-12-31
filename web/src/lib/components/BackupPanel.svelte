<script lang="ts">
  import { onMount } from "svelte";
  // Backup download. Nothing is built until the parent asks; the built file is
  // fetched once, and the page shows its SHA-256 so the download can be checked.
  import type { Offer, Ready } from "../api/types.gen";
  import {
    BackupError,
    backupURL,
    buildBackup,
    confirmMark,
    formatSize,
    getBackupOffer,
    passwordLength,
    passwordMark,
  } from "../backup";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import BackupReady from "./BackupReady.svelte";

  let { expanded = false }: { expanded?: boolean } = $props();
  const id = $props.id();
  let open = $state(false);
  // A Settings page that holds only a few panels opens them; the toggle then loads them.
  onMount(() => {
    if (expanded) open = true;
  });
  let offer = $state<Offer | null>(null);
  let encrypted = $state(false),
    hideNames = $state(true),
    show = $state(false);
  let password = $state(""),
    confirm = $state(""),
    name = $state("");
  let busy = $state(false),
    error = $state("");
  let ready = $state<Ready | null>(null);
  let length = $derived(passwordLength(password));
  let firstMark = $derived(
    offer ? passwordMark(password, offer.min_password, offer.max_password) : "",
  );
  let secondMark = $derived(confirmMark(password, confirm));
  let canBuild = $derived(
    offer !== null &&
      name.trim() !== "" &&
      (!encrypted ||
        (length >= offer.min_password && length <= offer.max_password && password === confirm)),
  );

  async function load() {
    busy = true;
    error = "";
    try {
      offer = await getBackupOffer();
      encrypted = offer.encryption;
      name = offer.default_name;
    } catch {
      error = "backup_unavailable";
    } finally {
      busy = false;
    }
  }

  async function build(event: SubmitEvent) {
    event.preventDefault();
    if (!canBuild || busy) return;
    busy = true;
    error = "";
    ready = null;
    try {
      ready = await buildBackup({
        encrypted,
        password: encrypted ? password : "",
        hide_names: hideNames,
        file_name: name,
      });
      password = "";
      confirm = "";
    } catch (failure) {
      error = failure instanceof BackupError ? failure.code : "backup_unavailable";
    } finally {
      busy = false;
    }
  }

  const errors: Record<string, () => string> = {
    password_too_short: m.backup_error_short,
    password_too_long: m.backup_error_long,
    password_characters: m.backup_error_characters,
    password_common: m.backup_error_common,
    password_repetitive: m.backup_error_repetitive,
    password_sequential: m.backup_error_sequential,
    password_context: m.backup_error_context,
    invalid_file_name: m.backup_error_name,
    backup_encryption_unavailable: m.backup_error_no_7zip,
    backup_media_unavailable: m.backup_error_media,
  };
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (event.currentTarget.open && !offer && !busy) void load();
  }}
  class="rounded-xl border border-border bg-surface px-4"
>
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">{m.backup_heading()}</summary>
  {#if open}
    <form
      class="backup"
      onsubmit={build}
      oninput={() => {
        error = "";
      }}
    >
      <p class="hint">{m.backup_help()}</p>
      {#if offer}
        <p class="hint">
          {offer.studio_media ? m.backup_media_included() : m.backup_media_excluded()}
        </p>
        <fieldset class="kinds">
          <legend>{m.backup_kind()}</legend>
          <label class="kind">
            <input
              type="radio"
              name="kind"
              checked={!encrypted}
              onchange={() => {
                encrypted = false;
                ready = null;
              }}
            />
            <span><strong>{m.backup_plain()}</strong><small>{m.backup_plain_help()}</small></span>
          </label>
          <label class="kind">
            <input
              type="radio"
              name="kind"
              checked={encrypted}
              disabled={!offer.encryption}
              onchange={() => {
                encrypted = true;
                ready = null;
              }}
            />
            <span>
              <strong>{m.backup_encrypted()}</strong><small>
                {offer.encryption ? m.backup_encrypted_help() : m.backup_error_no_7zip()}
              </small>
            </span>
          </label>
        </fieldset>
        {#if encrypted}
          <div class="password">
            <label>
              {m.backup_password()}<input
                class={firstMark}
                aria-invalid={firstMark === "wrong" || undefined}
                type={show ? "text" : "password"}
                autocomplete="new-password"
                spellcheck="false"
                bind:value={password}
                maxlength={offer.max_password * 4}
              />
            </label>
            <label>
              {m.backup_password_confirm()}<input
                class={secondMark}
                aria-invalid={secondMark === "wrong" || undefined}
                type={show ? "text" : "password"}
                autocomplete="new-password"
                spellcheck="false"
                bind:value={confirm}
              />
            </label>
            <label class="check">
              <input type="checkbox" bind:checked={show} />
              {m.backup_password_show()}
            </label>
            <p class="hint" aria-live="polite">
              {m.backup_password_count({
                count: length,
                min: offer.min_password,
              })}{#if secondMark === "wrong"}
                · {m.backup_password_mismatch()}{/if}
            </p>
            <p class="hint">
              {m.backup_password_rules({ min: offer.min_password, max: offer.max_password })}
            </p>
            <label class="check">
              <input type="checkbox" bind:checked={hideNames} />
              {m.backup_hide_names()}
            </label>
            <p class="warn">{m.backup_password_warning()}</p>
          </div>
        {/if}
        <div class="name">
          <label for={id + "-name"}>{m.backup_file_name()}</label>
          <span class="name-row">
            <input id={id + "-name"} type="text" bind:value={name} maxlength="120" /><span
              aria-hidden="true"
            >
              {encrypted ? ".7z" : ".zip"}
            </span>
          </span>
        </div>
        <div class="actions">
          <Button
            type="submit"
            variant="primary"
            label={m.backup_build()}
            pending={busy}
            disabled={!canBuild}
          />
        </div>
      {:else if busy}<p role="status">{m.backup_loading()}</p>{/if}
      {#if busy && offer}<p role="status">{m.backup_building()}</p>{/if}
      {#if error}<p role="alert">{(errors[error] ?? m.backup_error_failed)()}</p>{/if}
      {#if ready}<BackupReady {ready} href={backupURL(ready)} size={formatSize(ready.size)} />{/if}
    </form>
  {/if}
</details>

<style>
  .backup {
    display: grid;
    gap: 0.85rem;
    margin-bottom: 1rem;
  }
  .kinds {
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  .kinds legend {
    font-size: 0.875rem;
    font-weight: 600;
    margin-bottom: 0.25rem;
  }
  .kind {
    display: flex;
    gap: 0.6rem;
    align-items: flex-start;
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .kind input {
    margin-top: 0.25rem;
  }
  .kind span {
    display: grid;
    gap: 0.15rem;
  }
  .kind small {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .password {
    display: grid;
    gap: 0.6rem;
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
  input[type="text"],
  input[type="password"] {
    min-height: var(--hit-target);
    min-width: 0;
    width: 100%;
    max-width: 28rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.5rem;
    background: var(--bg-surface-raised);
    color: var(--text-primary);
  }
  input.short {
    border-color: var(--status-warn);
    background: color-mix(in srgb, var(--status-warn) 22%, var(--bg-surface-raised));
  }
  input.wrong {
    border-color: var(--status-error);
    background: color-mix(in srgb, var(--status-error) 18%, var(--bg-surface-raised));
  }
  input.good {
    border-color: var(--status-ok);
    background: color-mix(in srgb, var(--status-ok) 18%, var(--bg-surface-raised));
  }
  .name {
    display: grid;
    gap: 0.25rem;
  }
  .name-row {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    max-width: 32rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .warn {
    font-size: 0.875rem;
    font-weight: 600;
  }
  .actions {
    display: flex;
    gap: 0.75rem;
  }
</style>
