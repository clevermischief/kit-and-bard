<script lang="ts">
  // A stream chapter: its address, checked by the server as a player would fetch it
  // a moment after typing stops, and Listen to hear it on this device. How long a stream plays
  // is the player's choice, so the card carries no length.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { streamSummary } from "../streams";
  import Icon from "./Icon.svelte";

  let { session, row }: { session: BuilderSession; row: Row } = $props();
  let listening = $state(false),
    listenFailed = $state(false);
  const check = $derived(row.check);
  const tone = $derived(
    !check ? "" : check.status === "up" ? "ok" : check.status === "down" ? "error" : "warn",
  );
  const id = $props.id();

  function changed() {
    listening = false;
    listenFailed = false;
    session.streamChanged(row.key);
  }
</script>

{#if row.item.stream}
  <div class="stream">
    <label class="field" for={id}>{m.builder_stream_url()}</label>
    <input
      {id}
      type="url"
      inputmode="url"
      bind:value={row.item.stream.url}
      oninput={changed}
      maxlength="2048"
      autocomplete="off"
      placeholder="https://"
    />
    <div class="status">
      {#if row.checking}<p class="pill" role="status">
          <Icon name="stream" />{m.stream_checking()}
        </p>
      {:else if check}
        <p class="pill {tone}" role="status">
          {#if check.status === "up"}<Icon name="check" />{:else}<Icon name="stream" />{/if}
          {streamSummary(check)}{#if check.playlist}
            · {m.stream_playlist()}{/if}
        </p>
      {/if}
      {#if row.item.stream.url.trim()}
        <button
          type="button"
          class="quiet"
          disabled={row.checking}
          onclick={() => void session.checkStream(row.key, true)}
        >
          {m.stream_check_again()}
        </button>
      {/if}
      {#if check?.listen_url && !listening}
        <button
          type="button"
          class="quiet"
          onclick={() => {
            listening = true;
            listenFailed = false;
          }}
        >
          <Icon name="play" />{m.stream_listen()}
        </button>
      {:else if listening}
        <button type="button" class="quiet" onclick={() => (listening = false)}>
          {m.stream_listen_stop()}
        </button>
      {/if}
    </div>
    {#if check?.home_network}<p class="note">{m.stream_home_network()}</p>{/if}
    {#if listening && check?.listen_url}
      {#if check.inline}
        <audio
          controls
          autoplay
          preload="none"
          src={check.listen_url}
          onerror={() => (listenFailed = true)}
        ></audio>
      {:else}
        <a class="open" href={check.listen_url} target="_blank" rel="noopener noreferrer">
          {m.stream_listen_open()}
        </a>
      {/if}
      <p class="note">{m.stream_listen_note()}</p>
    {/if}
    {#if listenFailed}<p class="note error">{m.stream_listen_failed()}</p>{/if}
    <p class="note">{m.builder_stream_hint()}</p>
  </div>
{/if}

<style>
  .stream {
    display: grid;
    gap: 0.35rem;
  }
  .field {
    font-size: 0.85rem;
    font-weight: 600;
  }
  input {
    min-height: var(--hit-target);
    width: 100%;
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.8rem;
  }
  .pill {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
    padding: 0.2rem 0.55rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
  }
  .pill.ok {
    border-color: var(--status-ok);
    color: var(--status-ok);
  }
  .pill.warn {
    border-color: var(--status-warn);
  }
  .pill.error {
    border-color: var(--status-error);
    color: var(--status-error);
  }
  .quiet,
  .open {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    min-height: 2.25rem;
    padding: 0.3rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.8rem;
  }
  .open {
    justify-self: start;
    color: var(--accent-kit);
    text-decoration: underline;
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .note.error {
    color: var(--status-error);
  }
  audio {
    width: 100%;
    max-width: 28rem;
  }
</style>
