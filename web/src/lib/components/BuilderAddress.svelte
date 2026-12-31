<script lang="ts">
  // Add audio from a web address: the browser downloads the file, or a zip of files,
  // and uploads it like a picked one. When the site does not let the browser read it, this
  // server fetches the file instead where it can; where it cannot, the address can
  // go on the card as a stream, which plays online only.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession } from "../builder-session.svelte";
  import { serverCanTry } from "../web-fetch";
  import Button from "./Button.svelte";

  let {
    session,
    fetching = false,
    onrefused,
    onfetch,
  }: {
    session: BuilderSession;
    fetching?: boolean; // the server fetches a file the browser may not read
    onrefused: (names: string[]) => void;
    onfetch?: ((address: string) => void) | undefined;
  } = $props();
  let address = $state(""),
    error = $state(""),
    progress = $state<number | null>(null);
  const id = $props.id();
  const mb = $derived(Math.floor(session.limits.card_bytes / (1 << 20)));

  async function add(event: SubmitEvent) {
    event.preventDefault();
    if (progress !== null || address.trim() === "") return;
    error = "";
    progress = 0;
    const result = await session.addAddress(address, (fraction) => (progress = fraction));
    progress = null;
    if (onfetch && serverCanTry(result.error, address, fetching)) {
      onfetch(address);
      address = "";
      return;
    }
    error = result.error;
    if (!error) {
      address = "";
      onrefused(result.refused);
    }
  }

  function asStream() {
    session.addStream(address.trim());
    address = "";
    error = "";
  }

  function message(code: string): string {
    switch (code) {
      case "address_invalid":
        return m.builder_address_invalid();
      case "address_refused":
        return m.builder_address_refused();
      case "address_too_big":
        return m.builder_address_too_big({ mb });
      case "address_not_audio":
        return m.builder_address_not_audio();
      default:
        return m.builder_address_blocked();
    }
  }
</script>

<form class="address" onsubmit={add}>
  <label for={id}>{m.builder_address_label()}</label>
  <div class="row">
    <input
      {id}
      type="url"
      inputmode="url"
      bind:value={address}
      oninput={() => (error = "")}
      placeholder="https://"
      autocomplete="off"
      maxlength="2048"
      disabled={progress !== null}
    />
    <Button
      type="submit"
      label={m.builder_address_add()}
      pending={progress !== null}
      disabled={address.trim() === ""}
    />
  </div>
  {#if fetching && onfetch && !error && progress === null}
    <p class="hint">{m.builder_address_server()}</p>
  {/if}
  {#if progress !== null}
    <p class="hint" role="status">
      <progress max="1" value={progress || undefined} aria-hidden="true"></progress>
      {m.builder_address_downloading()}
    </p>
  {/if}
  {#if error}
    <p class="error" role="alert">{message(error)}</p>
    {#if error === "address_blocked" || error === "address_refused"}
      <div>
        <Button
          variant="quiet"
          icon="stream"
          label={m.builder_address_as_stream()}
          onclick={asStream}
        />
      </div>
    {/if}
  {/if}
</form>

<style>
  .address {
    display: grid;
    gap: 0.35rem;
  }
  label {
    font-size: 0.85rem;
    font-weight: 600;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  input {
    flex: 1 1 12rem;
    min-width: 0;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .hint {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .error {
    color: var(--status-error);
    font-size: 0.85rem;
  }
  progress {
    width: 6rem;
    accent-color: var(--accent-kit);
  }
</style>
