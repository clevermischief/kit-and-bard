<script lang="ts">
  // Connects one home service: its address, the key it issued and an optional name.
  // The server asks the service what it is before it saves anything. The key is sent once
  // and never shown again, here or anywhere.
  import type { ServiceConnection } from "../api/types.gen";
  import { connectService, ServiceError } from "../connected-services";
  import { m } from "../paraglide/messages.js";
  import { connectError } from "../service-labels";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let {
    max,
    onsaved,
    oncancel,
  }: { max: number; onsaved: (connection: ServiceConnection) => void; oncancel: () => void } =
    $props();
  let address = $state(""),
    key = $state(""),
    name = $state("");
  let busy = $state(false),
    error = $state("");
  const id = $props.id();

  async function save(submit: SubmitEvent) {
    submit.preventDefault();
    if (busy) return;
    busy = true;
    error = "";
    try {
      const saved = await connectService({
        address: address.trim(),
        key: key.trim(),
        name: name.trim(),
      });
      key = "";
      onsaved(saved);
    } catch (failure) {
      error = connectError(failure instanceof ServiceError ? failure.code : "", max);
    } finally {
      busy = false;
    }
  }
</script>

<form class="editor" onsubmit={save} aria-labelledby={id + "-title"}>
  <h4 id={id + "-title"}>{m.services_add()}</h4>
  <fieldset disabled={busy}>
    <legend class="sr-only">{m.services_add()}</legend>
    <label>
      {m.services_field_address()}
      <input
        type="url"
        bind:value={address}
        required
        maxlength="512"
        autocomplete="off"
        spellcheck="false"
        inputmode="url"
        placeholder="http://"
      />
    </label>
    <p class="hint">{m.services_field_address_help()}</p>
    <label>
      {m.services_field_key()}
      <input
        type="password"
        bind:value={key}
        required
        maxlength="512"
        autocomplete="new-password"
        spellcheck="false"
      />
    </label>
    <p class="hint">{m.services_field_key_help()}</p>
    <label>
      {m.services_field_name()}<input bind:value={name} maxlength="60" autocomplete="off" />
    </label>
    <p class="hint">{m.services_field_name_help()}</p>
  </fieldset>
  {#if error}<Notice tone="error">{error}</Notice>{/if}
  <div class="actions">
    <Button type="submit" variant="primary" label={m.services_connect()} pending={busy} />
    <Button label={m.services_cancel()} variant="quiet" onclick={oncancel} disabled={busy} />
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
  input {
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
