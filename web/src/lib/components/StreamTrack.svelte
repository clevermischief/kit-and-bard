<script lang="ts">
  // A stream track's server check and the parent's Listen option. Listening plays on this
  // device straight from the stream; nothing passes through the dashboard server.
  import { onMount } from "svelte";
  import type { StreamListen, StreamStatus } from "../api/types.gen";
  import { checkStream, listenStream, streamSummary } from "../streams";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let { cardID, chapterKey, trackKey }: { cardID: string; chapterKey: string; trackKey: string } =
    $props();
  let status = $state<StreamStatus | null>(null);
  let checking = $state(false),
    failed = $state(false);
  let listen = $state<StreamListen | null>(null);
  let listenFailed = $state(false),
    opening = $state(false);
  let controller: AbortController | undefined;
  const clock = new Intl.DateTimeFormat(undefined, { timeStyle: "short" });
  const dates = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
  let tone = $derived(
    !status ? "" : status.status === "up" ? "ok" : status.status === "down" ? "error" : "warn",
  );

  async function check(fresh: boolean) {
    controller?.abort();
    const current = (controller = new AbortController());
    checking = true;
    failed = false;
    try {
      status = await checkStream(cardID, chapterKey, trackKey, fresh, current.signal);
    } catch {
      if (current === controller) failed = true;
    } finally {
      if (current === controller) checking = false;
    }
  }
  async function open() {
    opening = true;
    listenFailed = false;
    try {
      listen = await listenStream(cardID, chapterKey, trackKey);
    } catch {
      listenFailed = true;
    } finally {
      opening = false;
    }
  }
  onMount(() => {
    void check(false);
    return () => controller?.abort();
  });
</script>

<div class="stream">
  <p class="pill {tone}" role="status">
    <Icon name="stream" />
    {#if checking && !status}{m.stream_checking()}
    {:else if failed && !status}{m.stream_check_failed()}
    {:else if status}{streamSummary(status)}{#if status.icy}
        · {m.stream_icy()}{/if}{#if status.playlist}
        · {m.stream_playlist()}{/if}
      <span class="when">
        {m.stream_checked_at({ time: clock.format(status.checked_at) })}
      </span>{/if}
  </p>
  {#if status?.played_at}<p class="note">
      {m.stream_played_at({ time: dates.format(status.played_at) })}
    </p>{/if}
  {#if status?.home_network}<p class="note">{m.stream_home_network()}</p>{/if}
  <div class="actions">
    <button type="button" class="quiet" disabled={checking} onclick={() => void check(true)}>
      {m.stream_check_again()}
    </button>
    {#if !listen}
      <button type="button" class="quiet" disabled={opening} onclick={() => void open()}>
        <Icon name="play" />{m.stream_listen()}
      </button>
    {:else}
      <button
        type="button"
        class="quiet"
        onclick={() => {
          listen = null;
          listenFailed = false;
        }}
      >
        {m.stream_listen_stop()}
      </button>
    {/if}
  </div>
  {#if listen}
    {#if listen.inline}
      <audio controls autoplay preload="none" src={listen.url} onerror={() => (listenFailed = true)}
      ></audio>
    {:else}
      <a class="open" href={listen.url} target="_blank" rel="noopener noreferrer">
        {m.stream_listen_open()}
      </a>
    {/if}
    <p class="note">{m.stream_listen_note()}</p>
  {/if}
  {#if listenFailed}<p class="note error">{m.stream_listen_failed()}</p>{/if}
</div>

<style>
  .stream {
    display: grid;
    gap: 0.35rem;
    margin-block: 0.35rem 0.2rem;
    margin-inline-start: 1.7rem;
    font-size: 0.8rem;
    font-weight: 400;
  }
  .pill {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
    justify-self: start;
    padding: 0.2rem 0.55rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
  }
  .pill.ok {
    border-color: var(--status-ok);
  }
  .pill.warn {
    border-color: var(--status-warn);
  }
  .pill.error {
    border-color: var(--status-error);
    color: var(--status-error);
  }
  .when {
    color: var(--text-secondary);
  }
  .note {
    color: var(--text-secondary);
  }
  .note.error {
    color: var(--status-error);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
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
  audio {
    width: 100%;
    max-width: 28rem;
  }
  @media (max-width: 400px) {
    .stream {
      margin-inline-start: 0.6rem;
    }
  }
</style>
